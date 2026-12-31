// github_test.go 覆盖 T064–T067、T072–T077、T083。
package github

import (
	"regexp"
	"strings"
	"testing"
)

func TestT064ToT067GraphQLQuery(t *testing.T) {
	q := BuildQuery([][2]string{{"owner", "repo"}})
	if !strings.Contains(q, "orderBy: { field: TAG_COMMIT_DATE, direction: DESC }") {
		t.Errorf("T064 缺少 TAG_COMMIT_DATE: %s", q)
	}
	idx := strings.Index(q, "refs(")
	if idx < 0 {
		t.Fatal("T064 缺少 refs 段")
	}
	seg := q[idx:]
	if end := strings.Index(seg, ")"); end >= 0 {
		seg = seg[:end]
	}
	if strings.Contains(seg, "CREATED_AT") {
		t.Errorf("T064 refs 段不得含 CREATED_AT: %s", seg)
	}
	if strings.Contains(q, "pushedAt") {
		t.Errorf("T065 查询不得含 pushedAt: %s", q)
	}
	if RefsPageLimit > 100 {
		t.Errorf("T066 REFS_PAGE_LIMIT=%d > 100", RefsPageLimit)
	}
	if !strings.Contains(q, "refs(first: 100,") {
		t.Errorf("T066 缺少 refs(first: 100,: %s", q)
	}
	q2 := BuildQuery([][2]string{{"o1", "r1"}, {"o2", "r2"}})
	if !strings.HasPrefix(q2, `query { r0: repository(owner: "o1", name: "r1"`) {
		t.Errorf("T067 别名起点异常: %s", q2)
	}
	if !strings.Contains(q2, `r1: repository(owner: "o2", name: "r2"`) {
		t.Errorf("T067 第二个别名异常: %s", q2)
	}
}

func TestT072T073HasFileExtension(t *testing.T) {
	assets := []string{
		`_(\d+\.\d+\.\d+)_amd64\.deb`, `x86_64.rpm`, `Anytxt_(\d+\.\d+\.\d+)_Linux_X86_64\.deb`,
		`browser360-cn-stable_([0-9.]+-[0-9]+)_amd64\.deb`, `(\d+(?:\.\d+)+)-x86_64\.rpm`,
		`Plexamp-(\d+\.\d+\.\d+)\.AppImage`, `-(\d+\.\d+\.\d+)\.pacman`, `115br_v(\d+(?:\.\d+)*)\.deb`,
		`-linux-x64-`, `_linux_`, `[Vv](\d+(?:\.\d+)+)_linux`,
	}
	for _, rx := range assets {
		if !HasFileExtension(rx) {
			t.Errorf("T072 应识别为 asset 正则: %s", rx)
		}
	}
	tags := []string{`v17\.\d+\.\d+`, `v2\.\d+\.\d+`, `v30\.\d+\.\d+\+wvcus`, `^v?(\d+\.\d+\.\d+)`, `V(\d+\.\d+\.\d+)`, `ubuntu\s*(\d+\.\d+\.\d+\.\d+)`}
	for _, rx := range tags {
		if HasFileExtension(rx) {
			t.Errorf("T073 应为 tag 正则: %s", rx)
		}
	}
}

func TestT074AssetRegexNeverMatchesTags(t *testing.T) {
	re := regexp.MustCompile(`_(\d+\.\d+\.\d+)_amd64\.deb`)
	for _, tag := range []string{"v2.1.0", "v2.0.0", "v1.3.1", "v1.3.0", "v1.0.0"} {
		if re.MatchString(tag) {
			t.Errorf("T074 asset 正则不应匹配 tag %s", tag)
		}
	}
	if !re.MatchString("ai-assistant-studio_1.3.1_amd64.deb") {
		t.Error("T074 asset 正则应匹配目标资产")
	}
}

func TestT075ToT077ReleaseChannel(t *testing.T) {
	all := []string{"v2026.12.7-canary.907", "v0.27.5-beta.5", "v0.27.4", "v0.27.3"}
	ch := ChannelFromAssetRegex(`affine-([^-]+-stable)-linux-x64\.deb`)
	if ch == nil || ch.Kind != ChannelStable {
		t.Fatalf("T075 channel=%+v", ch)
	}
	got := FilterByChannel(all, ch)
	if len(got) != 2 || got[0] != "v0.27.4" || got[1] != "v0.27.3" {
		t.Fatalf("T075 filtered=%v", got)
	}
	ch2 := ChannelFromAssetRegex(`affine-([^-]+-canary)-linux-x64\.deb`)
	if ch2 == nil || ch2.Kind != ChannelPrerelease || ch2.Token != "canary" {
		t.Fatalf("T076 channel=%+v", ch2)
	}
	all2 := []string{"v0.27.4", "v2026.12.7-canary.907", "v2026.12.6-canary.904"}
	got2 := FilterByChannel(all2, ch2)
	if len(got2) != 2 || got2[0] != "v2026.12.7-canary.907" || got2[1] != "v2026.12.6-canary.904" {
		t.Fatalf("T076 filtered=%v", got2)
	}
	if ChannelFromAssetRegex(`_(\d+\.\d+\.\d+)_amd64\.deb`) != nil {
		t.Error("T077 无通道词应返回 nil")
	}
	all3 := []string{"v2.1.0", "v2.0.0", "v1.3.1"}
	got3 := FilterByChannel(all3, nil)
	if len(got3) != 3 || got3[0] != all3[0] || got3[2] != all3[2] {
		t.Fatalf("T077 filtered=%v", got3)
	}
}

func TestT083APIURLs(t *testing.T) {
	cases := map[string]string{
		GraphQLURL():                       "https://api.github.com/graphql",
		RepoURL("o", "r"):                  "https://api.github.com/repos/o/r",
		LatestReleaseURL("o", "r"):         "https://api.github.com/repos/o/r/releases/latest",
		ReleasesURL("o", "r", 30, 2):       "https://api.github.com/repos/o/r/releases?per_page=30&page=2",
		ReleaseTagURL("o", "r", "v1.2"):    "https://api.github.com/repos/o/r/releases/tags/v1.2",
		TagsPageURL("o", "r", 100, 1):      "https://api.github.com/repos/o/r/tags?per_page=100&page=1&sort=pushed_at&direction=desc",
		TagsFirstURL("o", "r", 1):          "https://api.github.com/repos/o/r/tags?per_page=1",
		CommitsURL("o", "r", "main"):       "https://api.github.com/repos/o/r/commits?sha=main&per_page=1",
		CommitsURL("o", "r", "6.0+"):       "https://api.github.com/repos/o/r/commits?sha=6.0%2B&per_page=1",
		CompareURL("o", "r", "v1", "main"): "https://api.github.com/repos/o/r/compare/v1...main",
		LicenseURL("o", "r"):               "https://api.github.com/repos/o/r/license",
		LanguagesURL("o", "r"):             "https://api.github.com/repos/o/r/languages",
	}
	if APIBase != "https://api.github.com" {
		t.Errorf("T083 APIBase=%s", APIBase)
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("T083 got=%s want=%s", got, want)
		}
	}
}
