// ui_tabs.go 实现内容区顶部标签栏：记录已打开页面、支持点击切换与关闭。
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	sTabBar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Height(36),
		s.Padding(3, 4), s.Gap(4), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(9))
	sTabList = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(4), s.Grow(1),
		s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.ScrollX))
	sTabItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 8),
		s.Radius(7), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Text)))
	sTabClose = s.Of(s.Width(18), s.Height(18), s.Padding(0), s.Radius(4), s.Align(s.Center),
		s.Justify(s.Center), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))
)

// routeMeta 返回路由路径对应的标签标题与图标。
func routeMeta(path string) (string, *ui.SVG) {
	switch {
	case path == "/" || path == "":
		return "仪表盘", ic.Dashboard
	case path == "/packages":
		return "软件管理", ic.Packages
	case strings.HasPrefix(path, "/packages/"):
		return "详情: " + strings.TrimPrefix(path, "/packages/"), ic.Packages
	case path == "/updates":
		return "软件更新", ic.Updates
	case path == "/backup":
		return "备份管理", ic.Backup
	case path == "/cache":
		return "缓存管理", ic.Cache
	case path == "/proxy":
		return "代理设置", ic.Proxy
	case path == "/settings":
		return "设置", ic.Settings
	case path == "/tools":
		return "维护工具", ic.Wrench
	case path == "/licenses":
		return "许可证管理", ic.Licenses
	case path == "/languages":
		return "编程语言管理", ic.Languages
	case path == "/logs":
		return "日志查看", ic.Logs
	default:
		return path, ic.Dashboard
	}
}

// openTab 在路由变化时把页面加入标签栏并选中对应标签。
func (a *app) openTab(path string) {
	paths := a.tabs.Peek()
	idx := -1
	for i, p := range paths {
		if p == path {
			idx = i
			break
		}
	}
	if idx < 0 {
		next := make([]string, 0, len(paths)+1)
		next = append(next, paths...)
		next = append(next, path)
		a.tabs.Set(next)
		idx = len(next) - 1
	}
	if a.tabIdx.Peek() != idx {
		a.tabIdx.Set(idx)
	}
}

// closeTab 关闭指定索引的标签（仪表盘固定保留）。
// 关闭当前页时直接切换相邻标签，避免选中索引不变时路由未更新。
func (a *app) closeTab(i int) {
	paths := a.tabs.Peek()
	if i < 1 || i >= len(paths) {
		return
	}
	closed := paths[i]
	next := make([]string, 0, len(paths)-1)
	next = append(next, paths[:i]...)
	next = append(next, paths[i+1:]...)
	a.tabs.Set(next)
	if closed == ui.Untrack(a.router.Path) {
		ni := i
		if ni >= len(next) {
			ni = len(next) - 1
		}
		a.router.Push(next[ni])
	}
}

// tabBar 渲染顶部已打开页面标签栏。
func (a *app) tabBar() {
	ui.Row().Style(sTabBar).Children(func() {
		ui.Dynamic(func() {
			paths := a.tabs.Get()
			if len(paths) == 0 {
				return
			}
			tabs := ui.TabsBase(a.tabIdx)
			tabs.OnClose(func(i int) { a.closeTab(i) })
			tabs.List.Style(sTabList).Scrollbars(false).Label("已打开的页面").Children(func() {
				for _, path := range paths {
					p := path
					title, icon := routeMeta(p)
					tabs.Tab().Label(title).Tooltip(title).Style(sTabItem).Children(func() {
						if icon != nil {
							ui.Icon(icon).Style(s.Of(s.Width(14), s.Height(14)))
						}
						ui.Text(title).Style(s.Of(s.FontSize(12), s.NoWrap(true)))
						if p != "/" {
							tabs.CloseButton().Style(sTabClose).Children(func() {
								ui.Icon(ic.Clear).Style(s.Of(s.Width(11), s.Height(11)))
							})
						}
					})
				}
			})
		})
	})
}
