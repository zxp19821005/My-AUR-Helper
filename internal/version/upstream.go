// upstream.go 负责上游版本串的解析与归一化（去 v 前缀、发行版后缀、构建元数据等）。
package version

import (
	"regexp"
	"strings"
)

var (
	reVPrefix       = regexp.MustCompile(`^[vV]`)
	reReleaseSuffix = regexp.MustCompile(`-(release|uos|arch|linux|debian|ubuntu|fedora|centos|el\d+|fc\d+|srpm|rpm|deb)$`)
	reBuildMetadata = regexp.MustCompile(`\+[a-zA-Z0-9.-]+$`)
)

// UpstreamVersion 是上游版本串的解析结果：Raw 保留原串，NormalizedVersion 为清洗后的可比较串。
type UpstreamVersion struct {
	Raw               string
	NormalizedVersion string
}

// NormalizedUpstream 静默归一化上游版本串（与 ParseUpstream(raw).NormalizedVersion 恒等）。
func NormalizedUpstream(raw string) string {
	return cleanupUpstream(strings.TrimSpace(raw), DefaultCleanupRules())
}

// ParseUpstream 使用默认规则解析上游版本。
func ParseUpstream(raw string) UpstreamVersion {
	trimmed := strings.TrimSpace(raw)
	return UpstreamVersion{
		Raw:               trimmed,
		NormalizedVersion: cleanupUpstream(trimmed, DefaultCleanupRules()),
	}
}

// ParseUpstreamWithRules 使用自定义规则解析上游版本。
func ParseUpstreamWithRules(raw string, rules CleanupRules) UpstreamVersion {
	trimmed := strings.TrimSpace(raw)
	return UpstreamVersion{
		Raw:               trimmed,
		NormalizedVersion: cleanupUpstream(trimmed, rules),
	}
}

func cleanupUpstream(version string, rules CleanupRules) string {
	result := removePrefixes(version, rules.Prefixes)
	result = removeSuffixes(result, rules.Suffixes)
	result = RemoveGitDescribeMetadata(result)
	result = reBuildMetadata.ReplaceAllString(result, "")
	result = strings.ReplaceAll(result, "-", "_")
	result = strings.TrimSpace(result)
	if result == "" {
		return version
	}
	return result
}

func removePrefixes(version string, prefixes []string) string {
	result := version
	for _, prefix := range prefixes {
		if strings.HasPrefix(result, prefix) {
			result = result[len(prefix):]
			break
		}
	}
	result = reVPrefix.ReplaceAllString(result, "")
	return result
}

func removeSuffixes(version string, suffixes []string) string {
	result := version
	for _, suffix := range suffixes {
		if strings.HasSuffix(result, suffix) {
			result = result[:len(result)-len(suffix)]
			break
		}
	}
	result = reReleaseSuffix.ReplaceAllString(result, "")
	return result
}
