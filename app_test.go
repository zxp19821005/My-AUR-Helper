// app_test.go 使用 MyGo 无窗口 Tester 验证各页面渲染与核心交互（真实 service + 内存 SQLite）。
package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

func newTestApp(t *testing.T) (*app, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("打开内存数据库失败: %v", err)
	}
	if err := st.Initialize(); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	up := "https://github.com/acme/demo"
	sid, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "demo-bin", UpstreamURL: &up, PackageTypeID: model.PackageBinary,
		CheckerTypeID: model.CheckerGitHubAPI, AutoCheckEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSoftwareOutdated(sid, true); err != nil {
		t.Fatal(err)
	}
	aurVer := "1.0.0-1"
	desc := "演示软件包"
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sid, AurVersion: &aurVer, Pkgdesc: &desc}); err != nil {
		t.Fatal(err)
	}
	upVer := "v2.0.0"
	if err := st.UpsertUpstreamInfo(&model.UpstreamInfo{SoftwareID: sid, UpstreamVersion: &upVer}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertSoftware(&model.SoftwareInfo{
		Pkgname: "alpha", PackageTypeID: model.PackageCompiled, CheckerTypeID: model.CheckerManual,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertBackupSoftware(&model.BackupSoftware{
		Name: "demo-bin", Filename: "demo-bin-1.0.0-1-x86_64.pkg.tar.zst",
		Pkgver: "1.0.0", Pkgrel: "1", Arch: "x86_64", FullPath: "/tmp/demo-bin-1.0.0-1-x86_64.pkg.tar.zst",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertCacheSoftware(&model.CacheSoftware{
		Name: "demo-bin", Filename: "demo-bin-1.0.0-1-x86_64.pkg.tar.zst",
		Pkgver: "1.0.0", Pkgrel: "1", Arch: "x86_64", CacheDirectory: "/tmp",
		FullPath: "/tmp/demo-bin-1.0.0-1-x86_64.pkg.tar.zst",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertProxy(&model.ProxyInfo{
		ProxyName: "demo-proxy", ProxyType: model.ProxyDownload, URL: "http://127.0.0.1:7890", IsActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	a := newApp(st, "/tmp/test.db", nil)
	return a, st
}

func TestDashboardViewAndNavigation(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	if !tt.HasText("仪表盘") || !tt.HasText("软件总数") || !tt.HasText("需更新") {
		t.Fatalf("仪表盘内容缺失: %v", tt.Texts())
	}
	if !tt.HasText("2") {
		t.Fatalf("应显示软件总数 2: %v", tt.Texts())
	}
	if err := tt.Click("软件管理"); err != nil {
		t.Fatalf("点击侧栏软件管理失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("共 2 条") {
		t.Fatalf("软件管理页未显示 2 条: %v", tt.Texts())
	}
}

// TestToolsPageFromSidebar 校验仪表盘不再展示模块入口，维护工具位于侧栏“工具与管理”下。
func TestToolsPageFromSidebar(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if tt.HasText("模块入口") {
		t.Fatalf("仪表盘仍包含模块入口: %v", tt.Texts())
	}
	if err := tt.Click("维护工具"); err != nil {
		t.Fatalf("点击侧栏维护工具失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("校验上游 URL") || !tt.HasText("查询已安装包") {
		t.Fatalf("维护工具页内容缺失: %v", tt.Texts())
	}
}

func TestPackagesSearchAndDetail(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/packages")
	tt.Frame()
	if !tt.HasText("demo-bin") || !tt.HasText("alpha") {
		t.Fatalf("软件列表未渲染: %v", tt.Texts())
	}
	a.pkgP.query.Set("demo")
	tt.Frame()
	if !tt.HasText("共 1 条") {
		t.Fatalf("搜索过滤后应为 1 条: %v", tt.Texts())
	}
	a.router.Push("/packages/demo-bin")
	tt.Frame()
	for _, want := range []string{"详情: demo-bin", "基本信息", "检查状态", "版本信息", "许可证与语言"} {
		if !tt.HasText(want) {
			t.Fatalf("详情页缺少 %q: %v", want, tt.Texts())
		}
	}
	if !tt.HasText("1.0.0-1") || !tt.HasText("v2.0.0") {
		t.Fatalf("详情版本未显示: %v", tt.Texts())
	}
	// 状态行保存：关闭自动检查
	a.detailP.autoCheck.Set(false)
	tt.Frame()
	if err := tt.Click("保存状态"); err != nil {
		t.Fatalf("点击保存状态失败: %v", err)
	}
	tt.Frame()
	sw, err := st.GetSoftwareByName("demo-bin")
	if err != nil || sw == nil {
		t.Fatal(err)
	}
	if sw.AutoCheckEnabled {
		t.Fatal("保存状态后 auto_check_enabled 应为 false")
	}
	if !sw.IsOutdated {
		t.Fatal("保存状态不应清掉 is_outdated")
	}
}

func TestPkgFormAddAndEdit(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	a.pkgForm.openAdd(nil)
	tt.Frame()
	if !tt.HasText("新增软件包") {
		t.Fatalf("新增对话框未打开: %v", tt.Texts())
	}
	a.pkgForm.pkgname.Set("form-added")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	sw, err := st.GetSoftwareByName("form-added")
	if err != nil || sw == nil {
		t.Fatalf("表单新增未写入: %v", err)
	}
	// 编辑已有包
	a.pkgForm.openEdit("form-added", nil)
	tt.Frame()
	if !tt.HasText("编辑软件包") {
		t.Fatalf("编辑对话框未打开: %v", tt.Texts())
	}
	a.pkgForm.upstreamURL.Set("https://github.com/acme/form")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	sw, _ = st.GetSoftwareByName("form-added")
	if sw == nil || sw.UpstreamURL == nil || *sw.UpstreamURL != "https://github.com/acme/form" {
		t.Fatalf("编辑未保存: %+v", sw)
	}
}

func TestSettingsDraftSaveReset(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/settings")
	tt.Frame()
	if !tt.HasText("设置") || !tt.HasText("常规") {
		t.Fatalf("设置页未渲染: %v", tt.Texts())
	}
	draft := a.setP.draft("show_tray_icon")
	if draft.Peek() != "true" {
		t.Fatalf("草稿初值不符: %q", draft.Peek())
	}
	draft.Set("false")
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	if v, _ := st.GetSettingValue("show_tray_icon"); v != "false" {
		t.Fatalf("保存后应为 false，实际 %q", v)
	}
	draft.Set("true")
	tt.Frame()
	if err := tt.Click("重置"); err != nil {
		t.Fatalf("点击重置失败: %v", err)
	}
	tt.Frame()
	if draft.Peek() != "false" {
		t.Fatalf("重置后应回退到上次保存值 false，实际 %q", draft.Peek())
	}
}

func TestBackupCacheProxyPages(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/backup")
	tt.Frame()
	if !tt.HasText("备份管理") || !tt.HasText("demo-bin-1.0.0-1-x86_64.pkg.tar.zst") {
		t.Fatalf("备份页未渲染: %v", tt.Texts())
	}
	a.router.Push("/cache")
	tt.Frame()
	if !tt.HasText("缓存管理") || !tt.HasText("demo-bin-1.0.0-1-x86_64.pkg.tar.zst") {
		t.Fatalf("缓存页未渲染: %v", tt.Texts())
	}
	a.router.Push("/proxy")
	tt.Frame()
	if !tt.HasText("代理设置") || !tt.HasText("demo-proxy") {
		t.Fatalf("代理页未渲染: %v", tt.Texts())
	}
}

func TestLicenseLanguageLogsPages(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/licenses")
	tt.Frame()
	if !tt.HasText("许可证管理") || !tt.HasText("MIT") {
		t.Fatalf("许可证页未渲染: %v", tt.Texts())
	}
	a.router.Push("/languages")
	tt.Frame()
	if !tt.HasText("编程语言管理") || !tt.HasText("Rust") {
		t.Fatalf("语言页未渲染: %v", tt.Texts())
	}
	a.router.Push("/logs")
	tt.Frame()
	if !tt.HasText("日志查看") {
		t.Fatalf("日志页未渲染: %v", tt.Texts())
	}
}

func TestUpdatesPagePreviewAndApply(t *testing.T) {
	a, st := newTestApp(t)
	root := t.TempDir()
	if err := st.SetSetting("aur_packages_dir", root); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "demo-bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PKGBUILD"), []byte("pkgname=demo-bin\npkgver=1.0.0\npkgrel=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/updates")
	tt.Frame()
	if !tt.HasText("软件更新") || !tt.HasText("demo-bin") || !tt.HasText("待写回") {
		t.Fatalf("更新页未渲染: %v", tt.Texts())
	}
	if err := tt.Click("预览 diff"); err != nil {
		t.Fatalf("点击预览失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("PKGBUILD 更新预览（dry-run，未写盘）") || !tt.HasText("+ pkgver=2.0.0") {
		t.Fatalf("预览对话框未显示 diff: %v", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("关闭预览失败: %v", err)
	}
	// 直接调用应用写回并验证文件
	res := a.upd.ApplySoftwareUpdates([]string{"demo-bin"})
	if len(res) != 1 || !res[0].Success {
		t.Fatalf("应用写回失败: %+v", res)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "PKGBUILD"))
	if string(raw) != "pkgname=demo-bin\npkgver=2.0.0\npkgrel=1\n" {
		t.Fatalf("写回内容不符: %q", raw)
	}
}

func TestUpdatesConfigError(t *testing.T) {
	a, st := newTestApp(t)
	if err := st.SetSetting("aur_packages_dir", ""); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/updates")
	tt.Frame()
	if !tt.HasText("AUR 文件目录未配置") {
		t.Fatalf("未配置目录应显示配置错误: %v", tt.Texts())
	}
}

// TestViewNoReactiveWriteWarnings 确保创建视图与切换全部路由时不会在组件主体/
// Effect/绑定中写信号（MyGo 开发模式会将其报告为响应式写入违规）。
func TestViewNoReactiveWriteWarnings(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	routes := []string{
		"/packages", "/packages/demo-bin", "/updates", "/backup", "/cache",
		"/proxy", "/settings", "/tools", "/licenses", "/languages", "/logs", "/",
	}
	for _, r := range routes {
		a.router.Push(r)
		tt.Frame()
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
	}
}

// TestStatusBarHidesCancelAndColumnsMatchLegacy 校验状态栏空载不显示取消按钮/数据库信息，
// 且各列表列与旧项目一致（含序号、时间/版本列，不再显示多余列）。
func TestStatusBarHidesCancelAndColumnsMatchLegacy(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if tt.HasText("取消任务") {
		t.Fatalf("空闲状态不应显示取消任务按钮: %v", tt.Texts())
	}
	if tt.HasText("数据库:") {
		t.Fatalf("状态栏不应显示数据库信息: %v", tt.Texts())
	}
	a.running.Set(true)
	tt.Frame()
	if !tt.HasText("取消任务") {
		t.Fatalf("任务运行时状态栏应显示取消按钮: %v", tt.Texts())
	}
	a.running.Set(false)
	tt.Frame()
	if tt.HasText("取消任务") {
		t.Fatalf("任务结束后取消按钮应隐藏: %v", tt.Texts())
	}
	a.router.Push("/packages")
	tt.Frame()
	for _, want := range []string{"序号", "软件包", "AUR 版本", "AUR 最后提交", "上游版本", "上游检查日期", "操作"} {
		if !tt.HasText(want) {
			t.Fatalf("软件列表缺少列 %q: %v", want, tt.Texts())
		}
	}
	if tt.HasExactText("检查器") {
		t.Fatalf("软件列表不应显示旧的检查器列: %v", tt.Texts())
	}
	for _, want := range []string{"新增", "同步 AUR", "更新上游信息", "删除", "按更新筛选", "按包类型筛选", "按检查器筛选", "筛选", "刷新"} {
		if !tt.HasText(want) {
			t.Fatalf("软件工具栏缺少 %q: %v", want, tt.Texts())
		}
	}
	for _, gone := range []string{"检查全部筛选结果", "更新 AUR 信息", "按维护者同步", "从 PKGBUILD 同步", "从PKGBUILD同步", "导入 AUR 包", "批量删除", "清空选择"} {
		if tt.HasText(gone) {
			t.Fatalf("软件工具栏不应再显示 %q: %v", gone, tt.Texts())
		}
	}
	a.router.Push("/backup")
	tt.Frame()
	for _, want := range []string{"Epoch", "版本", "PkgRel", "架构", "子目录"} {
		if !tt.HasText(want) {
			t.Fatalf("备份列表缺少列 %q: %v", want, tt.Texts())
		}
	}
	a.router.Push("/cache")
	tt.Frame()
	if !tt.HasText("缓存目录") || !tt.HasText("PkgRel") {
		t.Fatalf("缓存列表列不完整: %v", tt.Texts())
	}
	a.router.Push("/proxy")
	tt.Frame()
	for _, want := range []string{"代理类型", "成功次数", "失败次数", "平均延迟"} {
		if !tt.HasText(want) {
			t.Fatalf("代理列表缺少列 %q: %v", want, tt.Texts())
		}
	}
	a.router.Push("/updates")
	tt.Frame()
	if !tt.HasText("本地 PKGBUILD") || tt.HasText("目标版本") {
		t.Fatalf("更新列表列不符合旧项目: %v", tt.Texts())
	}
	a.router.Push("/licenses")
	tt.Frame()
	if !tt.HasText("全名") || !tt.HasText("SPDX ID") {
		t.Fatalf("许可证列表列不符合旧项目: %v", tt.Texts())
	}
	a.router.Push("/languages")
	tt.Frame()
	if !tt.HasText("简称") || !tt.HasText("名称") {
		t.Fatalf("语言列表列不符合旧项目: %v", tt.Texts())
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
	}
}

// TestColumnsAutoWidthAndDetailDialog 校验列表固定列（复选框/序号/操作）与自动列宽规则，
// 并验证“查看详情”以弹窗形式打开。
func TestColumnsAutoWidthAndDetailDialog(t *testing.T) {
	sets := map[string][]ui.TableColumn{
		"software": pkgColumns(), "backup": backupColumns(), "cache": cacheColumns(),
		"proxy": proxyColumns(), "update": updateColumns(), "language": languageColumns(),
		"license": licenseColumns(), "logs": logColumns(),
	}
	for name, cols := range sets {
		if len(cols) == 0 {
			t.Fatalf("%s 没有列定义", name)
		}
		if name != "logs" {
			if cols[len(cols)-1].ID != "actions" || !cols[len(cols)-1].Fixed || cols[len(cols)-1].Width <= 0 {
				t.Fatalf("%s 操作列应固定在最右侧且为固定宽度: %+v", name, cols[len(cols)-1])
			}
		}
		for _, c := range cols {
			switch c.ID {
			case "pick", "idx", "actions":
				if !c.Fixed || c.Width <= 0 {
					t.Fatalf("%s 固定列 %s 应固定宽度: %+v", name, c.ID, c)
				}
			default:
				if c.Fixed || c.Width != 0 || c.MinWidth <= 0 {
					t.Fatalf("%s 自动列 %s 应共享剩余宽度并有最小宽度: %+v", name, c.ID, c)
				}
			}
		}
	}

	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.running.Set(true)
	a.progress.Set(0.42)
	tt.Frame()
	if !tt.HasText("42%") {
		t.Fatalf("状态栏进度条应显示百分比 42%%: %v", tt.Texts())
	}
	a.running.Set(false)
	a.progress.Set(0)
	a.router.Push("/packages")
	tt.Frame()
	if err := tt.Click("查看详情"); err != nil {
		t.Fatalf("点击查看详情失败: %v", err)
	}
	tt.Frame()
	if !a.pkgDetail.open.Get() || !tt.HasText("alpha") || !tt.HasText("AUR 信息") || !tt.HasText("上游信息") {
		t.Fatalf("查看详情弹窗未打开或内容缺失: %v", tt.Texts())
	}
	if got := a.router.Path(); got != "/packages" {
		t.Fatalf("查看详情不应跳转页面，当前路由: %s", got)
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
	}
}
