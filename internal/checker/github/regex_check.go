// regex_check.go 判定 version_extract_regex 的 asset/tag 语义（T072–T074）并做发布通道过滤（T075–T077）。
package github

import "strings"

var assetExtensions = []string{
	".rpm", ".deb", ".zip", ".tar", ".pkg", ".dmg", ".exe", ".AppImage", ".snap",
	".pacman", ".appimage", ".msi", ".msixbundle", ".AppImage.tar",
}

var platformTokens = []string{
	"x86_64", "amd64", "aarch64", "arm64", "-linux", "_linux", "linux-", "Linux_X86",
}

// HasFileExtension 判断正则是否为 asset 正则（含文件扩展名或平台词）。
func HasFileExtension(regex string) bool {
	for _, e := range assetExtensions {
		if strings.Contains(regex, e) {
			return true
		}
	}
	for _, p := range platformTokens {
		if strings.Contains(regex, p) {
			return true
		}
	}
	return false
}

var prereleaseTokens = []string{
	"canary", "beta", "alpha", "nightly", "snapshot", "preview", "insider", "-rc", "-dev",
}

// ReleaseChannelKind 发布通道类型。
type ReleaseChannelKind int

const (
	ChannelStable ReleaseChannelKind = iota
	ChannelPrerelease
)

// ReleaseChannel 表示从 asset 正则推断出的发布通道。
type ReleaseChannel struct {
	Kind  ReleaseChannelKind
	Token string
}

// ChannelFromAssetRegex 从 asset 正则推断发布通道；无法推断返回 nil。
func ChannelFromAssetRegex(regex string) *ReleaseChannel {
	lower := strings.ToLower(regex)
	stable := strings.Contains(lower, "stable")
	token := ""
	for _, t := range prereleaseTokens {
		if strings.Contains(lower, t) {
			token = t
			break
		}
	}
	if stable && token == "" {
		return &ReleaseChannel{Kind: ChannelStable}
	}
	if !stable && token != "" {
		return &ReleaseChannel{Kind: ChannelPrerelease, Token: token}
	}
	return nil
}

func isPrereleaseTag(tag string) bool {
	lower := strings.ToLower(tag)
	for _, t := range prereleaseTokens {
		if strings.Contains(lower, t) {
			return true
		}
	}
	return false
}

// FilterByChannel 按发布通道预筛候选 tag，保持原顺序。
func FilterByChannel(tags []string, ch *ReleaseChannel) []string {
	if ch == nil {
		out := make([]string, len(tags))
		copy(out, tags)
		return out
	}
	out := make([]string, 0, len(tags))
	switch ch.Kind {
	case ChannelStable:
		for _, t := range tags {
			if !isPrereleaseTag(t) {
				out = append(out, t)
			}
		}
	case ChannelPrerelease:
		for _, t := range tags {
			if strings.Contains(strings.ToLower(t), ch.Token) {
				out = append(out, t)
			}
		}
	}
	return out
}

// LooksLikeVersion 判断字符串是否包含数字（像版本号）。
func LooksLikeVersion(s string) bool {
	for _, c := range s {
		if c >= '0' && c <= '9' {
			return true
		}
	}
	return false
}
