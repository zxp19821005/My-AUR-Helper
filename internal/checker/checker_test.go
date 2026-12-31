// checker_test.go 覆盖 T052–T063、T068–T082（版本提取清洗、浏览器/重定向辅助与客户端）。
package checker

import "testing"

func strp(s string) *string { return &s }

func TestT052RegexExtractionCaptureGroup(t *testing.T) {
	if got := ExtractVersionWithRegex("helio-3.18-x64.deb", `helio-\d\.\d+-x64\.deb`); got == nil || *got != "helio-3.18-x64.deb" {
		t.Errorf("T052 无捕获组 = %v", got)
	}
	if got := ExtractVersionWithRegex("helio-3.18-x64.deb", `helio-(\d\.\d+)-x64\.deb`); got == nil || *got != "3.18" {
		t.Errorf("T052 有捕获组 = %v", got)
	}
}

func TestT053ToT059CleanAndNormalize(t *testing.T) {
	cases := map[string]string{
		"v1.0.0-alpha.16": "1.0.0-alpha.16",
		"1.0.0-alpha.16":  "1.0.0-alpha.16",
		"v1.0.0-beta.2":   "1.0.0-beta.2",
		"v2.0.0-rc.1":     "2.0.0-rc.1",
	}
	for in, want := range cases {
		if got := CleanVersion(in); got != want {
			t.Errorf("T053 CleanVersion(%q)=%q want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"v1.0.0": "1.0.0", "V1.0.0": "1.0.0", "v1.2.3": "1.2.3"} {
		if got := CleanVersion(in); got != want {
			t.Errorf("T054 CleanVersion(%q)=%q want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"appname-v1.0.0": "1.0.0", "my-app-v1.2.3": "1.2.3"} {
		if got := CleanVersion(in); got != want {
			t.Errorf("T055 CleanVersion(%q)=%q want %q", in, got, want)
		}
	}
	if got := CleanVersion("v1.0.0-1"); got != "1.0.0-1" {
		t.Errorf("T056 CleanVersion=%q", got)
	}
	for in, want := range map[string]string{
		"helio-3.18-x64.deb": "3.18", "3.18": "3.18", "1.0.0-alpha.16": "1.0.0-alpha.16",
		"有道云笔记-8.2.92-amd64-web.deb": "8.2.92",
	} {
		if got := NormalizeExtractedVersion(in); got != want {
			t.Errorf("T057 Normalize(%q)=%q want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Moneydance 2024.4 (5253": "2024.4", "Moneydance 2024.4 (5253)": "2024.4",
		"3.18": "3.18", "1.0.0-alpha.16": "1.0.0-alpha.16", "build 5253": "5253",
	} {
		if got := NormalizeExtractedVersion(in); got != want {
			t.Errorf("T058 Normalize(%q)=%q want %q", in, got, want)
		}
	}
	if CleanVersion("continuous") != "continuous" || CleanVersion("latest") != "latest" {
		t.Error("T059 非版本串应原样返回")
	}
}

func TestT060T061BrowserHTMLToText(t *testing.T) {
	html := `<div class="ver">最新版本 <span>V</span><span>3.4.2</span></div><script>var x="V9.9.9";</script>`
	text := HTMLToText(html)
	if !contains(text, "V3.4.2") {
		t.Fatalf("T060 html_to_text=%q", text)
	}
	if v := ExtractVersionWithRegex(text, `V(\d+\.\d+\.\d+)`); v == nil || *v != "3.4.2" {
		t.Fatalf("T060 提取版本=%v", v)
	}
	text2 := HTMLToText(`<div>版本:</div><div>1.2.3</div>`)
	if !contains(text2, "版本:") || !contains(text2, "1.2.3") {
		t.Fatalf("T061 text=%q", text2)
	}
	if v := ExtractVersionFromHTML(text2); v == nil || *v != "1.2.3" {
		t.Fatalf("T061 提取版本=%v", v)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestT062T063ValidateUpstreamURL(t *testing.T) {
	for _, u := range []string{"https://example.com/pkg", "http://example.com/pkg"} {
		if err := ValidateUpstreamURL(u); err != nil {
			t.Errorf("T062 %q 应通过: %v", u, err)
		}
	}
	for _, u := range []string{"--no-sandbox", "/local/path", "file:///etc/passwd", "javascript:alert(1)"} {
		if err := ValidateUpstreamURL(u); err == nil {
			t.Errorf("T063 %q 应被拒绝", u)
		}
	}
}

func TestT068ToT071StripFileExtensions(t *testing.T) {
	cases := map[string][]string{
		"T068": {"8.2.92-amd64-web.deb:8.2.92", "8.2.92-amd64.deb:8.2.92", "8.2.92-web.deb:8.2.92", "8.2.92-linux.deb:8.2.92", "8.2.92-win.exe:8.2.92", "8.2.92-x64.deb:8.2.92"},
		"T069": {"2.3.7.0-uos-amd64.deb:2.3.7.0", "2.3.7.0-uos.deb:2.3.7.0", "1.2.3-debian-amd64.deb:1.2.3", "1.2.3-kylin-x64.deb:1.2.3"},
		"T070": {"1.2.3.x86_64.rpm:1.2.3", "1.2.3.amd64.deb:1.2.3", "1.2.3-aarch64.AppImage:1.2.3"},
		"T071": {"1.0.0-alpha.16.deb:1.0.0-alpha.16", "1.0.0-beta.2.deb:1.0.0-beta.2", "2.0.0-rc.1.deb:2.0.0-rc.1", "8.2.92-1.deb:8.2.92-1"},
	}
	for id, list := range cases {
		for _, pair := range list {
			idx := len(pair) - len(splitPair(pair)[1])
			in, want := splitPair(pair)[0], pair[idx:]
			if got := StripFileExtensions(in); got != want {
				t.Errorf("%s Strip(%q)=%q want %q", id, in, got, want)
			}
		}
	}
}

func splitPair(pair string) [2]string {
	for i := len(pair) - 1; i >= 0; i-- {
		if pair[i] == ':' {
			return [2]string{pair[:i], pair[i+1:]}
		}
	}
	return [2]string{pair, ""}
}

func TestT080T081PercentDecode(t *testing.T) {
	cd := "attachment; filename*=UTF-8''nfs-browser_6.0.1-m3%2B16nfs5_amd64.deb"
	if got := PercentDecode(cd); got != "attachment; filename*=UTF-8''nfs-browser_6.0.1-m3+16nfs5_amd64.deb" {
		t.Errorf("T080 = %q", got)
	}
	if PercentDecode("a%zzb") != "a%zzb" || PercentDecode("trailing%") != "trailing%" || PercentDecode("%41") != "A" {
		t.Error("T081 非法/合法序列处理异常")
	}
}

func TestT082RedirectClientsSingleton(t *testing.T) {
	if RedirectClient() != RedirectClient() || InsecureRedirectClient() != InsecureRedirectClient() {
		t.Fatal("重定向客户端应为进程级单例")
	}
}

func TestT078T079FinishCheck(t *testing.T) {
	langs := []string{"Rust", "TypeScript"}
	r := FinishCheck("demo", strp("1.2.3"), strp("MIT"), langs, MissingDebug, "")
	if r.Version == nil || *r.Version != "1.2.3" || r.License == nil || *r.License != "MIT" || len(r.LanguageNames) != 2 {
		t.Fatalf("T078 结果字段丢失: %+v", r)
	}
	for _, m := range []MissingVersionLog{MissingDebug, MissingSilence, MissingWarnURL} {
		r := FinishCheck("demo", nil, nil, []string{"Go"}, m, "https://example.com")
		if r.Version != nil || r.License != nil || len(r.LanguageNames) != 1 || r.LanguageNames[0] != "Go" {
			t.Fatalf("T079 缺版本时应保留语言: %+v", r)
		}
	}
	_ = strp
}
