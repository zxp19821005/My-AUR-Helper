// tests_aur_sync_test.go 覆盖 TEST_SEMANTICS T104–T111、T162–T164（AUR 同步写入与重算）。
package store

import (
	"encoding/json"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func setupDB(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("打开内存数据库失败: %v", err)
	}
	if err := s.Initialize(); err != nil {
		t.Fatalf("初始化数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func strPtr(s string) *string { return &s }

func sampleSW(pkgname string, upstream *string) *model.SoftwareInfo {
	return &model.SoftwareInfo{
		Pkgname:          pkgname,
		UpstreamURL:      upstream,
		PackageTypeID:    model.PackageCompiled,
		CheckerTypeID:    model.CheckerGitHubTags,
		AutoCheckEnabled: true,
		LanguageIDs:      []int64{},
	}
}

func TestT104NewPackageUpstreamURLEmpty(t *testing.T) {
	s := setupDB(t)
	sw := sampleSW("foo-bin", strPtr("https://should-not-be-stored.example"))
	sid, created, err := s.UpsertSoftwareFromAur(sw)
	if err != nil || !created || sid == 0 {
		t.Fatalf("首次导入应为新建: sid=%d created=%v err=%v", sid, created, err)
	}
	stored, err := s.GetSoftwareByName("foo-bin")
	if err != nil || stored == nil {
		t.Fatalf("查询失败: %v", err)
	}
	if stored.UpstreamURL != nil {
		t.Fatalf("新建包上游地址必须留空，实际 %q", *stored.UpstreamURL)
	}
}

func TestT105ExistingPackageKeepsUpstreamURL(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertSoftware(sampleSW("bar", strPtr("https://user-configured.example"))); err != nil {
		t.Fatal(err)
	}
	_, created, err := s.UpsertSoftwareFromAur(sampleSW("bar", strPtr("https://aur-homepage.example")))
	if err != nil || created {
		t.Fatalf("已存在包应为更新: created=%v err=%v", created, err)
	}
	stored, _ := s.GetSoftwareByName("bar")
	if stored.UpstreamURL == nil || *stored.UpstreamURL != "https://user-configured.example" {
		t.Fatalf("更新时必须保留原 upstream_url: %v", stored.UpstreamURL)
	}
}

func TestT106ExistingPackageUpdatesInferredFields(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertSoftware(sampleSW("baz-bin", nil)); err != nil {
		t.Fatal(err)
	}
	from := sampleSW("baz-bin", nil)
	from.PackageTypeID = model.PackageBinary
	from.CheckerTypeID = model.CheckerGitHubAPI
	from.CheckBinaryFiles = true
	if _, _, err := s.UpsertSoftwareFromAur(from); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("baz-bin")
	if stored.PackageTypeID != model.PackageBinary || stored.CheckerTypeID != model.CheckerGitHubAPI || !stored.CheckBinaryFiles {
		t.Fatalf("推断字段未更新: %+v", stored)
	}
}

func setupWithUpstream(t *testing.T, pkgname, upstreamVersion string) (*Store, int64) {
	t.Helper()
	s := setupDB(t)
	if _, err := s.InsertSoftware(sampleSW(pkgname, strPtr("https://upstream.example"))); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName(pkgname)
	sid := stored.SoftwareID
	if err := s.UpsertUpstreamInfo(&model.UpstreamInfo{
		SoftwareID:      sid,
		UpstreamVersion: strPtr(upstreamVersion),
	}); err != nil {
		t.Fatal(err)
	}
	return s, sid
}

func TestT107RecomputeOutdatedWhenAurBehind(t *testing.T) {
	s, sid := setupWithUpstream(t, "outdated-bin", "2.0.0")
	if err := s.RecomputeOutdatedFromAur(sid, strPtr("1.0.0-1"), false, "outdated-bin"); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("outdated-bin")
	if !stored.IsOutdated {
		t.Fatal("AUR 落后应标记需更新")
	}
}

func TestT108RecomputeOutdatedClearsWhenAurCatchesUp(t *testing.T) {
	s, sid := setupWithUpstream(t, "caught-bin", "3.0.9")
	if err := s.UpdateSoftwareOutdated(sid, true); err != nil {
		t.Fatal(err)
	}
	if err := s.RecomputeOutdatedFromAur(sid, strPtr("3.0.9-1"), false, "caught-bin"); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("caught-bin")
	if stored.IsOutdated {
		t.Fatal("AUR 追上后应清除标记")
	}
}

func TestT109RecomputeOutdatedSkipsWithoutUpstream(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertSoftware(sampleSW("no-upstream-bin", nil)); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("no-upstream-bin")
	sid := stored.SoftwareID
	if err := s.UpdateSoftwareOutdated(sid, true); err != nil {
		t.Fatal(err)
	}
	if err := s.RecomputeOutdatedFromAur(sid, strPtr("1.0.0-1"), false, "no-upstream-bin"); err != nil {
		t.Fatal(err)
	}
	stored, _ = s.GetSoftwareByName("no-upstream-bin")
	if !stored.IsOutdated {
		t.Fatal("无上游版本时不应翻转已有标记")
	}
}

func TestT110RecomputeOutdatedWithAurOutOfDateSignal(t *testing.T) {
	s, sid := setupWithUpstream(t, "flagged-bin", "1.2.3")
	if err := s.RecomputeOutdatedFromAur(sid, strPtr("1.2.3"), true, "flagged-bin"); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("flagged-bin")
	if !stored.IsOutdated {
		t.Fatal("版本相同 + OutOfDate 应提示更新")
	}
}

func TestT111ExistingConfiguredPackageKeepsCheckerType(t *testing.T) {
	s := setupDB(t)
	initial := sampleSW("115-browser-bin", strPtr("https://appversion.115.com/1/web/1.0/api/chrome"))
	initial.CheckerTypeID = model.CheckerHTTP
	initial.PackageTypeID = model.PackageBinary
	if _, err := s.InsertSoftware(initial); err != nil {
		t.Fatal(err)
	}
	from := sampleSW("115-browser-bin", nil)
	from.PackageTypeID = model.PackageBinary
	from.CheckerTypeID = model.CheckerGitHubAPI
	from.CheckBinaryFiles = true
	if _, _, err := s.UpsertSoftwareFromAur(from); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.GetSoftwareByName("115-browser-bin")
	if stored.CheckerTypeID != model.CheckerHTTP {
		t.Fatalf("检查器类型应保留 Http，实际 %v", stored.CheckerTypeID)
	}
	if stored.PackageTypeID != model.PackageBinary || stored.UpstreamURL == nil || *stored.UpstreamURL != "https://appversion.115.com/1/web/1.0/api/chrome" {
		t.Fatalf("上游地址或包类型被改写: %+v", stored)
	}
}

func TestT162UpsertOneCreatesNewWithEmptyUpstreamURL(t *testing.T) {
	s := setupDB(t)
	data := map[string]any{
		"Name":         "foo-bin",
		"Description":  "测试二进制包",
		"Version":      "1.2.3-1",
		"URL":          "https://aur.example/foo",
		"License":      []any{"MIT"},
		"LastModified": float64(1700000000),
	}
	created, err := s.UpsertOne("foo-bin", data)
	if err != nil || !created {
		t.Fatalf("应为新建: created=%v err=%v", created, err)
	}
	stored, _ := s.GetSoftwareByName("foo-bin")
	if stored.UpstreamURL != nil || stored.PackageTypeID != model.PackageBinary ||
		stored.CheckerTypeID != model.CheckerGitHubAPI || !stored.CheckBinaryFiles {
		t.Fatalf("新建字段异常: %+v", stored)
	}
	aur, _ := s.GetAurInfo(stored.SoftwareID)
	if aur == nil || aur.AurVersion == nil || *aur.AurVersion != "1.2.3-1" {
		t.Fatalf("aur_version 异常: %+v", aur)
	}
	if aur.Pkgdesc == nil || *aur.Pkgdesc != "测试二进制包" || aur.LastSyncError != nil {
		t.Fatalf("pkgdesc/last_sync_error 异常: %+v", aur)
	}
}

func TestT163UpsertOneKeepsExistingUpstreamURL(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertSoftware(sampleSW("bar", strPtr("https://user-configured.example"))); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{
		"Name":        "bar",
		"Description": "已存在的包",
		"Version":     "2.0.0-1",
		"URL":         "https://aur.example/bar",
	}
	created, err := s.UpsertOne("bar", data)
	if err != nil || created {
		t.Fatalf("已存在包应为更新: created=%v err=%v", created, err)
	}
	stored, _ := s.GetSoftwareByName("bar")
	if stored.UpstreamURL == nil || *stored.UpstreamURL != "https://user-configured.example" {
		t.Fatalf("应保留用户 upstream_url: %v", stored.UpstreamURL)
	}
}

func TestT164MergePkgnamesDedupsAndUnions(t *testing.T) {
	local := map[string]struct{}{"a": {}, "b": {}}
	merged := MergePkgnames(local, []string{"b", "c"})
	set := make(map[string]bool)
	for _, n := range merged {
		set[n] = true
	}
	if len(set) != 3 || !set["a"] || !set["b"] || !set["c"] {
		t.Fatalf("并集去重异常: %v", merged)
	}
}

// TestParseAurFieldsJsonNumber 归档路径使用 UseNumber，LastModified/OutOfDate 为 json.Number。
func TestParseAurFieldsJsonNumber(t *testing.T) {
	data := map[string]any{
		"Version":      "1.0.0-1",
		"LastModified": json.Number("1700000000"),
		"OutOfDate":    json.Number("1700000100"),
	}
	f := ParseAurFields(data)
	if f.LastMod == nil || *f.LastMod != 1700000000 {
		t.Fatalf("LastMod 解析失败: %v", f.LastMod)
	}
	if f.OutOfDate == nil || !*f.OutOfDate {
		t.Fatalf("OutOfDate 解析失败: %v", f.OutOfDate)
	}
}
