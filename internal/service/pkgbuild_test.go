// pkgbuild_test.go 覆盖 PKGBUILD 解析推断与本地同步字段合并规则。
package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

func TestParsePKGBUILDUpstreamPriorityAndInference(t *testing.T) {
	content := `pkgname=foo-bin
pkgver=1.2.3beta
url="https://example.com/foo"
_ghurl="https://github.com/acme/foo"
source=("https://github.com/acme/foo/archive/v${pkgver}.tar.gz")
`
	p := ParsePKGBUILD(content, "unused-dir")
	if p.Pkgname != "foo-bin" || p.Pkgver != "1.2.3beta" {
		t.Fatalf("基础字段解析错误: %+v", p)
	}
	if p.UpstreamURL == nil || *p.UpstreamURL != "https://github.com/acme/foo" {
		t.Fatalf("_ghurl 应优先于 url: %+v", p.UpstreamURL)
	}
	if p.PackageType != model.PackageBinary || p.CheckerType != model.CheckerGitHubAPI {
		t.Fatalf("-bin 应推断 Binary+GitHubAPI: %+v", p)
	}
	if !p.CheckBinaryFiles || !p.CheckTestVersions || p.AutoCheckEnabled {
		t.Fatalf("标记推断错误: %+v", p)
	}

	compiled := ParsePKGBUILD("pkgname=bar\nurl=\"https://github.com/acme/bar\"\n", "bar")
	if compiled.CheckerType != model.CheckerGitHubTags {
		t.Fatalf("Compiled+GitHub 应推断 GitHubTags: %v", compiled.CheckerType)
	}
	gitee := ParsePKGBUILD("pkgname=baz\nurl=\"https://gitee.com/acme/baz\"\n", "baz")
	if gitee.CheckerType != model.CheckerGitee {
		t.Fatalf("gitee 应推断 Gitee: %v", gitee.CheckerType)
	}
	gitPkg := ParsePKGBUILD("pkgname=qux-git\nsource=(\"https://github.com/acme/qux/archive/master.tar.gz\")\n", "qux-git")
	if gitPkg.CheckerType != model.CheckerGitHubAPI || gitPkg.PackageType != model.PackageGit {
		t.Fatalf("-git 应推断 Git+GitHubAPI: %+v", gitPkg)
	}
	if gitPkg.UpstreamURL == nil || *gitPkg.UpstreamURL != "https://github.com/acme/qux" {
		t.Fatalf("source 应兜底上游地址: %+v", gitPkg.UpstreamURL)
	}
	fallback := ParsePKGBUILD("url=\"https://example.com\"\n", "dir-name")
	if fallback.Pkgname != "dir-name" {
		t.Fatalf("缺少 pkgname 应兜底目录名: %+v", fallback)
	}
}

func TestSyncFromPkgbuildMergesUserConfig(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()
	if err := st.Initialize(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	root := t.TempDir()
	mkPkg := func(dir, content string) {
		p := filepath.Join(root, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "PKGBUILD"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkPkg("foo-bin", "pkgname=foo-bin\npkgver=1.0\nurl=\"https://github.com/acme/foo\"\n")
	mkPkg("bar", "pkgname=bar\npkgver=2.0\nurl=\"https://github.com/acme/bar\"\n")

	userURL := "https://user-config.example/foo"
	userRegex := "v(\\d+\\.\\d+\\.\\d+)"
	_, err = st.InsertSoftware(&model.SoftwareInfo{
		Pkgname:             "foo-bin",
		UpstreamURL:         &userURL,
		PackageTypeID:       model.PackageCompiled,
		CheckerTypeID:       model.CheckerHTTP,
		AutoCheckEnabled:    true,
		LanguageIDs:         []int64{1},
		VersionExtractRegex: &userRegex,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := SyncFromPkgbuild(st, root, "")
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	if res.Synced != 2 || res.Created != 1 || res.Updated != 1 || res.Failed != 0 {
		t.Fatalf("同步统计错误: %+v", res)
	}
	foo, _ := st.GetSoftwareByName("foo-bin")
	if foo.UpstreamURL == nil || *foo.UpstreamURL != userURL {
		t.Fatalf("用户 upstream_url 应保留: %+v", foo.UpstreamURL)
	}
	if foo.CheckerTypeID != model.CheckerHTTP {
		t.Fatalf("已配置上游时 checker_type 应保留: %v", foo.CheckerTypeID)
	}
	if foo.VersionExtractRegex == nil || *foo.VersionExtractRegex != userRegex {
		t.Fatalf("用户正则应保留: %+v", foo.VersionExtractRegex)
	}
	if len(foo.LanguageIDs) != 1 || foo.LanguageIDs[0] != 1 {
		t.Fatalf("用户语言列表应保留: %+v", foo.LanguageIDs)
	}
	if foo.PackageTypeID != model.PackageBinary || !foo.CheckBinaryFiles || foo.AutoCheckEnabled {
		t.Fatalf("PKGBUILD 推断字段应覆盖: %+v", foo)
	}
	bar, _ := st.GetSoftwareByName("bar")
	if bar == nil || bar.UpstreamURL == nil || *bar.UpstreamURL != "https://github.com/acme/bar" {
		t.Fatalf("新建包应写入推断上游: %+v", bar)
	}
	if bar.CheckerTypeID != model.CheckerGitHubTags || bar.AutoCheckEnabled {
		t.Fatalf("新建包推断错误: %+v", bar)
	}
}
