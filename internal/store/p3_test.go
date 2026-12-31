// p3_test.go 覆盖 P3 新增的 store 查询：仪表盘统计、枚举、代理与软件详情。
package store

import (
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func newP3Store(t *testing.T) *Store {
	t.Helper()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := st.Initialize(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestDashboardStatsCounts(t *testing.T) {
	st := newP3Store(t)
	sid1, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: "pkg-a", PackageTypeID: model.PackageBinary, CheckerTypeID: model.CheckerGitHubAPI})
	if err != nil {
		t.Fatal(err)
	}
	sid2, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: "pkg-b", PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerManual, IsOutdated: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSoftwareOutdated(sid1, true); err != nil {
		t.Fatal(err)
	}
	_ = sid2
	// 软件、备份、缓存、代理、枚举
	if _, err := st.InsertBackupSoftware(&model.BackupSoftware{Name: "pkg-a", Filename: "pkg-a-1.0-1-x86_64.pkg.tar.zst", Pkgver: "1.0", Pkgrel: "1", Arch: "x86_64", FullPath: "/tmp/x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertCacheSoftware(&model.CacheSoftware{Name: "pkg-a", Filename: "pkg-a-1.0-1-x86_64.pkg.tar.zst", Pkgver: "1.0", Pkgrel: "1", Arch: "x86_64", CacheDirectory: "/tmp", FullPath: "/tmp/x"}); err != nil {
		t.Fatal(err)
	}
	pid, err := st.InsertProxy(&model.ProxyInfo{ProxyName: "p1", ProxyType: model.ProxyDownload, URL: "http://127.0.0.1:8080", IsActive: true})
	if err != nil || pid == 0 {
		t.Fatalf("插入代理失败: id=%d err=%v", pid, err)
	}
	if _, err := st.InsertProxy(&model.ProxyInfo{ProxyName: "p2", ProxyType: model.ProxyClone, URL: "socks5://127.0.0.1:1080"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLicense(&model.EnumLicense{SPDXID: "MIT", FullName: "MIT License"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "Go"}); err != nil {
		t.Fatal(err)
	}
	stats, err := st.GetDashboardStats()
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if stats.PkgTotal != 2 || stats.PkgOutdated != 2 || stats.PkgUpdated != 0 {
		t.Fatalf("软件统计不符: %+v", stats)
	}
	if stats.BackupTotal != 1 || stats.CacheTotal != 1 {
		t.Fatalf("备份/缓存统计不符: %+v", stats)
	}
	if stats.ProxyTotal != 2 || stats.ProxyActive != 1 {
		t.Fatalf("代理统计不符: %+v", stats)
	}
	if stats.LicenseTotal < 1 || stats.LanguageTotal < 1 {
		t.Fatalf("枚举统计不符: %+v", stats)
	}
}

func TestEnumsLicenseAndLanguage(t *testing.T) {
	st := newP3Store(t)
	id1, err := st.UpsertLicense(&model.EnumLicense{SPDXID: "MIT", FullName: "MIT License"})
	if err != nil || id1 <= 0 {
		t.Fatalf("插入许可证失败: %v", err)
	}
	// 冲突更新后应返回同一条记录的 ID
	id2, err := st.UpsertLicense(&model.EnumLicense{SPDXID: "MIT", FullName: "MIT Updated"})
	if err != nil {
		t.Fatal(err)
	}
	if id2 != 0 && id2 != id1 {
		// 实现可能返回 0 表示冲突更新，统一用 GetAll 校验最终值
		t.Logf("冲突 upsert 返回 id=%d（原 id=%d）", id2, id1)
	}
	lics, err := st.GetAllLicenses()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range lics {
		if l.SPDXID == "MIT" && l.FullName == "MIT Updated" {
			found = true
		}
	}
	if !found {
		t.Fatalf("冲突后许可证应更新: %+v", lics)
	}
	lid, err := st.GetOrCreateLicenseID(nil)
	if err != nil || lid != nil {
		t.Fatalf("nil spdx 应返回 nil: lid=%v err=%v", lid, err)
	}
	s := "MIT"
	lid, err = st.GetOrCreateLicenseID(&s)
	if err != nil || lid == nil {
		t.Fatalf("应为 MIT 返回 ID: %v", err)
	}

	lid1, err := st.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "Rust"})
	if err != nil || lid1 <= 0 {
		t.Fatal(err)
	}
	short := "Rs"
	_, _ = st.UpsertLanguage(&model.EnumProgrammingLanguage{Name: "Rust", ShortName: &short})
	langs, err := st.GetAllLanguages()
	if err != nil || len(langs) == 0 {
		t.Fatalf("读取语言失败: %v", err)
	}
	// 排序按 name
	for i := 1; i < len(langs); i++ {
		if langs[i-1].Name > langs[i].Name {
			t.Fatalf("语言未按 name 排序: %+v", langs)
		}
	}
	ids, err := st.ResolveLanguageIDs([]string{"Rust", "Go"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("ResolveLanguageIDs 失败: ids=%v err=%v", ids, err)
	}
	gid, err := st.GetOrCreateLanguageID("Go")
	if err != nil || gid <= 0 {
		t.Fatal(err)
	}
	if err := st.DeleteLanguage("Go"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetOrCreateLanguageID("Go"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteLicenseByID(id1); err != nil {
		t.Fatal(err)
	}
}

func TestProxiesCRUDAndStats(t *testing.T) {
	st := newP3Store(t)
	pid, err := st.InsertProxy(&model.ProxyInfo{ProxyName: "p1", ProxyType: model.ProxyDownload, URL: "http://127.0.0.1:7890", IsActive: true})
	if err != nil || pid == 0 {
		t.Fatal(err)
	}
	// 重复 URL 插入应被忽略（返回 0）
	dup, err := st.InsertProxy(&model.ProxyInfo{ProxyName: "dup", ProxyType: model.ProxyDownload, URL: "http://127.0.0.1:7890"})
	if err != nil {
		t.Fatal(err)
	}
	if dup != 0 {
		t.Fatalf("重复代理应忽略，实际 id=%d", dup)
	}
	if err := st.UpdateProxy(pid, "p1-new", "http://127.0.0.1:7891", "socks5"); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateProxyActive(pid, false); err != nil {
		t.Fatal(err)
	}
	active, err := st.GetActiveProxies(model.ProxyDownload)
	if err != nil {
		t.Fatal(err)
	}
	_ = active
	status := "success"
	lat := int64(120)
	if _, err := st.InsertProxyTest(&model.ProxyTest{ProxyID: pid, TestTime: &status, SuccessCount: 1, FailCount: 0, AvgLatency: &lat, LastTestStatus: &status}); err != nil {
		t.Fatal(err)
	}
	latest, err := st.GetLatestProxyTest(pid)
	if err != nil || latest == nil || latest.AvgLatency == nil || *latest.AvgLatency != 120 {
		t.Fatalf("最新测试记录不符: %+v err=%v", latest, err)
	}
	withStats, err := st.GetAllProxiesWithStats()
	if err != nil || len(withStats) != 1 {
		t.Fatalf("列表不符: %+v err=%v", withStats, err)
	}
	if withStats[0].SuccessCount != 1 || withStats[0].ProxyName != "p1-new" {
		t.Fatalf("统计关联不符: %+v", withStats[0])
	}
	if err := st.DeleteProxy(pid); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertProxy(&model.ProxyInfo{ProxyName: "p2", ProxyType: model.ProxyClone, URL: "socks5://127.0.0.1:1080"}); err != nil {
		t.Fatal(err)
	}
	removed, err := st.ClearAllProxies()
	if err != nil || removed != 1 {
		t.Fatalf("清空代理应删 1 条: removed=%d err=%v", removed, err)
	}
}

func TestSoftwareDetailAndUpdateCandidates(t *testing.T) {
	st := newP3Store(t)
	up := "https://github.com/acme/foo"
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "foo", UpstreamURL: &up, PackageTypeID: model.PackageBinary,
		CheckerTypeID: model.CheckerGitHubAPI, IsOutdated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	aurVer := "1.0.0-1"
	desc := "描述"
	dep := "glibc"
	ug := "2.0.0"
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, AurVersion: &aurVer, Pkgdesc: &desc, Depends: &dep}); err != nil {
		t.Fatal(err)
	}
	lc := "Apache-2.0"
	if err := st.UpsertUpstreamInfo(&model.UpstreamInfo{SoftwareID: sid, UpstreamVersion: &ug, UpstreamLicenseID: &lc}); err != nil {
		t.Fatal(err)
	}
	detail, err := st.GetSoftwareDetailByName("foo")
	if err != nil || detail == nil {
		t.Fatalf("详情查询失败: %v", err)
	}
	if detail.Pkgname != "foo" || detail.AurVersion == nil || *detail.AurVersion != aurVer {
		t.Fatalf("AUR 字段不符: %+v", detail)
	}
	if detail.UpstreamVersion == nil || *detail.UpstreamVersion != ug {
		t.Fatalf("上游字段不符: %+v", detail)
	}
	if detail.AurPkgdesc == nil || *detail.AurPkgdesc != desc || detail.Depends == nil || *detail.Depends != dep {
		t.Fatalf("AUR 扩展字段不符: %+v", detail)
	}
	detail, _ = st.GetSoftwareDetailByName("foo")
	if detail.AurLicenseName != nil {
		t.Fatalf("未设许可证时应为 nil: %v", *detail.AurLicenseName)
	}
	if detail.UpstreamLicenseName == nil || *detail.UpstreamLicenseName != "Apache-2.0" {
		t.Fatalf("上游许可证不符: %v", detail.UpstreamLicenseName)
	}
	if _, err := st.GetSoftwareDetailByName("missing"); err != nil {
		t.Fatalf("不存在的包应返回 (nil,nil): %v", err)
	}
	// 相邻导航：按 pkgname 排序
	for _, n := range []string{"aaa", "zzz"} {
		if _, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: n, PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerManual}); err != nil {
			t.Fatal(err)
		}
	}
	prev, next, err := st.GetPrevNextSoftware("foo")
	if err != nil {
		t.Fatal(err)
	}
	if prev == nil || *prev != "aaa" || next == nil || *next != "zzz" {
		t.Fatalf("导航不符: prev=%v next=%v", prev, next)
	}
	// 更新候选只含 is_outdated=1 且有上游版本的包
	cands, err := st.ListUpdateCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].Pkgname != "foo" {
		t.Fatalf("更新候选不符: %+v", cands)
	}
	uv, err := st.GetUpstreamVersionFor("foo")
	if err != nil || uv == nil || *uv != ug {
		t.Fatalf("取上游版本失败: %v %v", uv, err)
	}
	if v, err := st.GetUpstreamVersionFor("aaa"); err != nil || v != nil {
		t.Fatalf("无上游版本应返回 nil: %v %v", v, err)
	}
}
