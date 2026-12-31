// p3_core_test.go 覆盖 P3 新增服务：软件 CRUD、设置、仪表盘、枚举、PKGBUILD 与软件更新。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/cache"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func TestSoftwareCRUDAndList(t *testing.T) {
	st := newTestStore(t)
	svc := NewSoftwareService(st)
	up := "https://github.com/acme/foo"
	id, err := svc.AddSoftware(SoftwareFormInput{
		Pkgname: "foo-bin", UpstreamURL: &up, PackageTypeID: int(model.PackageBinary),
		CheckerTypeID: int(model.CheckerGitHubAPI), AutoCheckEnabled: true,
	})
	if err != nil || id == 0 {
		t.Fatalf("新增失败: %v", err)
	}
	entry, err := svc.GetSoftwareListEntry("foo-bin")
	if err != nil || entry == nil || entry.Pkgname != "foo-bin" {
		t.Fatalf("列表条目不符: %+v err=%v", entry, err)
	}
	// 缺 ID 更新应报 INVALID_INPUT
	if err := svc.UpdateSoftware(SoftwareFormInput{Pkgname: "foo-bin"}); err == nil {
		t.Fatal("缺 software_id 应报错")
	}
	flag := true
	description := "hello"
	if err := svc.UpdateSoftware(SoftwareFormInput{
		SoftwareID: &id, Pkgname: "foo-bin", UpstreamURL: &up,
		PackageTypeID: int(model.PackageBinary), CheckerTypeID: int(model.CheckerGitHubAPI),
		IsOutdated: &flag,
	}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: id, Pkgdesc: &description}); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetSoftwareDetail("foo-bin")
	if err != nil || detail == nil || !detail.IsOutdated {
		t.Fatalf("详情不符: %+v err=%v", detail, err)
	}
	if detail.AurPkgdesc == nil || *detail.AurPkgdesc != description {
		t.Fatalf("描述不符: %+v", detail)
	}
	// 许可证与语言
	licJSON := `["MIT"]`
	if err := svc.SetSoftwareLicense(id, &licJSON); err != nil {
		t.Fatalf("设置许可证失败: %v", err)
	}
	langID, err := st.GetOrCreateLanguageID("Go")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSoftwareLanguage(id, &langID); err != nil {
		t.Fatalf("设置语言失败: %v", err)
	}
	sw, _ := svc.GetSoftware("foo-bin")
	if len(sw.LanguageIDs) != 1 || sw.LanguageIDs[0] != langID {
		t.Fatalf("语言未写入: %+v", sw.LanguageIDs)
	}
	// 搜索与视图
	found, err := svc.SearchSoftware("foo")
	if err != nil || len(found) != 1 {
		t.Fatalf("搜索结果不符: %+v err=%v", found, err)
	}
	views, err := svc.ListSoftwareView()
	if err != nil || len(views) != 1 {
		t.Fatalf("列表视图不符: %+v err=%v", views, err)
	}
	// 相邻导航
	prev, next, err := svc.GetPrevNextSoftware("foo-bin")
	if err != nil || prev != nil || next != nil {
		t.Fatalf("导航不符: %v %v %v", prev, next, err)
	}
	// 批量删除
	if _, err := svc.AddSoftware(SoftwareFormInput{Pkgname: "bar", PackageTypeID: int(model.PackageCompiled), CheckerTypeID: int(model.CheckerManual)}); err != nil {
		t.Fatal(err)
	}
	deleted, err := svc.BatchDeleteSoftware([]string{"foo-bin", "bar", "not-exist"})
	if err != nil || deleted != 2 {
		t.Fatalf("批量删除应成功 2 个: %d err=%v", deleted, err)
	}
	if _, err := svc.GetSoftware("foo-bin"); err != nil {
		t.Fatalf("删除后查询不应报错: %v", err)
	}
	if err := svc.DeleteSoftware(id); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsAndDashboardServices(t *testing.T) {
	st := newTestStore(t)
	mgr := cache.NewManager(cache.ConfigFromLookup(func(string) (string, bool) { return "", false }))
	ss := &SettingsService{Store: st, Cache: mgr}
	if err := ss.SetSetting("aur_packages_dir", "/tmp/aur"); err != nil {
		t.Fatalf("写设置失败: %v", err)
	}
	got, err := ss.GetSetting("aur_packages_dir")
	if err != nil || got == nil || got.Value != "/tmp/aur" {
		t.Fatalf("设置缓存未失效或值不符: %+v err=%v", got, err)
	}
	all, err := ss.GetSettings()
	if err != nil || len(all) == 0 {
		t.Fatalf("读取全部设置失败: %v", err)
	}
	if _, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: "x", PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerManual}); err != nil {
		t.Fatal(err)
	}
	stats, err := (&DashboardService{Store: st}).GetDashboardStats()
	if err != nil || stats.PkgTotal != 1 {
		t.Fatalf("仪表盘统计不符: %+v err=%v", stats, err)
	}
}

func TestEnumServiceLicensesAndLanguages(t *testing.T) {
	st := newTestStore(t)
	mgr := cache.NewManager(cache.ConfigFromLookup(func(string) (string, bool) { return "", false }))
	svc := &EnumService{Store: st, Cache: mgr}
	id, err := svc.AddLicense("MIT", "MIT License")
	if err != nil || id == 0 {
		t.Fatalf("新增许可证失败: %v", err)
	}
	if _, err := svc.GetLicenses(); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateLicense(id, "MIT", "MIT License v2"); err != nil {
		t.Fatal(err)
	}
	lic, err := svc.GetLicense(id)
	if err != nil || lic == nil || lic.FullName != "MIT License v2" {
		t.Fatalf("更新后未失效缓存: %+v err=%v", lic, err)
	}
	if err := svc.DeleteLicense(id); err != nil {
		t.Fatal(err)
	}
	short := "Go"
	lid, err := svc.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "Golang", ShortName: &short})
	if err != nil || lid == 0 {
		t.Fatalf("upsert 语言失败: %v", err)
	}
	langs, err := svc.GetLanguages()
	if err != nil {
		t.Fatalf("语言列表失败: %v", err)
	}
	hasGolang := false
	for _, l := range langs {
		if l.Name == "Golang" && l.ShortName != nil && *l.ShortName == "Go" {
			hasGolang = true
		}
	}
	if !hasGolang {
		t.Fatalf("语言列表应含 Golang(Go): %+v", langs)
	}
	if err := svc.DeleteLanguage("Golang"); err != nil {
		t.Fatal(err)
	}
	langs, _ = svc.GetLanguages()
	for _, l := range langs {
		if l.Name == "Golang" {
			t.Fatal("Golang 应已删除")
		}
	}
}

func TestPkgbuildParseAndRewrite(t *testing.T) {
	pv, pr, hasV, hasR := ParsePkgverPkgrel("pkgname=foo\npkgver=1.2.3\npkgrel=2\nsha256sums=('abc')\n")
	if pv != "1.2.3" || pr != "2" || !hasV || !hasR {
		t.Fatalf("解析不符: %q %q %v %v", pv, pr, hasV, hasR)
	}
	content := "pkgname=foo\npkgver=1.2.3\npkgrel=2\nsha256sums=('abc')\n"
	rewritten, diff, oldV, oldR, err := BuildRewrite(content, "1.3.0")
	if err != nil {
		t.Fatalf("改写失败: %v", err)
	}
	if oldV != "1.2.3" || oldR != "2" {
		t.Fatalf("旧值不符: %q %q", oldV, oldR)
	}
	want := "pkgname=foo\npkgver=1.3.0\npkgrel=1\nsha256sums=('abc')\n"
	if rewritten != want {
		t.Fatalf("改写结果不符:\n%q\nwant:\n%q", rewritten, want)
	}
	if !strings.Contains(diff, "- pkgver=1.2.3\n+ pkgver=1.3.0") || !strings.Contains(diff, "- pkgrel=2\n+ pkgrel=1") {
		t.Fatalf("diff 不符: %q", diff)
	}
	// 末尾无换行应保留无换行
	noNL := "pkgver=1.0\npkgrel=1"
	out, _, _, _, err := BuildRewrite(noNL, "2.0")
	if err != nil || strings.HasSuffix(out, "\n") {
		t.Fatalf("末尾换行应保持无: %q err=%v", out, err)
	}
	// 缺少 pkgver 报 PARSE_ERROR
	if _, _, _, _, err := BuildRewrite("pkgname=foo\n", "1.0"); err == nil {
		t.Fatal("缺少 pkgver 应报错")
	}
	// ValidatePkgname
	for _, bad := range []string{"", "../x", "a/b", strings.Repeat("a", 129)} {
		if err := ValidatePkgname(bad); err == nil {
			t.Fatalf("非法包名应拒绝: %q", bad)
		}
	}
	if err := ValidatePkgname("electron10-bin"); err != nil {
		t.Fatalf("合法包名被拒: %v", err)
	}
	// ReadLocalPkgbuild + BackupAndWrite
	root := t.TempDir()
	dir := filepath.Join(root, "foo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "PKGBUILD")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	local, err := ReadLocalPkgbuild(root, "foo")
	if err != nil || local == nil || local.Pkgver != "1.2.3" || local.Pkgrel != "2" {
		t.Fatalf("读取本地 PKGBUILD 不符: %+v err=%v", local, err)
	}
	if missing, err := ReadLocalPkgbuild(root, "missing"); err != nil || missing != nil {
		t.Fatalf("缺失应返回 nil,nil: %v %v", missing, err)
	}
	bak, err := BackupAndWrite(path, rewritten)
	if err != nil {
		t.Fatalf("写回失败: %v", err)
	}
	if bak != filepath.Join(dir, "PKGBUILD.bak") {
		t.Fatalf("备份路径不符: %s", bak)
	}
	orig, _ := os.ReadFile(bak)
	if string(orig) != content {
		t.Fatalf("备份内容应为原文: %q", orig)
	}
	cur, _ := os.ReadFile(path)
	if string(cur) != rewritten {
		t.Fatalf("写回内容不符: %q", cur)
	}
}
