// model_test.go 验证枚举转换的未知值回落与状态字符串解析。
package model

import "testing"

func TestCheckerTypeFallback(t *testing.T) {
	for id := 1; id <= 8; id++ {
		if got := CheckerTypeFromID(id); int(got) != id {
			t.Errorf("CheckerTypeFromID(%d) = %d", id, got)
		}
	}
	for _, id := range []int{0, 9, -1, 99} {
		if got := CheckerTypeFromID(id); got != CheckerManual {
			t.Errorf("CheckerTypeFromID(%d) = %d, want Manual", id, got)
		}
	}
	if !CheckerGitHubTags.IsGitHub() || !CheckerGitHubAPI.IsGitHub() {
		t.Error("GitHub 检查器判定异常")
	}
	for _, c := range []CheckerType{CheckerGitee, CheckerGitLab, CheckerRedirect, CheckerHTTP, CheckerManual, CheckerBrowser} {
		if c.IsGitHub() {
			t.Errorf("%d 不应判定为 GitHub", c)
		}
	}
}

func TestPackageTypeFallback(t *testing.T) {
	for id := 1; id <= 4; id++ {
		if got := PackageTypeFromID(id); int(got) != id {
			t.Errorf("PackageTypeFromID(%d) = %d", id, got)
		}
	}
	for _, id := range []int{0, 5, -3} {
		if got := PackageTypeFromID(id); got != PackageCompiled {
			t.Errorf("PackageTypeFromID(%d) = %d, want Compiled", id, got)
		}
	}
}

func TestParseUpstreamURLStatusAndProxyType(t *testing.T) {
	valid := []UpstreamUrlStatus{
		URLStatusOK, URLStatusNotFound, URLStatusForbidden, URLStatusRedirected,
		URLStatusServerError, URLStatusTimeout, URLStatusConnectionError, URLStatusOtherError,
	}
	for _, s := range valid {
		if got := ParseUpstreamURLStatus(string(s)); got != s {
			t.Errorf("ParseUpstreamURLStatus(%q) = %q", s, got)
		}
	}
	if got := ParseUpstreamURLStatus("bogus"); got != URLStatusOtherError {
		t.Errorf("未知状态应回落 other_error，实际 %q", got)
	}
	for _, p := range []ProxyType{ProxyDownload, ProxyClone, ProxyRaw, ProxySSH} {
		if got := ParseProxyType(string(p)); got != p {
			t.Errorf("ParseProxyType(%q) = %q", p, got)
		}
	}
	if got := ParseProxyType("bogus"); got != ProxyDownload {
		t.Errorf("未知代理类型应回落 download，实际 %q", got)
	}
}
