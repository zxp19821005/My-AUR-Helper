// git_version.go 负责 git describe / 无 tag 的 rN.HASH 版本格式处理。
package version

import "regexp"

var (
	reGitDescribe    = regexp.MustCompile(`\.r\d+\.g[a-f0-9]+$`)
	reRFormatCapture = regexp.MustCompile(`^r(\d+)\.[a-f0-9]+$`)
	reRFormatMatch   = regexp.MustCompile(`^r\d+\.[a-f0-9]{7,}$`)
)

// RemoveGitDescribeMetadata 清理 git describe 格式的版本元数据（tag.rN.gHASH -> tag）。
//
// 示例：1.0.0.beta.118.r0.gc044c59 -> 1.0.0.beta.118；v2.0.1.r0.g30a6260 -> v2.0.1。
func RemoveGitDescribeMetadata(version string) string {
	return reGitDescribe.ReplaceAllString(version, "")
}

// ExtractCommitCount 从 rN.HASH 格式中提取 commit 数；非该格式返回 (0, false)。
func ExtractCommitCount(version string) (uint64, bool) {
	m := reRFormatCapture.FindStringSubmatch(version)
	if m == nil {
		return 0, false
	}
	n, err := parseUint64(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// IsRFormat 判断是否为 rN.HASH 格式（hash 至少 7 位）。
func IsRFormat(version string) bool {
	return reRFormatMatch.MatchString(version)
}
