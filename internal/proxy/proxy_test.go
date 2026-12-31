// proxy_test.go 覆盖 T130–T138（代理 URL 规整、测试 URL 拼接、fixture 解析）。
package proxy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func TestT130ToT135BuildAndHost(t *testing.T) {
	cases := []struct {
		in    string
		base  string
		strip bool
	}{
		{"https://cdn.akaere.online/https://github.com", "https://cdn.akaere.online", false},
		{"https://down.npee.cn/?https://github.com", "https://down.npee.cn", false},
		{"https://cdn.crashmc.com/", "https://cdn.crashmc.com", false},
		{"https://cors.isteed.cc/github.com", "https://cors.isteed.cc", true},
	}
	for _, c := range cases {
		base, strip := NormalizeProxyURL(c.in)
		if base != c.base || strip != c.strip {
			t.Errorf("NormalizeProxyURL(%q)=(%q,%v), want (%q,%v)", c.in, base, strip, c.base, c.strip)
		}
	}
	u, err := BuildTestURL("https://cdn.crashmc.com/", "https://github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md", false)
	if err != nil || u != "https://cdn.crashmc.com/https://github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md" {
		t.Errorf("T131 BuildTestURL=%q err=%v", u, err)
	}
	u, err = BuildTestURL("https://cors.isteed.cc/github.com", "https://github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md", true)
	if err != nil || u != "https://cors.isteed.cc/github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md" {
		t.Errorf("T132 BuildTestURL=%q err=%v", u, err)
	}
	u, _ = BuildTestURL("https://cdn.crashmc.com/", "/github.com/foo", false)
	if u != "https://cdn.crashmc.com/github.com/foo" {
		t.Errorf("T133 BuildTestURL=%q", u)
	}
	if _, err := BuildTestURL("https://cdn.crashmc.com/", "", false); err == nil {
		t.Error("T134 空目标应报错")
	}
	if got := ExtractHost("ssh://git@ssh.github.com:443"); got != "ssh.github.com" {
		t.Errorf("T135 ExtractHost=%q", got)
	}
	if got := ExtractHost("https://cdn.crashmc.com/"); got != "cdn.crashmc.com" {
		t.Errorf("T135 ExtractHost=%q", got)
	}
}

func TestT136T137ParseFixture(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "proxy_rules.js"))
	if err != nil {
		t.Fatal(err)
	}
	proxies := ParseJSContent(string(b))
	counts := map[model.ProxyType]int{}
	for _, p := range proxies {
		counts[p.ProxyType]++
	}
	if counts[model.ProxyDownload] != 30 || counts[model.ProxyClone] != 5 || counts[model.ProxyRaw] != 8 || counts[model.ProxySSH] != 1 || len(proxies) != 44 {
		t.Fatalf("T136 代理数量异常: download=%d clone=%d raw=%d ssh=%d total=%d",
			counts[model.ProxyDownload], counts[model.ProxyClone], counts[model.ProxyRaw], counts[model.ProxySSH], len(proxies))
	}
	commented := []string{
		"https://gh.api.99988866.xyz/https://github.com",
		"https://hub.glowp.xyz/https://github.com",
		"https://gitdl.cn/https://github.com",
		"https://gitproxy.click/https://github.com",
		"https://cdn.moran233.xyz/https://github.com",
	}
	for _, banned := range commented {
		for _, p := range proxies {
			if p.URL == banned {
				t.Errorf("T137 被注释 URL 不应导入: %s", banned)
			}
		}
	}
}

func TestT138NormalizeInferFromScriptEntry(t *testing.T) {
	cases := []struct {
		in    string
		base  string
		strip bool
	}{
		{"https://cors.isteed.cc/github.com", "https://cors.isteed.cc", true},
		{"https://cdn.crashmc.com/https://github.com", "https://cdn.crashmc.com", false},
		{"https://down.npee.cn/?https://github.com", "https://down.npee.cn", false},
		{"https://cdn.crashmc.com/", "https://cdn.crashmc.com", false},
	}
	for _, c := range cases {
		b, s := NormalizeProxyURL(c.in)
		if b != c.base || s != c.strip {
			t.Errorf("T138 Normalize(%q)=(%q,%v)", c.in, b, s)
		}
	}
}
