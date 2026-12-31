// aur.go 负责 AUR 版本串 [epoch:]version[-pkgrel] 的解析与规范化。
package version

import (
	"fmt"
	"strconv"
	"strings"
)

// AurVersion 是 AUR 版本串的解析结果。
type AurVersion struct {
	Epoch             *uint32
	Version           string
	Pkgrel            *string
	NormalizedVersion string
}

// ParseAur 解析 AUR 版本串。
func ParseAur(raw string) AurVersion {
	raw = strings.TrimSpace(raw)

	var epoch *uint32
	rest := raw
	if idx := strings.Index(raw, ":"); idx >= 0 {
		if v, err := strconv.ParseUint(raw[:idx], 10, 32); err == nil {
			e := uint32(v)
			epoch = &e
		}
		rest = raw[idx+1:]
	}

	var versionPart string
	var pkgrel *string
	if idx := strings.LastIndex(rest, "-"); idx >= 0 {
		tail := rest[idx+1:]
		if allASCIIDigits(tail) {
			p := tail
			pkgrel = &p
			versionPart = rest[:idx]
		} else {
			versionPart = rest
		}
	} else {
		versionPart = rest
	}

	return AurVersion{
		Epoch:             epoch,
		Version:           versionPart,
		Pkgrel:            pkgrel,
		NormalizedVersion: NormalizeAurVersion(versionPart),
	}
}

// NormalizeAurVersion 将版本主体中的 '-' 转为 '_' 并去掉 git describe 元数据。
func NormalizeAurVersion(version string) string {
	result := strings.ReplaceAll(version, "-", "_")
	return RemoveGitDescribeMetadata(result)
}

// StringFull 还原为 [epoch:]version[-pkgrel] 完整串。
func (v AurVersion) StringFull() string {
	var b strings.Builder
	if v.Epoch != nil {
		fmt.Fprintf(&b, "%d:", *v.Epoch)
	}
	b.WriteString(v.Version)
	if v.Pkgrel != nil {
		b.WriteByte('-')
		b.WriteString(*v.Pkgrel)
	}
	return b.String()
}

// StringComparable 输出用于比较的串（含 epoch，不含 pkgrel）。
func (v AurVersion) StringComparable() string {
	var b strings.Builder
	if v.Epoch != nil {
		fmt.Fprintf(&b, "%d:", *v.Epoch)
	}
	b.WriteString(v.NormalizedVersion)
	return b.String()
}

// Validate 校验 version 非空且字符集合法。
func (v AurVersion) Validate() bool {
	if v.Version == "" {
		return false
	}
	for _, c := range v.Version {
		if !isASCIIAlphaNum(c) && c != '.' && c != '_' && c != '+' && c != ':' && c != '~' {
			return false
		}
	}
	return true
}

func allASCIIDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isASCIIAlphaNum(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
