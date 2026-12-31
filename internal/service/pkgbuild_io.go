// pkgbuild_io.go 实现软件更新模块的本地 PKGBUILD 定位、解析、改写与备份写回。
package service

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
)

// ValidatePkgname 校验包名（拒绝路径分隔符、空串与目录穿越）。
func ValidatePkgname(pkgname string) error {
	if pkgname == "" || len(pkgname) > 128 || strings.Contains(pkgname, "..") {
		return apperr.Newf(apperr.CodeInvalidInput, "非法包名: %s", pkgname)
	}
	for _, c := range pkgname {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '@' || c == '.' || c == '_' || c == '+' || c == '-' {
			continue
		}
		return apperr.Newf(apperr.CodeInvalidInput, "非法包名: %s", pkgname)
	}
	return nil
}

// ResolvePkgbuildPath 拼接 <root>/<pkgname>/PKGBUILD 并确认未越界。
func ResolvePkgbuildPath(root, pkgname string) (string, error) {
	if err := ValidatePkgname(pkgname); err != nil {
		return "", err
	}
	if root == "" {
		return "", apperr.New(apperr.CodeConfigError, "AUR 文件目录未配置")
	}
	path := filepath.Join(root, pkgname, "PKGBUILD")
	if !isWithin(path, root) {
		return "", apperr.Newf(apperr.CodeInvalidInput, "PKGBUILD 路径越界: %s", pkgname)
	}
	return path, nil
}

// LocalPkgbuild 是本地 PKGBUILD 的解析结果。
type LocalPkgbuild struct {
	Path    string
	Content string
	Pkgver  string
	Pkgrel  string
}

func unquoteValue(v string) string {
	return strings.Trim(strings.TrimSpace(v), "\"'")
}

// ParsePkgverPkgrel 逐行提取首次出现的 pkgver= / pkgrel= 值。
func ParsePkgverPkgrel(content string) (pkgver, pkgrel string, hasPkgver, hasPkgrel bool) {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if !hasPkgver && strings.HasPrefix(trimmed, "pkgver=") {
			pkgver = unquoteValue(strings.TrimPrefix(trimmed, "pkgver="))
			hasPkgver = true
		} else if !hasPkgrel && strings.HasPrefix(trimmed, "pkgrel=") {
			pkgrel = unquoteValue(strings.TrimPrefix(trimmed, "pkgrel="))
			hasPkgrel = true
		}
	}
	return
}

// ReadLocalPkgbuild 读取本地 PKGBUILD；文件缺失返回 (nil, nil)。
func ReadLocalPkgbuild(root, pkgname string) (*LocalPkgbuild, error) {
	path, err := ResolvePkgbuildPath(root, pkgname)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, apperr.Newf(apperr.CodeFileOperation, "读取 PKGBUILD 失败: %v", err)
	}
	content := string(b)
	pv, pr, _, _ := ParsePkgverPkgrel(content)
	return &LocalPkgbuild{Path: path, Content: content, Pkgver: pv, Pkgrel: pr}, nil
}

// BuildRewrite 生成只改 pkgver 与 pkgrel 的新文本与 diff（pkgrel 重置为 1）。
func BuildRewrite(content, newPkgver string) (rewritten, diff, oldPkgver, oldPkgrel string, err error) {
	parsedPkgver, parsedPkgrel, hasPkgver, hasPkgrel := ParsePkgverPkgrel(content)
	if !hasPkgver {
		return "", "", "", "", apperr.New(apperr.CodeParseError, "PKGBUILD 缺少 pkgver= 行")
	}
	oldPkgver = parsedPkgver
	oldPkgrel = "1"
	if hasPkgrel {
		oldPkgrel = parsedPkgrel
	}
	target := strings.TrimSpace(newPkgver)
	if target == "" {
		return "", "", "", "", apperr.New(apperr.CodeInvalidInput, "目标版本为空")
	}
	hadTrailingNewline := strings.HasSuffix(content, "\n")
	var out strings.Builder
	var diffBuilder strings.Builder
	seenPkgver, seenPkgrel := false, false
	lines := strings.Split(content, "\n")
	if hadTrailingNewline {
		lines = lines[:len(lines)-1]
	}
	for _, line := range lines {
		trimmedLeft := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmedLeft)]
		switch {
		case !seenPkgver && strings.HasPrefix(trimmedLeft, "pkgver="):
			out.WriteString(indent + "pkgver=" + target + "\n")
			diffBuilder.WriteString("- pkgver=" + oldPkgver + "\n+ pkgver=" + target + "\n")
			seenPkgver = true
		case !seenPkgrel && strings.HasPrefix(trimmedLeft, "pkgrel="):
			out.WriteString(indent + "pkgrel=1\n")
			diffBuilder.WriteString("- pkgrel=" + oldPkgrel + "\n+ pkgrel=1\n")
			seenPkgrel = true
		default:
			out.WriteString(line + "\n")
		}
	}
	result := out.String()
	if !hadTrailingNewline && strings.HasSuffix(result, "\n") {
		result = result[:len(result)-1]
	}
	return result, diffBuilder.String(), oldPkgver, oldPkgrel, nil
}

// BackupAndWrite 先将原文件备份为同目录 PKGBUILD.bak，再写回新内容（失败时尝试恢复）。
func BackupAndWrite(path, rewritten string) (string, error) {
	backup := filepath.Join(filepath.Dir(path), "PKGBUILD.bak")
	info, err := os.Stat(path)
	if err != nil {
		return "", apperr.Newf(apperr.CodeFileOperation, "备份 PKGBUILD 失败: %v", err)
	}
	if err := copyFile(path, backup); err != nil {
		return "", apperr.Newf(apperr.CodeFileOperation, "备份 PKGBUILD 失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(rewritten), info.Mode().Perm()); err != nil {
		_ = copyFile(backup, path)
		return "", apperr.Newf(apperr.CodeFileOperation, "写回 PKGBUILD 失败（已尝试从备份恢复）: %v", err)
	}
	return backup, nil
}
