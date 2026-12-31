// extract.go 实现版本正则提取、版本清洗与文件扩展名剥离（T052–T059、T068–T071）。
package checker

import (
	"regexp"
	"strings"
)

var (
	reClean      = regexp.MustCompile(`^[^0-9]*?(v?\d\S*)$`)
	reIsPure     = regexp.MustCompile(`^v?\d[\w.+-]*$`)
	reFirstVer   = regexp.MustCompile(`v?\d+\.\d+(?:\.\d+)*`)
	reURLV       = regexp.MustCompile(`[/-]v?(\d+\.\d+\.\d+[a-zA-Z0-9._+-]*)`)
	reURLNum     = regexp.MustCompile(`[/-](\d+\.\d+\.\d+[a-zA-Z0-9._+-]*)`)
	reHTMLKw     = regexp.MustCompile(`(?i)(?:version|release|ver\.?|版本)[:\s]+v?(\d+\.\d+\.\d+[a-zA-Z0-9._-]*)`)
	reHTMLTd     = regexp.MustCompile(`(?i)(?:v)?(\d+\.\d+\.\d+[a-zA-Z0-9._-]*)(?:\s*</[aA]>)?\s*</[tT][dD]>\s*<[tT][dD]`)
	rePrerelease = regexp.MustCompile(`(?i)(alpha|beta|rc|pre|dev)`)
)

// ExtractVersionWithRegex 使用正则从文本提取版本：有捕获组取第 1 组，否则取整段匹配。
func ExtractVersionWithRegex(text, pattern string) *string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	if len(m) > 1 {
		return Ptr(m[1])
	}
	return Ptr(m[0])
}

// TrimVPrefix 按旧版语义去除开头连续 v 再连续 V。
func TrimVPrefix(s string) string {
	return strings.TrimLeft(strings.TrimLeft(s, "v"), "V")
}

// CleanVersion 去除应用名前缀与 v/V 前缀，保留 prerelease/pkgrel。
func CleanVersion(ver string) string {
	if m := reClean.FindStringSubmatch(ver); m != nil && len(m) > 1 {
		return TrimVPrefix(m[1])
	}
	return TrimVPrefix(ver)
}

// IsPureVersion 判断是否已经是纯版本号。
func IsPureVersion(s string) bool {
	return reIsPure.MatchString(s)
}

// ExtractFirstVersion 从含噪声文本中提取首个语义版本（至少两段点分数字）。
func ExtractFirstVersion(ver string) *string {
	m := reFirstVer.FindString(ver)
	if m == "" {
		return nil
	}
	return Ptr(strings.TrimPrefix(m, "v"))
}

// NormalizeExtractedVersion 统一清洗提取结果（剥离扩展名→clean→兜底语义版本）。
func NormalizeExtractedVersion(ver string) string {
	stripped := StripFileExtensions(ver)
	cleaned := CleanVersion(stripped)
	if IsPureVersion(cleaned) {
		return cleaned
	}
	if v := ExtractFirstVersion(ver); v != nil {
		return *v
	}
	return cleaned
}

// StripFileExtensions 去除文件扩展名、点/连字符分隔的架构与发行版后缀（T068–T071）。
func StripFileExtensions(version string) string {
	extensions := []string{
		".AppImage", ".appimage", ".flatpak", ".deb", ".rpm", ".exe", ".msi", ".dmg",
		".pkg", ".tar.gz", ".tar.xz", ".zip", ".tar.bz2", ".tar.zst", ".7z", ".snap",
		".AppImage.zsync",
	}
	result := version
	for _, ext := range extensions {
		if strings.HasSuffix(result, ext) {
			result = result[:len(result)-len(ext)]
			break
		}
	}
	dotArch := []string{
		".x86_64", ".aarch64", ".arm64", ".amd64", ".i386", ".i686", ".armv7l",
		".armhf", ".noarch", ".all", ".universal",
	}
	for _, arch := range dotArch {
		if strings.HasSuffix(result, arch) {
			result = result[:len(result)-len(arch)]
			break
		}
	}
	hyphenTokens := map[string]bool{
		"amd64": true, "x86_64": true, "aarch64": true, "arm64": true, "i386": true,
		"i686": true, "armv7l": true, "armhf": true, "noarch": true, "all": true,
		"universal": true, "x64": true, "web": true, "linux": true, "win": true,
		"windows": true, "mac": true, "macos": true, "darwin": true, "portable": true,
		"setup": true, "installer": true, "uos": true, "debian": true, "ubuntu": true,
		"kylin": true, "centos": true, "fedora": true, "opensuse": true, "suse": true,
		"rhel": true,
	}
	segments := strings.Split(result, "-")
	if len(segments) > 1 {
		end := len(segments)
		for end > 1 {
			seg := segments[end-1]
			base := seg
			if i := strings.IndexAny(seg, ".+"); i >= 0 {
				base = seg[:i]
			}
			if hyphenTokens[base] {
				end--
			} else {
				break
			}
		}
		if end < len(segments) {
			result = strings.Join(segments[:end], "-")
		}
	}
	return result
}

// ExtractVersionFromURL 从 URL 中提取版本并剥离文件扩展名。
func ExtractVersionFromURL(url string) *string {
	if m := reURLV.FindStringSubmatch(url); m != nil {
		v := StripFileExtensions(m[1])
		return &v
	}
	if m := reURLNum.FindStringSubmatch(url); m != nil {
		v := StripFileExtensions(m[1])
		return &v
	}
	return nil
}

// ExtractVersionFromHTML 从 HTML 文本按关键词或表格单元格提取版本。
func ExtractVersionFromHTML(body string) *string {
	if m := reHTMLKw.FindStringSubmatch(body); m != nil {
		return Ptr(m[1])
	}
	if m := reHTMLTd.FindStringSubmatch(body); m != nil {
		return Ptr(m[1])
	}
	return nil
}

// IsPrerelease 判断版本串是否包含预发布关键词（对应 version.IsPrerelease 的简化检查）。
func IsPrerelease(version string) bool {
	lower := strings.ToLower(version)
	for _, kw := range []string{"alpha", "beta", "rc", "pre", "dev", "snapshot"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// ExtractOwnerRepo 从 GitHub/GitLab/Gitee 仓库 URL 提取 owner/repo。
func ExtractOwnerRepo(repoURL string) (string, string, bool) {
	u := strings.TrimRight(repoURL, "/")
	u = strings.TrimSuffix(u, ".git")
	if strings.HasPrefix(u, "git@") {
		if idx := strings.Index(u, ":"); idx >= 0 {
			rest := u[idx+1:]
			parts := strings.Split(rest, "/")
			if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
				return parts[0], strings.TrimSuffix(parts[1], ".git"), true
			}
		}
	}
	parts := strings.Split(u, "/")
	domainIdx := -1
	for i, p := range parts {
		if strings.Contains(p, ".") {
			domainIdx = i
			break
		}
	}
	if domainIdx < 0 || domainIdx+2 >= len(parts) {
		return "", "", false
	}
	return parts[domainIdx+1], parts[domainIdx+2], true
}
