// p3_update_test.go 覆盖软件更新工作台的状态推导、预览与应用流程。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

func TestSoftwareUpdateListPreviewApply(t *testing.T) {
	st := newTestStore(t)
	root := t.TempDir()
	if err := st.SetSetting("aur_packages_dir", root); err != nil {
		t.Fatal(err)
	}
	up := "https://github.com/acme/foo"
	id, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "foo-bin", UpstreamURL: &up, PackageTypeID: model.PackageBinary,
		CheckerTypeID: model.CheckerGitHubAPI, IsOutdated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	upVer := "v1.3.0"
	if err := st.UpsertUpstreamInfo(&model.UpstreamInfo{SoftwareID: id, UpstreamVersion: &upVer}); err != nil {
		t.Fatal(err)
	}
	// 无 aur_packages_dir 时 ListSoftwareUpdates 应报 CONFIG_ERROR
	emptyStore := newTestStore(t)
	if err := emptyStore.SetSetting("aur_packages_dir", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSoftwareUpdateService(emptyStore).ListSoftwareUpdates(); err == nil {
		t.Fatal("未配置目录应报错")
	}
	// 缺少 PKGBUILD → missing
	svc := NewSoftwareUpdateService(st)
	items, err := svc.ListSoftwareUpdates()
	if err != nil || len(items) != 1 {
		t.Fatalf("列表不符: %+v err=%v", items, err)
	}
	if items[0].Status != model.UpdateMissing || items[0].TargetVersion != "1.3.0" {
		t.Fatalf("状态应 missing、目标 1.3.0: %+v", items[0])
	}
	// 写入 PKGBUILD（旧版本）→ pending
	pkgDir := filepath.Join(root, "foo-bin")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pkgPath := filepath.Join(pkgDir, "PKGBUILD")
	origContent := "pkgname=foo-bin\npkgver=1.2.0\npkgrel=3\n"
	if err := os.WriteFile(pkgPath, []byte(origContent), 0o644); err != nil {
		t.Fatal(err)
	}
	items, _ = svc.ListSoftwareUpdates()
	if items[0].Status != model.UpdatePending || items[0].LocalPkgver == nil || *items[0].LocalPkgver != "1.2.0" {
		t.Fatalf("状态应 pending: %+v", items[0])
	}
	// 预览：不写盘，同序，单包失败放 error
	previews := svc.PreviewSoftwareUpdates([]string{"foo-bin", "no-such"})
	if len(previews) != 2 {
		t.Fatalf("预览条数不符: %+v", previews)
	}
	if previews[0].Error != nil || previews[0].NewPkgver != "1.3.0" || previews[0].NewPkgrel != "1" || !strings.Contains(previews[0].Diff, "+ pkgver=1.3.0") {
		t.Fatalf("预览条目不符: %+v", previews[0])
	}
	if previews[1].Error == nil {
		t.Fatalf("缺失包应带 error: %+v", previews[1])
	}
	raw, _ := os.ReadFile(pkgPath)
	if string(raw) != origContent {
		t.Fatal("预览不得写盘")
	}
	// 应用：写回 + PKGBUILD.bak，DB 版本不改
	results := svc.ApplySoftwareUpdates([]string{"foo-bin", "no-such"})
	if len(results) != 2 || !results[0].Success || results[1].Success {
		t.Fatalf("应用结果不符: %+v", results)
	}
	if results[0].BackupPath == nil {
		t.Fatal("应返回备份路径")
	}
	written, _ := os.ReadFile(pkgPath)
	if !strings.Contains(string(written), "pkgver=1.3.0") || !strings.Contains(string(written), "pkgrel=1") {
		t.Fatalf("写回内容不符: %s", written)
	}
	// 应用后状态变为 local_updated
	items, _ = svc.ListSoftwareUpdates()
	if items[0].Status != model.UpdateLocalUpdated {
		t.Fatalf("应用后应 local_updated: %+v", items[0])
	}
	// 归一化上游版本：v 前缀去掉
	if version.NormalizedUpstream("v2.0.0") != "2.0.0" {
		t.Fatalf("归一化失败: %s", version.NormalizedUpstream("v2.0.0"))
	}
}

func TestDeriveStatusNoUpstream(t *testing.T) {
	if got := deriveStatus("", "x", &LocalPkgbuild{Pkgver: "x"}); got != model.UpdateNoUpstream {
		t.Fatalf("空上游应 no_upstream: %s", got)
	}
	if got := deriveStatus("1.0", "1.0", &LocalPkgbuild{Pkgver: "", Pkgrel: "1"}); got != model.UpdateMissing {
		t.Fatalf("空 pkgver 应 missing: %s", got)
	}
	if got := deriveStatus("v1.0", "1.0", &LocalPkgbuild{Pkgver: "1.0"}); got != model.UpdateLocalUpdated {
		t.Fatalf("应 local_updated: %s", got)
	}
	if got := deriveStatus("v1.1", "1.1", &LocalPkgbuild{Pkgver: "1.0"}); got != model.UpdatePending {
		t.Fatalf("应 pending: %s", got)
	}
}
