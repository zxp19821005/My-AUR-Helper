// version_test.go 覆盖 TEST_SEMANTICS T013–T051（上游/AUR 版本解析、清洗规则、过期判定、git 版本）。
package version

import (
	"reflect"
	"testing"
)

func TestT013ToT023ParseUpstream(t *testing.T) {
	cases := []struct {
		raw        string
		normalized string
	}{
		{"1.2.3", "1.2.3"},
		{"v1.2.3", "1.2.3"},
		{"V2.4.6", "2.4.6"},
		{"1.2.3-release", "1.2.3"},
		{"2.4.5-uos", "2.4.5"},
		{"3.0.0-linux", "3.0.0"},
		{"1.2.3-beta1", "1.2.3_beta1"},
		{"1.2.3+build123", "1.2.3"},
		{"v2.4.5-alpha1-release", "2.4.5_alpha1"},
		{"v2.0.1.r0.g30a6260", "2.0.1"},
		{"1.7.0.r0.gb9a08cc", "1.7.0"},
		{"2.0.1.r5.g9a27946", "2.0.1"},
	}
	for _, c := range cases {
		v := ParseUpstream(c.raw)
		if v.Raw != c.raw || v.NormalizedVersion != c.normalized {
			t.Errorf("ParseUpstream(%q) = %+v, want raw=%q normalized=%q", c.raw, v, c.raw, c.normalized)
		}
	}
}

func TestT022ParseWithCustomRules(t *testing.T) {
	rules := DefaultCleanupRules()
	rules.AddPrefix("myapp-")
	rules.AddSuffix("-custom")
	v := ParseUpstreamWithRules("myapp-1.2.3-custom", rules)
	if v.Raw != "myapp-1.2.3-custom" || v.NormalizedVersion != "1.2.3" {
		t.Errorf("自定义规则结果异常: %+v", v)
	}
}

func TestT024NormalizedMatchesParse(t *testing.T) {
	for _, raw := range []string{"1.2.3", "v2.4.5", "1.0.0-beta1", "1.7.0.r0.gb9a08cc", "2.0.5-1", "1.2.3+build123", "1.0.0-release", ""} {
		if got, want := NormalizedUpstream(raw), ParseUpstream(raw).NormalizedVersion; got != want {
			t.Errorf("归一化规则漂移: %q => normalized=%q parse=%q", raw, got, want)
		}
	}
}

func TestT025ToT033AurVersion(t *testing.T) {
	u32 := func(v uint32) *uint32 { return &v }
	str := func(v string) *string { return &v }

	tests := []struct {
		raw        string
		epoch      *uint32
		version    string
		pkgrel     *string
		normalized string
	}{
		{"1.2.3", nil, "1.2.3", nil, "1.2.3"},
		{"1.2.3-1", nil, "1.2.3", str("1"), "1.2.3"},
		{"2:1.2.3", u32(2), "1.2.3", nil, "1.2.3"},
		{"2:1.2.3-4", u32(2), "1.2.3", str("4"), "1.2.3"},
		{"1.2.3-alpha", nil, "1.2.3-alpha", nil, "1.2.3_alpha"},
		{"3:2.4.5-beta1-2", u32(3), "2.4.5-beta1", str("2"), "2.4.5_beta1"},
	}
	for _, tt := range tests {
		v := ParseAur(tt.raw)
		if !reflect.DeepEqual(v.Epoch, tt.epoch) || v.Version != tt.version ||
			!reflect.DeepEqual(v.Pkgrel, tt.pkgrel) || v.NormalizedVersion != tt.normalized {
			t.Errorf("ParseAur(%q) = %+v, want %+v", tt.raw, v, tt)
		}
	}

	if got := ParseAur("2:1.2.3-4").StringFull(); got != "2:1.2.3-4" {
		t.Errorf("StringFull = %q", got)
	}
	if got := ParseAur("2:1.2.3-beta-4").StringComparable(); got != "2:1.2.3_beta" {
		t.Errorf("StringComparable = %q", got)
	}
	for _, raw := range []string{"1.2.3", "1.2.3-1", "2:1.2.3", "1.2.3_alpha", "1.2.3+git"} {
		if !ParseAur(raw).Validate() {
			t.Errorf("Validate(%q) = false, want true", raw)
		}
	}
}

func TestT034ToT042CleanupRules(t *testing.T) {
	rules := DefaultCleanupRules()
	contains := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	if !contains(rules.Prefixes, "v") || !contains(rules.Prefixes, "V") ||
		!contains(rules.Suffixes, "-release") || !contains(rules.Suffixes, "-uos") {
		t.Fatalf("默认规则缺少预期项: %+v", rules)
	}

	rules.AddPrefix("custom-")
	if !contains(rules.Prefixes, "custom-") {
		t.Error("AddPrefix 未生效")
	}
	n := len(rules.Prefixes)
	rules.AddPrefix("v")
	if len(rules.Prefixes) != n {
		t.Error("重复 AddPrefix 应幂等")
	}
	rules.RemovePrefix("v")
	if contains(rules.Prefixes, "v") {
		t.Error("RemovePrefix 未生效")
	}
	rules.AddSuffix("-custom")
	if !contains(rules.Suffixes, "-custom") {
		t.Error("AddSuffix 未生效")
	}
	rules.RemoveSuffix("-release")
	if contains(rules.Suffixes, "-release") {
		t.Error("RemoveSuffix 未生效")
	}
	rules.ExtendPrefixes("app-", "tool-")
	if !contains(rules.Prefixes, "app-") || !contains(rules.Prefixes, "tool-") {
		t.Error("ExtendPrefixes 未生效")
	}
	rules.ExtendSuffixes("-win", "-mac")
	if !contains(rules.Suffixes, "-win") || !contains(rules.Suffixes, "-mac") {
		t.Error("ExtendSuffixes 未生效")
	}
	rules.ClearPrefixes()
	rules.ClearSuffixes()
	if len(rules.Prefixes) != 0 || len(rules.Suffixes) != 0 {
		t.Error("ClearPrefixes/ClearSuffixes 未清空")
	}
}

func TestT043EpochMustNotBeDropped(t *testing.T) {
	if CompareVersions("2:1.2.3", "1.9.9") != GreaterThan {
		t.Error("epoch 比较错误")
	}
	if IsOutdated("2:1.2.3", "1.9.9") {
		t.Error("带 epoch 的 AUR 不应判为过时")
	}
	if CompareVersions("1:1.2.3", "2:1.2.3") != LessThan {
		t.Error("epoch 比较错误")
	}
}

func TestT044PkgrelPassedThrough(t *testing.T) {
	if CompareVersions("1.2.3-5", "1.2.3") != GreaterThan {
		t.Error("pkgrel 比较高")
	}
	if IsOutdated("1.2.3-5", "1.2.3") {
		t.Error("AUR pkgrel 更高不应判过时")
	}
	if CompareVersions("1.2.3-1", "1.2.3-2") != LessThan {
		t.Error("pkgrel 比较低")
	}
}

func TestT045GitDescribeRevisionNotDiscarded(t *testing.T) {
	if CompareVersions("2.0.1.r0.g30a6260", "v2.0.1.r5.g9a27946") != LessThan {
		t.Error("git describe 比较错误")
	}
	if !IsOutdated("2.0.1.r0.g30a6260", "2.0.1.r5.g9a27946") {
		t.Error("git describe 应判为过时")
	}
}

func TestT046NormalizationStripsTagNoise(t *testing.T) {
	for _, up := range []string{"v1.2.3", "1.2.3-release", "1.2.3+build7"} {
		if CompareVersions("1.2.3", up) != Equal {
			t.Errorf("1.2.3 vs %q 应为 Equal", up)
		}
	}
}

func TestAurDotPrereleaseMatchesUpstreamDash(t *testing.T) {
	const aurVer = "1.0.0.beta.151.r0.g6381476-1"
	const upstreamVer = "1.0.0-beta.151.r0.g6381476"
	if IsOutdatedWithAurSignal(aurVer, upstreamVer, false, "18xx-maker-git") {
		t.Fatalf("分隔符不同但版本相同的 AUR 包不应判过时: %s vs %s", aurVer, upstreamVer)
	}
	if CompareVersions(aurVer, upstreamVer) == LessThan {
		t.Fatalf("比较结果不应为 LessThan: %s vs %s", aurVer, upstreamVer)
	}
	if CompareVersions("1.0.0-beta.151", "1.0.0.beta.151") != Equal {
		t.Fatal("- 与 . 分隔的等值版本应判 Equal")
	}
}

func TestT047AurUpdateClearsOutdated(t *testing.T) {
	if IsOutdatedWithAurSignal("3.0.9-1", "3.0.9", false, "calmly-writer-bin") {
		t.Error("AUR 版本已追平不应判过时")
	}
}

func TestT048AurOutOfDateSignal(t *testing.T) {
	if !IsOutdatedWithAurSignal("1.2.3", "1.2.4", false, "pkg-a") {
		t.Error("vercmp 落后应提示更新")
	}
	if !IsOutdatedWithAurSignal("1.2.3", "1.2.3", true, "pkg-b") {
		t.Error("同版本 + OutOfDate 应提示更新")
	}
	if IsOutdatedWithAurSignal("1.2.3", "1.2.3", false, "pkg-c") {
		t.Error("同版本无标记不应提示更新")
	}
	if IsOutdatedWithAurSignal("1.2.4", "1.2.3", true, "pkg-d") {
		t.Error("AUR 版本更高时 OutOfDate 不得压过 vercmp")
	}
}

func TestT049RemoveGitDescribe(t *testing.T) {
	cases := map[string]string{
		"1.0.0.beta.118.r0.gc044c59": "1.0.0.beta.118",
		"v2.0.1.r0.g30a6260":         "v2.0.1",
		"1.7.0.r0.gb9a08cc":          "1.7.0",
		"2.0.1.r5.g9a27946":          "2.0.1",
		"1.2.3":                      "1.2.3",
		"1.2.3-beta1":                "1.2.3-beta1",
	}
	for in, want := range cases {
		if got := RemoveGitDescribeMetadata(in); got != want {
			t.Errorf("RemoveGitDescribeMetadata(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestT050ExtractCommitCount(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"r1234.abcdef0", 1234, true},
		{"r0.abcdef0", 0, true},
		{"r99999.abcdef0", 99999, true},
		{"1.2.3", 0, false},
		{"v1.2.3", 0, false},
		{"1.2.3.r0.gabcdef0", 0, false},
	}
	for _, c := range cases {
		got, ok := ExtractCommitCount(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ExtractCommitCount(%q) = (%d,%v), want (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestT051IsRFormat(t *testing.T) {
	for _, in := range []string{"r1234.abcdef0", "r0.abcdef0", "r99999.abcdef0"} {
		if !IsRFormat(in) {
			t.Errorf("IsRFormat(%q) = false, want true", in)
		}
	}
	for _, in := range []string{"1.2.3", "v1.2.3", "1.2.3.r0.gabcdef0", "r1234", "r1234.abc"} {
		if IsRFormat(in) {
			t.Errorf("IsRFormat(%q) = true, want false", in)
		}
	}
}
