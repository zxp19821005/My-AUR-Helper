// ui_sidebar.go 实现左侧导航栏：可折叠为仅图标的窄栏，折叠状态持久化到设置表。
package main

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarCollapsedSettingKey 是侧栏折叠状态在 settings 表中的键名。
const sidebarCollapsedSettingKey = "display_sidebar_collapsed"

var (
	sSidebarCol = s.Of(s.Width(204), s.Height(s.Fill), s.Direction(s.Vertical), s.Gap(4),
		s.Padding(10, 8), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border))
	sSidebarColCollapsed = s.Of(s.Width(64), s.Height(s.Fill), s.Direction(s.Vertical),
		s.Align(s.Center), s.Gap(6), s.Padding(8, 6), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	sBrand = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center),
		s.Padding(4, 4, 10, 4), s.Width(s.Fill))
	sBrandCollapsed = s.Of(s.Direction(s.Vertical), s.Align(s.Center), s.Gap(6),
		s.Padding(2, 0, 2, 0), s.Width(s.Fill))
	sNavDivider = s.Of(s.Width(24), s.Height(1), s.Background(s.Palette.Border))
)

// sidebarItem 描述侧栏导航项。
type sidebarItem struct {
	id, label, section string
	icon               *ui.SVG
}

var navItems = []sidebarItem{
	{"/", "仪表盘", "主要页面", ic.Dashboard},
	{"/packages", "软件管理", "主要页面", ic.Packages},
	{"/updates", "软件更新", "主要页面", ic.Updates},
	{"/backup", "备份管理", "主要页面", ic.Backup},
	{"/cache", "缓存管理", "主要页面", ic.Cache},
	{"/proxy", "代理设置", "主要页面", ic.Proxy},
	{"/settings", "设置", "工具与管理", ic.Settings},
	{"/tools", "维护工具", "工具与管理", ic.Wrench},
	{"/licenses", "许可证管理", "工具与管理", ic.Licenses},
	{"/languages", "编程语言管理", "工具与管理", ic.Languages},
	{"/logs", "日志查看", "工具与管理", ic.Logs},
}

// loadSidebarCollapsed 从数据库读取侧栏折叠状态，缺失时默认折叠。
func loadSidebarCollapsed(st interface {
	GetSettingValue(key string) (string, bool)
}) bool {
	if st == nil {
		return true
	}
	if v, ok := st.GetSettingValue(sidebarCollapsedSettingKey); ok {
		v = strings.TrimSpace(v)
		return v == "true" || v == "1"
	}
	return true
}

// toggleSidebar 切换侧栏折叠状态并持久化。
func (a *app) toggleSidebar() {
	next := !a.sidebarCollapsed.Peek()
	a.sidebarCollapsed.Set(next)
	if a.setSvc != nil {
		_ = a.setSvc.SetSettingWithMeta(sidebarCollapsedSettingKey, strconv.FormatBool(next), "侧边栏折叠状态", "display")
	}
}

// brandLogo 渲染应用图标徽章。
func (a *app) brandLogo() {
	ui.Column().Style(s.Of(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Accent), s.Radius(8), s.NoShrink(true))).Children(func() {
		ui.Icon(ic.Packages).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(s.Palette.AccentText)))
	})
}

// iconToggleBtn 构造侧栏折叠/展开小按钮。
func (a *app) iconToggleBtn(label string, icon *ui.SVG) {
	ui.Button("").Label(label).Tooltip(label).OnClick(a.toggleSidebar).
		Style(s.Of(s.Width(30), s.Height(30), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(7), s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))).
		Children(func() {
			ui.Icon(icon).Style(s.Of(s.Width(17), s.Height(17)))
		})
}

// sidebarBrand 渲染顶部品牌区：展开时显示名称与副标题，折叠时仅保留图标。
func (a *app) sidebarBrand() {
	ui.Dynamic(func() {
		if a.sidebarCollapsed.Get() {
			ui.Column().Style(sBrandCollapsed).Children(func() {
				a.brandLogo()
			})
			return
		}
		ui.Row().Style(sBrand).Children(func() {
			a.brandLogo()
			ui.Column().Style(s.Of(s.Gap(0), s.MinWidth(0), s.Grow(1))).Children(func() {
				ui.Text("My-AUR-Helper").Style(s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true)))
				ui.Text("Arch AUR 管理助手").Style(s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)))
			})
		})
	})
}

// sidebarToggle 在侧栏最底部渲染折叠/展开按钮。
func (a *app) sidebarToggle() {
	ui.Dynamic(func() {
		if a.sidebarCollapsed.Get() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0, 0, 0))).Children(func() {
				a.iconToggleBtn("展开侧栏", ic.PanelLeftOpen)
			})
			return
		}
		btn(a, ic.PanelLeftClose, "折叠侧栏").OnClick(a.toggleSidebar).Style(s.Of(
			s.Width(s.Fill), s.Height(32), s.Padding(6, 8)))
	})
}

// sidebar 渲染展开态左侧导航（选中项与当前路由双向同步）。
func (a *app) sidebar() {
	ui.Sidebar(a.page, func() {
		ui.SidebarSection("主要页面", nil, func() {
			for _, it := range navItems {
				if it.section == "主要页面" {
					ui.SidebarItem(it.id, it.icon, it.label)
				}
			}
		})
		ui.SidebarSection("工具与管理", nil, func() {
			for _, it := range navItems {
				if it.section == "工具与管理" {
					ui.SidebarItem(it.id, it.icon, it.label)
				}
			}
		})
	}).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0))).Label("主导航")
}

// sidebarIcons 渲染折叠态导航：仅显示图标按钮与悬停提示。
func (a *app) sidebarIcons() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Gap(4), s.Align(s.Center))).Children(func() {
		lastSection := ""
		for _, it := range navItems {
			item := it
			if lastSection != "" && item.section != lastSection {
				ui.Box().Style(sNavDivider)
			}
			lastSection = item.section
			ui.Button("").Label(item.label).Tooltip(item.label).
				OnClick(func() { a.page.Set(item.id) }).
				Style(s.Of(s.Width(36), s.Height(36), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
					s.Radius(8),
					s.Dynamic(func() s.Attr {
						if a.page.Get() == item.id {
							return s.Of(s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent))
						}
						return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
							s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
					}))).Children(func() {
				ui.Icon(item.icon).Style(s.Of(s.Width(17), s.Height(17)))
			})
		}
	})
}
