// check_test.go 覆盖检查管线缓存命中、结果写库与上游 URL 校验。
package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := st.Initialize(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCheckPipelineCacheHitWritesOutdated(t *testing.T) {
	st := newTestStore(t)
	upstream := "https://github.com/acme/foo"
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname:          "foo-bin",
		UpstreamURL:      &upstream,
		PackageTypeID:    model.PackageBinary,
		CheckerTypeID:    model.CheckerGitHubAPI,
		AutoCheckEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	aurVer := "1.0.0-1"
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, AurVersion: &aurVer}); err != nil {
		t.Fatal(err)
	}
	manualID, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname:          "manual-pkg",
		PackageTypeID:    model.PackageCompiled,
		CheckerTypeID:    model.CheckerManual,
		LanguageIDs:      []int64{},
		AutoCheckEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: manualID, AurVersion: &aurVer}); err != nil {
		t.Fatal(err)
	}
	// 预置未过期缓存（tags 最新在前），使检查完全走缓存、不发网络请求。
	if err := st.UpsertCache("acme", "foo", 2, `{"tags":["v2.0.0","v1.0.0"],"releases":[]}`, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewCheckService(st)
	results, err := svc.CheckAllUpstream(context.Background())
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	byName := map[string]string{}
	for _, r := range results {
		byName[r.Pkgname] = r.UpstreamVersion
	}
	if byName["manual-pkg"] != "manual" {
		t.Fatalf("manual 包应返回 manual: %+v", results)
	}
	if byName["foo-bin"] == "" {
		t.Fatalf("缓存命中包应有上游版本: %+v", results)
	}
	sw, _ := st.GetSoftwareByName("foo-bin")
	if !sw.IsOutdated {
		t.Fatalf("上游 2.0.0 > AUR 1.0.0-1 应标记 is_outdated")
	}
	info, err := st.GetUpstreamInfo(sid)
	if err != nil || info == nil || info.UpstreamVersion == nil || *info.UpstreamVersion != "2.0.0" {
		t.Fatalf("upstream_version 应为去 v 的 2.0.0: %+v err=%v", info, err)
	}
	if info.LastChecked == nil || info.LastCheckError != nil {
		t.Fatalf("last_checked 应写入且错误清空: %+v", info)
	}
}

func TestCheckUpstreamVersionRequiresAurVersion(t *testing.T) {
	st := newTestStore(t)
	upstream := "https://example.com"
	_, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname:       "no-aur",
		UpstreamURL:   &upstream,
		CheckerTypeID: model.CheckerManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewCheckService(st)
	if _, err := svc.CheckUpstreamVersion(context.Background(), "no-aur"); err == nil {
		t.Fatalf("缺少 AUR 版本应报错")
	}
	if _, err := svc.CheckUpstreamVersion(context.Background(), "missing"); err == nil {
		t.Fatalf("包不存在应报错")
	}
}

func TestValidateUpstreamURLsClassifiesStatus(t *testing.T) {
	st := newTestStore(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	okURL := srv.URL + "/ok"
	missingURL := srv.URL + "/missing"
	okID, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: "ok-pkg", UpstreamURL: &okURL})
	if err != nil {
		t.Fatal(err)
	}
	missID, err := st.InsertSoftware(&model.SoftwareInfo{Pkgname: "miss-pkg", UpstreamURL: &missingURL})
	if err != nil {
		t.Fatal(err)
	}
	res, err := ValidateUpstreamURLs(context.Background(), st)
	if err != nil || res.Total != 2 || res.Updated != 2 {
		t.Fatalf("校验结果异常: %+v err=%v", res, err)
	}
	okInfo, _ := st.GetUpstreamInfo(okID)
	if okInfo == nil || okInfo.UpstreamURLStatus == nil || *okInfo.UpstreamURLStatus != model.URLStatusOK {
		t.Fatalf("200 应记为 ok: %+v", okInfo)
	}
	missInfo, _ := st.GetUpstreamInfo(missID)
	if missInfo == nil || missInfo.UpstreamURLStatus == nil || *missInfo.UpstreamURLStatus != model.URLStatusNotFound {
		t.Fatalf("404 应记为 not_found: %+v", missInfo)
	}
}
