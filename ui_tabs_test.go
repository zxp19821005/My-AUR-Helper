// ui_tabs_test.go 覆盖侧栏折叠/展开（含持久化）与顶部标签栏的打开、去重、切换和关闭。
package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarCollapseToggleAndPersistence(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if !a.sidebarCollapsed.Peek() {
		t.Fatal("默认应为折叠状态")
	}
	if tt.HasText("主要页面") {
		t.Fatalf("折叠态不应显示分组标题: %v", tt.Texts())
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatalf("点击展开按钮失败: %v", err)
	}
	tt.Frame()
	if a.sidebarCollapsed.Peek() {
		t.Fatal("点击后应展开侧栏")
	}
	if !tt.HasText("主要页面") {
		t.Fatalf("展开后应显示分组标题: %v", tt.Texts())
	}
	if v, ok := st.GetSettingValue(sidebarCollapsedSettingKey); !ok || v != "false" {
		t.Fatalf("展开状态未持久化: ok=%v v=%q", ok, v)
	}
	if err := tt.Click("折叠侧栏"); err != nil {
		t.Fatalf("点击折叠按钮失败: %v", err)
	}
	tt.Frame()
	if !a.sidebarCollapsed.Peek() {
		t.Fatal("点击后应折叠侧栏")
	}
	if tt.HasText("主要页面") {
		t.Fatalf("折叠后不应显示分组标题: %v", tt.Texts())
	}
	if v, ok := st.GetSettingValue(sidebarCollapsedSettingKey); !ok || v != "true" {
		t.Fatalf("折叠状态未持久化: ok=%v v=%q", ok, v)
	}
	if err := tt.Click("软件管理"); err != nil {
		t.Fatalf("折叠态点击图标导航失败: %v", err)
	}
	tt.Frame()
	if a.router.Path() != "/packages" {
		t.Fatalf("折叠态导航路由错误: %q", a.router.Path())
	}
}

func TestTabBarTracksOpenedPages(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if got := a.tabs.Peek(); len(got) != 1 || got[0] != "/" {
		t.Fatalf("初始标签应只有仪表盘: %v", got)
	}
	a.router.Push("/packages")
	tt.Frame()
	a.router.Push("/logs")
	tt.Frame()
	if got := a.tabs.Peek(); len(got) != 3 || got[1] != "/packages" || got[2] != "/logs" {
		t.Fatalf("标签记录错误: %v", got)
	}
	if a.tabIdx.Peek() != 2 {
		t.Fatalf("当前标签索引应为 2: %d", a.tabIdx.Peek())
	}
	// 再次访问已打开页面不应重复添加标签。
	a.router.Push("/packages")
	tt.Frame()
	if got := a.tabs.Peek(); len(got) != 3 || a.tabIdx.Peek() != 1 {
		t.Fatalf("重复打开页面应复用标签: %v idx=%d", got, a.tabIdx.Peek())
	}
	// 点击标签（通过选中信号）应切换路由。
	a.tabIdx.Set(0)
	tt.Frame()
	if a.router.Path() != "/" {
		t.Fatalf("选中仪表盘标签后路由应为 /: %q", a.router.Path())
	}
	// 关闭当前标签应跳转到相邻标签。
	a.router.Push("/packages")
	tt.Frame()
	a.closeTab(1)
	tt.Frame()
	if got := a.tabs.Peek(); len(got) != 2 || got[0] != "/" || got[1] != "/logs" {
		t.Fatalf("关闭后标签列表错误: %v", got)
	}
	if a.router.Path() != "/logs" {
		t.Fatalf("关闭当前标签后应跳转到相邻标签: %q", a.router.Path())
	}
	// 仪表盘标签固定保留。
	a.closeTab(0)
	tt.Frame()
	if got := a.tabs.Peek(); len(got) != 2 {
		t.Fatalf("仪表盘不应被关闭: %v", got)
	}
}
