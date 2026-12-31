// fileops_cachebackup.go 实现缓存包备份：自动比较版本备份到已有位置，或备份到指定子目录。
package service

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

func formatPkgVersion(epoch int64, pkgver, pkgrel string) string {
	if epoch > 0 {
		return fmt.Sprintf("%d:%s-%s", epoch, pkgver, pkgrel)
	}
	return fmt.Sprintf("%s-%s", pkgver, pkgrel)
}

// upsertBackupRecord 按文件名刷新已有备份记录或插入新记录，避免重复行。
func upsertBackupRecord(st *store.Store, bs *model.BackupSoftware) error {
	existing, err := st.GetBackupSoftwareByFilename(bs.Filename)
	if err != nil {
		return err
	}
	if existing != nil {
		return st.RefreshBackupSoftwareParsed(existing.ID, bs)
	}
	_, err = st.InsertBackupSoftware(bs)
	return err
}

// BackupCacheToExisting 自动比较版本，将缓存中更新的包备份到已有备份记录所在子目录。
func BackupCacheToExisting(st *store.Store, backupPath string) (int, []string) {
	errorsOut := []string{}
	root := ReadBackupDir(st)
	if _, err := ValidateBackupPath(backupPath, "", root); err != nil {
		return 0, []string{err.Error()}
	}
	backupEntries, err := st.GetAllBackupEntries()
	if err != nil {
		return 0, []string{err.Error()}
	}
	pkgBackups := make(map[string][]model.BackupSoftwareEntry)
	for _, e := range backupEntries {
		pkgBackups[e.Pkgname] = append(pkgBackups[e.Pkgname], e)
	}
	cacheDirs := GetCacheDirs(st)
	type cachePick struct {
		entry   model.CacheSoftwareEntry
		version string
	}
	pkgCache := make(map[string]cachePick)
	for _, d := range cacheDirs {
		pkgs, err := ScanCacheDir(d)
		if err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("扫描缓存目录 %s 失败: %v", d.Name, err))
			continue
		}
		for _, p := range pkgs {
			v := formatPkgVersion(p.Epoch, p.Pkgver, p.Pkgrel)
			if cur, exists := pkgCache[p.Pkgname]; !exists || version.CompareVercmp(v, cur.version) == version.GreaterThan {
				pkgCache[p.Pkgname] = cachePick{entry: p, version: v}
			}
		}
	}
	success := 0
	for pkgname, pick := range pkgCache {
		backups, ok := pkgBackups[pkgname]
		if !ok || len(backups) == 0 {
			continue
		}
		latest := backups[0]
		latestVer := formatPkgVersion(latest.Epoch, latest.Pkgver, latest.Pkgrel)
		for _, b := range backups[1:] {
			v := formatPkgVersion(b.Epoch, b.Pkgver, b.Pkgrel)
			if version.CompareVercmp(v, latestVer) == version.GreaterThan {
				latest, latestVer = b, v
			}
		}
		if version.CompareVercmp(pick.version, latestVer) != version.GreaterThan {
			continue
		}
		src := pick.entry.FullPath
		if _, statErr := os.Stat(src); statErr != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("缓存文件不存在: %s", pick.entry.Filename))
			continue
		}
		subdir := ""
		if latest.Subdirectory != nil {
			subdir = *latest.Subdirectory
		}
		targetDir := backupPath
		if subdir != "" {
			targetDir = filepath.Join(backupPath, filepath.FromSlash(subdir))
		}
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("创建目录失败 %s: %v", targetDir, err))
			continue
		}
		targetFile := filepath.Join(targetDir, pick.entry.Filename)
		if err := copyFile(src, targetFile); err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("复制文件失败 %s: %v", pick.entry.Filename, err))
			continue
		}
		bs := &model.BackupSoftware{
			Name: pkgname, Filename: pick.entry.Filename, Epoch: pick.entry.Epoch,
			Pkgver: pick.entry.Pkgver, Pkgrel: pick.entry.Pkgrel, Arch: pick.entry.Arch,
			Subdirectory: &subdir, FullPath: targetFile,
		}
		if err := upsertBackupRecord(st, bs); err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("写入备份记录失败 %s: %v", pick.entry.Filename, err))
			continue
		}
		success++
	}
	return success, errorsOut
}

// BackupCacheToSubdirectory 将指定缓存包复制到备份根目录下的子目录并写入备份记录。
func BackupCacheToSubdirectory(st *store.Store, filenames []string, backupPath, subdirectory string) (int, []string) {
	errorsOut := []string{}
	root := ReadBackupDir(st)
	targetDir, err := ValidateBackupPath(backupPath, subdirectory, root)
	if err != nil {
		return 0, []string{err.Error()}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return 0, []string{fmt.Sprintf("创建目录失败: %v", err)}
	}
	cacheDirs := GetCacheDirs(st)
	success := 0
	for _, filename := range filenames {
		src, found := findCacheFile(filename, cacheDirs)
		if !found {
			errorsOut = append(errorsOut, fmt.Sprintf("缓存文件不存在: %s", filename))
			continue
		}
		targetFile := filepath.Join(targetDir, filename)
		if err := copyFile(src, targetFile); err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("复制文件失败 %s: %v", filename, err))
			continue
		}
		name, epoch, pkgver, pkgrel, arch, ok := ParsePkgFilename(filename)
		if !ok {
			name, _ = ExtractPkgnameFromCache(filename)
		}
		var sub *string
		if subdirectory != "" {
			s := subdirectory
			sub = &s
		}
		bs := &model.BackupSoftware{
			Name: name, Filename: filename, Epoch: epoch, Pkgver: pkgver,
			Pkgrel: pkgrel, Arch: arch, Subdirectory: sub, FullPath: targetFile,
		}
		if err := upsertBackupRecord(st, bs); err != nil {
			errorsOut = append(errorsOut, fmt.Sprintf("写入备份记录失败 %s: %v", filename, err))
			continue
		}
		success++
	}
	return success, errorsOut
}
