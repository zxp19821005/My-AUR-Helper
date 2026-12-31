// app_test.go 使用 MyGo 无窗口 Tester 验证各页面渲染与核心交互（真实 service + 内存 SQLite）。
package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	a, _ := newTestApp(t)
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
	// 双击行应打开详情弹窗，而不是跳转到旧版详情页。
	rect, ok := tt.Find("demo-bin")
	if !ok {
		t.Fatalf("未找到 demo-bin 行: %v", tt.Texts())
	}
	tt.ClickCount(rect.Center(), 2)
	tt.Frame()
	if !a.pkgDetail.open.Get() {
		t.Fatalf("双击软件行应打开详情弹窗")
	}
	if got := a.router.Path(); got != "/packages" {
		t.Fatalf("双击软件行不应跳转页面，当前路由: %s", got)
	}
	for _, want := range []string{"包描述", "AUR 信息", "上游信息", "AUR 版本"} {
		if !tt.HasText(want) {
			t.Fatalf("详情弹窗缺少 %q: %v", want, tt.Texts())
		}
	}
	if !tt.HasText("1.0.0-1") || !tt.HasText("v2.0.0") {
		t.Fatalf("详情版本未显示: %v", tt.Texts())
	}
	// 旧版详情页路由不应再存在。
	a.router.Push("/packages/demo-bin")
	tt.Frame()
	if tt.HasText("基本信息") || tt.HasText("检查状态") {
		t.Fatalf("旧版详情页应已删除: %v", tt.Texts())
	}
}

// TestDetailDialogPrevNextFollowFilteredList 校验详情弹窗两侧的上一个/下一个按钮：
// 无筛选时按默认全量列表导航，有筛选条件时按筛选后的列表导航。
func TestDetailDialogPrevNextFollowFilteredList(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/packages")
	tt.Frame()
	a.pkgDetail.openDetail("demo-bin")
	tt.Frame()
	if p := a.pkgDetail.prev.Get(); p == nil || *p != "alpha" {
		t.Fatalf("默认列表 demo-bin 的上一个应为 alpha，实际 %v", p)
	}
	if a.pkgDetail.next.Get() != nil {
		t.Fatalf("默认列表 demo-bin 不应有下一个")
	}
	if err := tt.Click("上一个"); err != nil {
		t.Fatalf("点击上一个失败: %v", err)
	}
	tt.Frame()
	if got := a.pkgDetail.name.Get(); got != "alpha" {
		t.Fatalf("切换到上一个后应为 alpha，实际 %q", got)
	}
	if a.pkgDetail.prev.Get() != nil || a.pkgDetail.next.Get() == nil || *a.pkgDetail.next.Get() != "demo-bin" {
		t.Fatalf("alpha 的相邻导航不符: prev=%v next=%v", a.pkgDetail.prev.Get(), a.pkgDetail.next.Get())
	}
	a.pkgDetail.open.Set(false)
	tt.Frame()

	// 搜索筛选后仅剩 demo-bin，不应再有上一个/下一个。
	a.pkgP.query.Set("demo")
	tt.Frame()
	a.pkgDetail.openDetail("demo-bin")
	tt.Frame()
	if a.pkgDetail.prev.Get() != nil || a.pkgDetail.next.Get() != nil {
		t.Fatalf("筛选后仅剩一项时不应有相邻导航: prev=%v next=%v", a.pkgDetail.prev.Get(), a.pkgDetail.next.Get())
	}

	// 快速筛选“上游URL为空”只命中 alpha；不在筛选结果内的包不应有相邻导航。
	a.pkgP.query.Set("")
	a.pkgP.quickF.Add(qfUpstreamURLEmpty)
	tt.Frame()
	a.pkgDetail.openDetail("alpha")
	tt.Frame()
	if a.pkgDetail.prev.Get() != nil || a.pkgDetail.next.Get() != nil {
		t.Fatalf("筛选结果仅 alpha 时不应有相邻导航: prev=%v next=%v", a.pkgDetail.prev.Get(), a.pkgDetail.next.Get())
	}
	a.pkgDetail.openDetail("demo-bin")
	tt.Frame()
	if a.pkgDetail.prev.Get() != nil || a.pkgDetail.next.Get() != nil {
		t.Fatalf("不在筛选结果中的包不应有相邻导航: prev=%v next=%v", a.pkgDetail.prev.Get(), a.pkgDetail.next.Get())
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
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
	// 包类型与检查选项改为胶囊单选/复选，点击即可切换。
	if err := tt.Click("Binary"); err != nil {
		t.Fatalf("点击包类型胶囊失败: %v", err)
	}
	if err := tt.Click("测试版本"); err != nil {
		t.Fatalf("点击检查选项胶囊失败: %v", err)
	}
	tt.Frame()
	a.pkgForm.pkgname.Set("form-added")
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	sw, err := st.GetSoftwareByName("form-added")
	if err != nil || sw == nil {
		t.Fatalf("表单新增未写入: %v", err)
	}
	if sw.PackageTypeID != model.PackageBinary || !sw.CheckTestVersions {
		t.Fatalf("胶囊选择未写入：type=%d testVersion=%v", sw.PackageTypeID, sw.CheckTestVersions)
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
		"/packages", "/updates", "/backup", "/cache",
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

// TestPackagesLanguageFilter 校验工具栏语言下拉：按依赖推断出的语言筛选软件，
// 且语言筛选计入激活条件并可一键清除。
func TestPackagesLanguageFilter(t *testing.T) {
	a, st := newTestApp(t)
	sw, err := st.GetSoftwareByName("demo-bin")
	if err != nil || sw == nil {
		t.Fatal(err)
	}
	dep := `["electron32-bin","gtk3"]`
	if err := st.UpsertAurInfo(&model.AurInfo{SoftwareID: sw.SoftwareID, Depends: &dep}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/packages")
	tt.Frame()
	if !tt.HasText("全部语言") {
		t.Fatalf("工具栏缺少语言筛选下拉: %v", tt.Texts())
	}
	a.pkgP.langF.Set("Electron")
	tt.Frame()
	if !tt.HasText("共 1 条") || !tt.HasText("demo-bin") || tt.HasText("alpha") {
		t.Fatalf("按 Electron 筛选结果不符: %v", tt.Texts())
	}
	if a.pkgP.activeFilterCount() != 1 || !tt.HasText("清除筛选条件") {
		t.Fatalf("语言筛选应计入激活条件并显示清除按钮: count=%d texts=%v", a.pkgP.activeFilterCount(), tt.Texts())
	}
	a.pkgP.clearFilters()
	tt.Frame()
	if !tt.HasText("共 2 条") {
		t.Fatalf("清除筛选后应恢复全部 2 条: %v", tt.Texts())
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
	}
}

// TestPackagesFilterLabelsPanelAndClear 校验三个筛选下拉的明确“全部”文案、
// 筛选按钮弹出快速筛选面板，以及筛选后出现清除筛选图标并可一键清除。
func TestPackagesFilterLabelsPanelAndClear(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/packages")
	tt.Frame()
	for _, want := range []string{"全部软件", "全部类型", "全部检查器"} {
		if !tt.HasText(want) {
			t.Fatalf("筛选下拉缺少明确文案 %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("清除筛选条件") {
		t.Fatalf("未筛选时不应显示清除筛选按钮: %v", tt.Texts())
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("点击筛选按钮失败: %v", err)
	}
	tt.Frame()
	if !a.pkgP.filterOpen.Peek() {
		t.Fatalf("点击筛选按钮后筛选面板未打开")
	}
	for _, want := range []string{"筛选条件", "快速筛选（满足任一条件）", "上游URL为空", "AUR更新失败"} {
		if !tt.HasText(want) {
			t.Fatalf("筛选面板缺少 %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("上游URL为空"); err != nil {
		t.Fatalf("点击快速筛选条件失败: %v", err)
	}
	tt.Frame()
	if got := a.pkgP.filtered(); len(got) != 1 || got[0].Pkgname != "alpha" {
		t.Fatalf("上游URL为空筛选结果应仅为 alpha，实际: %+v", got)
	}
	if a.pkgP.activeFilterCount() != 1 {
		t.Fatalf("应计 1 个激活筛选条件，实际 %d", a.pkgP.activeFilterCount())
	}
	if !tt.HasText("清除筛选条件") {
		t.Fatalf("筛选后应显示清除筛选条件图标: %v", tt.Texts())
	}
	if err := tt.Click("清除筛选条件"); err != nil {
		t.Fatalf("点击清除筛选条件失败: %v", err)
	}
	tt.Frame()
	if got := a.pkgP.filtered(); len(got) != 2 || a.pkgP.activeFilterCount() != 0 {
		t.Fatalf("清除筛选后应恢复 2 条且无激活条件，实际 %d 条", len(got))
	}
	if tt.HasText("清除筛选条件") {
		t.Fatalf("清除筛选后应隐藏清除筛选按钮: %v", tt.Texts())
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("存在响应式写入违规: %v", w)
	}
}

func countAccess(t *testing.T, tt *ui.Tester, name string) (disabled, total int) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == name {
			total++
			if info.Disabled {
				disabled++
			}
		}
	}
	return
}

// TestPackageRowBusyKeysDisableButtons 校验行级忙碌键仅禁用对应包对应按钮，
// 批量任务键才禁用全部相关行按钮。
func TestPackageRowBusyKeysDisableButtons(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/packages")
	tt.Frame()

	a.busyKeys.Add(rowCheckKey("alpha"))
	tt.Frame()
	if d, n := countAccess(t, tt, "更新上游信息"); n != 3 || d != 1 {
		t.Fatalf("单行检查运行时应仅禁用该行按钮，实际 %d/%d 禁用", d, n)
	}
	if d, n := countAccess(t, tt, "从AUR同步"); d != 0 || n != 2 {
		t.Fatalf("单个行检查不应禁用 AUR 同步行按钮: %d/%d", d, n)
	}
	a.busyKeys.Add(batchCheckUpstreamKey)
	tt.Frame()
	if d, n := countAccess(t, tt, "更新上游信息"); n != 3 || d != 3 {
		t.Fatalf("批量检查运行时应禁用全部相关按钮，实际 %d/%d 禁用", d, n)
	}
	a.busyKeys.Delete(batchCheckUpstreamKey)
	a.busyKeys.Delete(rowCheckKey("alpha"))
	a.busyKeys.Add(batchSyncAurKey)
	tt.Frame()
	if d, n := countAccess(t, tt, "从AUR同步"); n != 2 || d != 2 {
		t.Fatalf("批量同步运行时应禁用全部行同步按钮，实际 %d/%d 禁用", d, n)
	}
}

// TestParallelTasksRunConcurrently 校验不同 key 的同步/检查任务可并行运行，
// 运行中忙碌键生效，完成后清理状态。
func TestParallelTasksRunConcurrently(t *testing.T) {
	a, _ := newTestApp(t)
	started := make(chan string, 2)
	release := make(chan struct{})
	tt := ui.NewTester(func() {
		ui.Column().Style(sRow).Children(func() {
			ui.Button("Start A").Label("Start A").OnClick(func() {
				a.startParallelTask(ui.Current(), []string{"k1"}, "task A", func(ctx context.Context, report func(string, float64)) string {
					started <- "A"
					report("A working", 0.5)
					<-release
					return "A done"
				})
			})
			ui.Button("Start B").Label("Start B").OnClick(func() {
				a.startParallelTask(ui.Current(), []string{"k2"}, "task B", func(ctx context.Context, report func(string, float64)) string {
					started <- "B"
					report("B working", 0.5)
					<-release
					return "B done"
				})
			})
			ui.Text(a.taskText)
		})
	}, 500, 200)
	tt.Frame()
	if err := tt.Click("Start A"); err != nil {
		t.Fatalf("启动任务 A 失败: %v", err)
	}
	select {
	case got := <-started:
		if got != "A" {
			t.Fatalf("期望先启动 A，实际 %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("任务 A 未启动")
	}
	if err := tt.Click("Start B"); err != nil {
		t.Fatalf("启动任务 B 失败: %v", err)
	}
	select {
	case got := <-started:
		if got != "B" {
			t.Fatalf("期望并行启动 B，实际 %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("任务 B 未能在任务 A 运行时并行启动")
	}
	tt.Frame()
	if !a.running.Peek() || !a.busyKeys.PeekHas("k1") || !a.busyKeys.PeekHas("k2") {
		t.Fatalf("并行任务状态异常: running=%v keys=%v", a.running.Peek(), a.busyKeys.PeekKeys())
	}
	if !tt.HasText("运行中 2 个任务") {
		t.Fatalf("状态栏应显示并行任务数: %v", tt.Texts())
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.running.Peek() && a.busyKeys.PeekLen() == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if a.running.Peek() || a.busyKeys.PeekLen() != 0 || len(a.tasks) != 0 {
		t.Fatalf("任务完成后状态未清理: running=%v keys=%v", a.running.Peek(), a.busyKeys.PeekKeys())
	}
}
