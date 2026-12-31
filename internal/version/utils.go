// utils.go 提供 AUR 与上游版本的比较、过期判定、排序与查找最新版本。
package version

import (
	"regexp"
	"strings"
)

var rePrereleaseSeparator = regexp.MustCompile(`(?i)[._-](alpha|beta|rc|pre|dev)`)

// normalizePrereleaseSeparator 将预发布关键词前的分隔符（- . _）统一为 "_"，
// 使 "1.0.0.beta.1" 与上游 "1.0.0-beta.1" 这类写法得到一致的比较结果。
func normalizePrereleaseSeparator(v string) string {
	return rePrereleaseSeparator.ReplaceAllStringFunc(v, func(s string) string {
		if s[0] == '_' {
			return s
		}
		return "_" + s[1:]
	})
}

// CompareVersions 比较 AUR 版本与上游版本（保留 epoch、pkgrel 与 git describe 修订号）。
func CompareVersions(aurVersion, upstreamVersion string) Comparison {
	aurRaw := normalizePrereleaseSeparator(strings.TrimSpace(aurVersion))
	upstreamRaw := normalizePrereleaseSeparator(strings.TrimSpace(upstreamVersion))

	// git describe 快路径：保留 rN 与 hash 组件，否则 -git 包永远判 Equal。
	if hasGitDescribeMetadata(aurRaw) && hasGitDescribeMetadata(upstreamRaw) {
		return CompareVercmp(aurRaw, stripVPrefix(upstreamRaw))
	}

	aur := ParseAur(aurRaw)
	upstream := ParseUpstream(upstreamRaw)
	aurComparable := buildAurComparable(aur)
	return CompareVercmp(aurComparable, upstream.NormalizedVersion)
}

func buildAurComparable(aur AurVersion) string {
	var b strings.Builder
	if aur.Epoch != nil {
		b.WriteString(uintToString(*aur.Epoch))
		b.WriteByte(':')
	}
	b.WriteString(aur.NormalizedVersion)
	if aur.Pkgrel != nil {
		b.WriteByte('-')
		b.WriteString(*aur.Pkgrel)
	}
	return b.String()
}

func hasGitDescribeMetadata(v string) bool {
	return RemoveGitDescribeMetadata(v) != v
}

func stripVPrefix(v string) string {
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return v[1:]
	}
	return v
}

func uintToString(n uint32) string {
	if n == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// IsOutdated 判断 AUR 版本是否落后于上游版本。
func IsOutdated(aurVersion, upstreamVersion string) bool {
	return CompareVersions(aurVersion, upstreamVersion) == LessThan
}

// IsOutdatedWithAurSignal 结合 AUR OutOfDate 信号判定是否提示更新。
// 仅当 vercmp 为 Equal 且 AUR 标记 out-of-date 时才由信号兜底。
func IsOutdatedWithAurSignal(aurVersion, upstreamVersion string, aurFlaggedOutOfDate bool, pkgname string) bool {
	_ = pkgname
	cmp := CompareVersions(aurVersion, upstreamVersion)
	if cmp == LessThan {
		return true
	}
	return cmp == Equal && aurFlaggedOutOfDate
}

// SortVersions 将版本列表按从旧到新排序。
func SortVersions(versions []string) {
	// 使用稳定的插入/归并排序，避免依赖 sort 包的 Less 语义差异。
	for i := 1; i < len(versions); i++ {
		for j := i; j > 0 && CompareVercmp(versions[j-1], versions[j]) == GreaterThan; j-- {
			versions[j-1], versions[j] = versions[j], versions[j-1]
		}
	}
}

// FindLatestVersion 从版本列表中查找最新版本；空列表返回 ("", false)。
func FindLatestVersion(versions []string) (string, bool) {
	if len(versions) == 0 {
		return "", false
	}
	latest := versions[0]
	for _, v := range versions[1:] {
		if CompareVercmp(v, latest) == GreaterThan {
			latest = v
		}
	}
	return latest, true
}
