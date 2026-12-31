// fileops_scan.go 实现包文件名解析、目录扫描与缓存表同步。
package service

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// ParsePkgFilename 解析 .pkg.tar.zst 文件名（包名/epoch/版本/pkgrel/架构）。
func ParsePkgFilename(filename string) (name string, epoch int64, pkgver, pkgrel, arch string, ok bool) {
	base, found := strings.CutSuffix(filename, ".pkg.tar.zst")
	if !found {
		return "", 0, "", "", "", false
	}
	parts := splitRightN(base, '-', 3)
	if len(parts) < 3 {
		return "", 0, "", "", "", false
	}
	arch = parts[0]
	pkgrel = parts[1]
	nameVer := parts[2]
	idx := strings.LastIndex(nameVer, "-")
	if idx < 0 {
		return "", 0, "", "", "", false
	}
	name = nameVer[:idx]
	verPart := nameVer[idx+1:]
	if colon := strings.Index(verPart, ":"); colon >= 0 {
		epoch = parseInt64OrZero(verPart[:colon])
		pkgver = verPart[colon+1:]
	} else {
		pkgver = verPart
	}
	return name, epoch, pkgver, pkgrel, arch, true
}

func splitRightN(s string, sep byte, n int) []string {
	var out []string
	for len(s) > 0 && len(out) < n-1 {
		i := strings.LastIndexByte(s, sep)
		if i < 0 {
			break
		}
		out = append(out, s[i+1:])
		s = s[:i]
	}
	out = append(out, s)
	return out
}

func parseInt64OrZero(s string) int64 {
	var v int64
	neg := false
	for i, c := range s {
		if i == 0 && c == '-' {
			neg = true
			continue
		}
		if c < '0' || c > '9' {
			return 0
		}
		v = v*10 + int64(c-'0')
	}
	if neg {
		return -v
	}
	return v
}

// ExtractPkgnameFromCache 从缓存包文件名提取包名。
func ExtractPkgnameFromCache(filename string) (string, bool) {
	base, ok := strings.CutSuffix(filename, ".pkg.tar.zst")
	if !ok {
		return "", false
	}
	parts := splitRightN(base, '-', 3)
	if len(parts) < 3 {
		return "", false
	}
	nameVer := parts[2]
	idx := strings.LastIndex(nameVer, "-")
	if idx < 0 {
		return "", false
	}
	return nameVer[:idx], true
}

// scanPkgFiles 递归扫描目录下全部 .pkg.tar.zst（跳过符号链接，按包名排序）。
func scanPkgFiles(directory string) ([]PkgFileInfo, error) {
	var result []PkgFileInfo
	stack := []string{directory}
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			typ := entry.Type()
			if typ&os.ModeSymlink != 0 {
				continue
			}
			if entry.IsDir() {
				stack = append(stack, path)
				continue
			}
			if !typ.IsRegular() {
				continue
			}
			if pkg, ok := parsePkgFileInfo(entry.Name(), path); ok {
				result = append(result, pkg)
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func parsePkgFileInfo(filename, fullPath string) (PkgFileInfo, bool) {
	base, ok := strings.CutSuffix(filename, ".pkg.tar.zst")
	if !ok {
		return PkgFileInfo{}, false
	}
	parts := splitRightN(base, '-', 3)
	if len(parts) < 3 {
		return PkgFileInfo{}, false
	}
	arch := parts[0]
	pkgrel := parts[1]
	nameVer := parts[2]
	idx := strings.LastIndex(nameVer, "-")
	if idx < 0 {
		return PkgFileInfo{}, false
	}
	verPart := nameVer[idx+1:]
	var epoch *string
	version := verPart
	if colon := strings.Index(verPart, ":"); colon >= 0 {
		e := verPart[:colon]
		epoch = &e
		version = verPart[colon+1:]
	}
	return PkgFileInfo{
		Filename: filename, FullPath: fullPath, Name: nameVer[:idx],
		Epoch: epoch, Version: version, Pkgrel: pkgrel, Arch: arch,
	}, true
}

// ScanAllCacheDirs 扫描所有启用的缓存目录并重建 cache_software 表。
func ScanAllCacheDirs(st *store.Store) ([]PkgFileInfo, error) {
	dirs := GetCacheDirs(st)
	type scanned struct {
		dir  string
		pkgs []PkgFileInfo
	}
	var all []scanned
	total := 0
	for _, d := range dirs {
		if _, err := os.Stat(d.Path); err != nil {
			continue
		}
		pkgs, err := scanPkgFiles(d.Path)
		if err != nil {
			continue
		}
		all = append(all, scanned{dir: d.Path, pkgs: pkgs})
		total += len(pkgs)
	}
	if _, err := st.ClearCacheSoftware(); err != nil {
		return nil, err
	}
	var result []PkgFileInfo
	for _, s := range all {
		for _, pkg := range s.pkgs {
			epoch := int64(0)
			if pkg.Epoch != nil {
				epoch = parseInt64OrZero(*pkg.Epoch)
			}
			cs := &model.CacheSoftware{
				Name: pkg.Name, Filename: pkg.Filename, Epoch: epoch,
				Pkgver: pkg.Version, Pkgrel: pkg.Pkgrel, Arch: pkg.Arch,
				CacheDirectory: s.dir, FullPath: pkg.FullPath,
			}
			if _, err := st.InsertCacheSoftware(cs); err != nil {
				continue
			}
		}
		result = append(result, s.pkgs...)
	}
	if result == nil {
		result = []PkgFileInfo{}
	}
	return result, nil
}

// ScanCacheDir 扫描单个缓存目录返回缓存条目列表（不写库）。
func ScanCacheDir(d CacheDir) ([]model.CacheSoftwareEntry, error) {
	if _, err := os.Stat(d.Path); err != nil {
		return []model.CacheSoftwareEntry{}, nil
	}
	pkgs, err := scanPkgFiles(d.Path)
	if err != nil {
		return nil, err
	}
	out := make([]model.CacheSoftwareEntry, 0, len(pkgs))
	for _, pkg := range pkgs {
		epoch := int64(0)
		if pkg.Epoch != nil {
			epoch = parseInt64OrZero(*pkg.Epoch)
		}
		out = append(out, model.CacheSoftwareEntry{
			Pkgname: pkg.Name, Filename: pkg.Filename, Epoch: epoch,
			Pkgver: pkg.Version, Pkgrel: pkg.Pkgrel, Arch: pkg.Arch,
			CacheDirectory: d.Path, FullPath: pkg.FullPath,
		})
	}
	return out, nil
}
