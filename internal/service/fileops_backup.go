// fileops_backup.go 实现备份目录扫描、备份记录列表/删除/清空与路径安全校验。
package service

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

const defaultBackupDir = "/run/media/zxp/Backup/Linux/ZST"

// pkgExtensions 是合法的 pacman 包文件扩展名白名单。
var pkgExtensions = []string{
	".pkg.tar.zst", ".pkg.tar.xz", ".pkg.tar", ".tar.zst", ".tar.xz",
}

// ReadBackupDir 读取备份目录设置，缺失或为空时回退默认路径。
func ReadBackupDir(st *store.Store) string {
	return settingString(st, "backup_dir", defaultBackupDir)
}

// ListBackupSoftware 返回全部备份记录（按文件名补齐历史缺失的版本字段）。
func ListBackupSoftware(st *store.Store) ([]model.BackupSoftwareEntry, error) {
	entries, err := st.GetAllBackupEntries()
	if err != nil {
		return nil, err
	}
	for i := range entries {
		e := &entries[i]
		if e.Pkgver != "" && e.Arch != "" {
			continue
		}
		_, epoch, pkgver, pkgrel, arch, ok := ParsePkgFilename(e.Filename)
		if !ok {
			continue
		}
		if e.Pkgver == "" {
			e.Pkgver = pkgver
			e.Pkgrel = pkgrel
		}
		if e.Arch == "" {
			e.Arch = arch
		}
		if e.Epoch == 0 {
			e.Epoch = epoch
		}
	}
	return entries, nil
}

// ClearBackupSoftware 清空备份表（不删除磁盘文件），返回删除条数。
func ClearBackupSoftware(st *store.Store) (int, error) {
	return st.ClearBackupSoftware()
}

// DeleteBackup 删除单条备份记录及其磁盘文件。
func DeleteBackup(st *store.Store, id int64) error {
	entries, err := st.GetAllBackupSoftware()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.ID != id {
			continue
		}
		if e.FullPath != "" {
			if _, statErr := os.Stat(e.FullPath); statErr == nil {
				if rmErr := os.Remove(e.FullPath); rmErr != nil {
					return apperr.Newf(apperr.CodeFileOperation, "删除文件失败: %v", rmErr)
				}
			}
		}
		return st.DeleteBackupSoftware(id)
	}
	return nil
}

// ListBackupSubdirectories 返回所有不重复的备份子目录。
func ListBackupSubdirectories(st *store.Store) ([]string, error) {
	return st.GetBackupSubdirectories()
}

// ScanBackupDirectory 递归扫描备份目录并写入 backup_software 表，返回新增条数。
func ScanBackupDirectory(st *store.Store, backupPath string) (int, error) {
	backupRoot := ReadBackupDir(st)
	raw := filepath.Clean(backupPath)
	if !filepath.IsAbs(raw) {
		return 0, apperr.Newf(apperr.CodeInvalidInput, "备份路径必须是绝对路径: %s", backupPath)
	}
	canonReq, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return 0, apperr.Newf(apperr.CodeInvalidInput, "无法访问备份路径 %s: %v", backupPath, err)
	}
	canonRoot, err := filepath.EvalSymlinks(backupRoot)
	if err != nil {
		return 0, apperr.Newf(apperr.CodeInvalidInput, "无法访问备份根目录 %s: %v", backupRoot, err)
	}
	if !isWithin(canonReq, canonRoot) {
		return 0, apperr.Newf(apperr.CodeInvalidInput, "备份路径不在允许的备份目录内: %s（允许: %s）", canonReq, canonRoot)
	}
	info, err := os.Stat(canonReq)
	if err != nil || !info.IsDir() {
		return 0, apperr.Newf(apperr.CodeFileOperation, "备份目录不存在: %s", backupPath)
	}
	var found []string
	err = filepath.WalkDir(canonReq, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".pkg.tar.zst") {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		return 0, apperr.Newf(apperr.CodeFileOperation, "读取目录失败: %v", err)
	}
	added := 0
	for _, full := range found {
		filename := filepath.Base(full)
		name, epoch, pkgver, pkgrel, arch, ok := ParsePkgFilename(filename)
		if !ok {
			continue
		}
		var subdir *string
		if rel, relErr := filepath.Rel(canonReq, filepath.Dir(full)); relErr == nil && rel != "." && rel != "" {
			s := filepath.ToSlash(rel)
			subdir = &s
		}
		bs := &model.BackupSoftware{
			Name: name, Filename: filename, Epoch: epoch, Pkgver: pkgver,
			Pkgrel: pkgrel, Arch: arch, Subdirectory: subdir, FullPath: full,
		}
		existing, _ := st.GetBackupSoftwareByFilename(filename)
		if existing != nil {
			stale := existing.Name != bs.Name || existing.Epoch != bs.Epoch ||
				existing.Pkgver != bs.Pkgver || existing.Pkgrel != bs.Pkgrel ||
				existing.Arch != bs.Arch || !equalStrPtr(existing.Subdirectory, bs.Subdirectory) ||
				existing.FullPath != bs.FullPath
			if stale {
				_ = st.RefreshBackupSoftwareParsed(existing.ID, bs)
			}
			continue
		}
		if _, err := st.InsertBackupSoftware(bs); err == nil {
			added++
		}
	}
	return added, nil
}

func equalStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// isWithin 判断 path 是否位于 root 内（含相等）。
func isWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

// ValidateBackupPath 校验备份路径与子目录，返回规范化目标目录。
func ValidateBackupPath(backupPath, subdirectory, allowedRoot string) (string, error) {
	raw := filepath.Clean(backupPath)
	if !filepath.IsAbs(raw) {
		return "", apperr.Newf(apperr.CodeInvalidInput, "备份路径必须是绝对路径: %s", backupPath)
	}
	for _, seg := range strings.Split(subdirectory, "/") {
		if seg == ".." {
			return "", apperr.Newf(apperr.CodeInvalidInput, "子目录参数包含非法的路径穿越: %s", subdirectory)
		}
	}
	canonRootDir, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return "", apperr.Newf(apperr.CodeInvalidInput, "无法访问备份路径 %s: %v", backupPath, err)
	}
	canonAllowed := allowedRoot
	if v, err := filepath.EvalSymlinks(allowedRoot); err == nil {
		canonAllowed = v
	}
	if !isWithin(canonRootDir, canonAllowed) {
		return "", apperr.Newf(apperr.CodeInvalidInput, "备份路径不在允许的备份目录内: %s（允许: %s）", canonRootDir, canonAllowed)
	}
	if subdirectory == "" {
		return canonRootDir, nil
	}
	return filepath.Join(canonRootDir, filepath.FromSlash(subdirectory)), nil
}

// ValidatePackagePath 校验包文件路径（绝对、白名单扩展名、位于允许根目录内）。
func ValidatePackagePath(fullPath string, allowedRoots []string) (string, error) {
	raw := filepath.Clean(fullPath)
	if !filepath.IsAbs(raw) {
		return "", apperr.Newf(apperr.CodeInvalidInput, "路径必须是绝对路径: %s", fullPath)
	}
	okExt := false
	for _, ext := range pkgExtensions {
		if strings.HasSuffix(fullPath, ext) {
			okExt = true
			break
		}
	}
	if !okExt {
		return "", apperr.Newf(apperr.CodeInvalidInput, "仅允许操作 pacman 包文件: %s", fullPath)
	}
	canon, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return "", apperr.Newf(apperr.CodeInvalidInput, "无法访问路径 %s: %v", fullPath, err)
	}
	info, err := os.Stat(canon)
	if err != nil || !info.Mode().IsRegular() {
		return "", apperr.Newf(apperr.CodeInvalidInput, "路径不是普通文件: %s", fullPath)
	}
	for _, root := range allowedRoots {
		canonRoot := root
		if v, err := filepath.EvalSymlinks(root); err == nil {
			canonRoot = v
		}
		if isWithin(canon, canonRoot) {
			return canon, nil
		}
	}
	return "", apperr.Newf(apperr.CodeInvalidInput, "路径不在允许的备份目录内: %s", fullPath)
}

// copyFile 复制普通文件并保留权限位。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// findCacheFile 在启用的缓存目录中递归查找指定文件名。
func findCacheFile(filename string, dirs []CacheDir) (string, bool) {
	for _, d := range dirs {
		var found string
		_ = filepath.WalkDir(d.Path, func(path string, de os.DirEntry, err error) error {
			if err != nil || found != "" {
				if found != "" {
					return filepath.SkipAll
				}
				return nil
			}
			if de.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !de.IsDir() && de.Name() == filename {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found, true
		}
	}
	return "", false
}
