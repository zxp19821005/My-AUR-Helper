// sysops_cache.go 实现备份/缓存包信息查询、安装与自定义缓存清理命令级函数。
package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// GetPackageFileInfo 获取备份包文件信息（路径校验后 pacman -Qip）。
func GetPackageFileInfo(st *store.Store, fullPath string) (string, error) {
	roots := []string{ReadBackupDir(st), "/var/cache/pacman/pkg"}
	safe, err := ValidatePackagePath(fullPath, roots)
	if err != nil {
		return "", err
	}
	return PacmanPackageInfo(context.Background(), safe)
}

// InstallBackupPackage 安装备份包（路径校验后 sudo pacman -U）。
func InstallBackupPackage(st *store.Store, fullPath string) (string, error) {
	roots := []string{ReadBackupDir(st), "/var/cache/pacman/pkg"}
	safe, err := ValidatePackagePath(fullPath, roots)
	if err != nil {
		return "", err
	}
	return InstallPackageLocked(context.Background(), safe, "[备份管理]")
}

// GetCachePackageInfo 获取缓存包文件信息（路径校验后 pacman -Qip）。
func GetCachePackageInfo(st *store.Store, fullPath string) (string, error) {
	safe, err := ValidatePackagePath(fullPath, cacheAllowedRoots(st))
	if err != nil {
		return "", err
	}
	return PacmanPackageInfo(context.Background(), safe)
}

// InstallCachePackage 安装缓存包（路径校验后 sudo pacman -U）。
func InstallCachePackage(st *store.Store, fullPath string) (string, error) {
	safe, err := ValidatePackagePath(fullPath, cacheAllowedRoots(st))
	if err != nil {
		return "", err
	}
	return InstallPackageLocked(context.Background(), safe, "[缓存管理]")
}

// CleanSystemCache 清理系统缓存目录（sudo 免密 find 删除）。
func CleanSystemCache(ctx context.Context) (string, error) {
	if _, err := os.Stat("/var/cache/pacman/pkg"); err != nil {
		return "系统缓存目录不存在，跳过清理", nil
	}
	_, stderr, err := execTimeout(ctx, "sudo", CacheCleanupArgs...)
	if err != nil {
		return "", apperr.Newf(apperr.CodeSystemCommand,
			"清理系统缓存失败（sudo 免密未生效）: %s。请配置缓存清理 sudoers 规则后重试", strings.TrimSpace(stderr))
	}
	return "系统缓存清理完成", nil
}

// CleanCustomCacheDirs 清理自定义缓存目录（仅删除已知缓存产物与构建子目录）。
func CleanCustomCacheDirs(st *store.Store) string {
	cleaned := 0
	var errorsOut []string
	for _, d := range GetCacheDirs(st) {
		if filepath.Clean(d.Path) == "/var/cache/pacman/pkg" {
			continue
		}
		entries, err := os.ReadDir(d.Path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errorsOut = append(errorsOut, "读取目录 "+d.Path+" 失败: "+err.Error())
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") && name != ".BUILD" && name != ".SRCINFO" {
				continue
			}
			entryPath := filepath.Join(d.Path, name)
			deletable := false
			if entry.IsDir() {
				deletable = cacheSubdirWhitelist[name]
			} else {
				for _, suf := range cacheFileSuffixes {
					if strings.HasSuffix(name, suf) {
						deletable = true
						break
					}
				}
			}
			if !deletable {
				continue
			}
			if err := os.RemoveAll(entryPath); err != nil {
				errorsOut = append(errorsOut, "删除 "+entryPath+" 失败: "+err.Error())
				continue
			}
			cleaned++
		}
	}
	if len(errorsOut) == 0 {
		return "自定义缓存目录清理完成，共删除 " + itoa(cleaned) + " 个条目"
	}
	return "自定义缓存目录清理完成，删除 " + itoa(cleaned) + " 个条目，" + itoa(len(errorsOut)) + " 个错误"
}
