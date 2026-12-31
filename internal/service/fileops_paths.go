// fileops_paths.go 定义扫描结果类型、缓存目录配置解析与受限目录扫描入口。
package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// PkgFileInfo 是扫描到的 .pkg.tar.zst 包文件信息。
type PkgFileInfo struct {
	Filename string  `json:"filename"`
	FullPath string  `json:"full_path"`
	Name     string  `json:"name"`
	Epoch    *string `json:"epoch"`
	Version  string  `json:"version"`
	Pkgrel   string  `json:"pkgrel"`
	Arch     string  `json:"arch"`
}

// CacheDir 是启用的缓存目录配置。
type CacheDir struct {
	Name string
	Path string
}

// ScanPkgFilesCmd 扫描指定目录（仅允许位于启用的缓存目录内）。
func ScanPkgFilesCmd(st *store.Store, directory string) ([]PkgFileInfo, error) {
	cacheDirs := GetCacheDirs(st)
	if !filepath.IsAbs(directory) {
		return nil, apperr.Newf(apperr.CodeInvalidInput, "扫描路径必须是绝对路径: %s", directory)
	}
	canonReq, err := filepath.EvalSymlinks(filepath.Clean(directory))
	if err != nil {
		return nil, apperr.Newf(apperr.CodeInvalidInput, "无法访问路径 %s: %v", directory, err)
	}
	var target string
	for _, cd := range cacheDirs {
		canonCache, err := filepath.EvalSymlinks(cd.Path)
		if err != nil {
			continue
		}
		if canonReq == canonCache || isDirectChild(canonReq, canonCache) {
			target = canonCache
			break
		}
	}
	if target == "" {
		return nil, apperr.Newf(apperr.CodeInvalidInput, "扫描路径不在允许的缓存目录列表中: %s", directory)
	}
	return scanPkgFiles(target)
}

func isDirectChild(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	return !strings.ContainsRune(rel, filepath.Separator)
}

// GetCacheDirs 从设置读取所有启用的缓存目录（展开 ~）。
func GetCacheDirs(st *store.Store) []CacheDir {
	var dirs []CacheDir
	add := func(key, name string) {
		raw := settingString(st, key, "")
		enabled := settingString(st, key+"_enabled", "true") != "false"
		if enabled && raw != "" {
			dirs = append(dirs, CacheDir{Name: name, Path: ExpandPath(raw)})
		}
	}
	add("cache_dir_system", "系统缓存")
	add("cache_dir_paru", "paru 缓存")
	add("cache_dir_yay", "yay 缓存")
	if raw := settingString(st, "cache_dirs_custom", ""); raw != "" {
		for _, item := range parseCustomCacheDirs(raw) {
			if item.Enabled != nil && *item.Enabled && item.Path != "" {
				dirs = append(dirs, CacheDir{Name: item.Name, Path: ExpandPath(item.Path)})
			}
		}
	}
	return dirs
}

type customCacheDir struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Enabled *bool  `json:"enabled"`
	OldFlag *bool  `json:"is_enabled"`
}

func parseCustomCacheDirs(raw string) []customCacheDir {
	var list []customCacheDir
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	out := make([]customCacheDir, 0, len(list))
	for _, it := range list {
		name := it.Name
		if name == "" {
			name = "自定义缓存"
		}
		enabled := true
		if it.OldFlag != nil {
			enabled = *it.OldFlag
		} else if it.Enabled != nil {
			enabled = *it.Enabled
		}
		out = append(out, customCacheDir{Name: name, Path: it.Path, Enabled: &enabled})
	}
	return out
}

// ExpandPath 展开路径前缀 ~。
func ExpandPath(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
