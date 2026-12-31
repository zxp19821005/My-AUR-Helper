// ui_common.go 提供各视图共用的样式、显示名映射与导航壳（侧边栏 + 内容区 + 任务栏）。
package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

var (
	sRoot       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Align(s.Stretch))
	sPage       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10))
	sRow        = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	sRowFill    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill))
	sRowEnd     = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End))
	sGrow       = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))
	sTitle      = s.Of(s.FontSize(18), s.FontWeight(s.Bold))
	sSubTitle   = s.Of(s.FontSize(14), s.FontWeight(s.Bold))
	sMuted      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	sDanger     = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))
	sSuccess    = s.Of(s.FontSize(12), s.TextColor(s.Palette.Success))
	sTable      = s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	sCard       = s.Of(s.Padding(14), s.Gap(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Background(s.Palette.Surface))
	sCardRow    = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Width(s.Fill))
	sCardNum    = s.Of(s.FontSize(24), s.FontWeight(s.Bold))
	sBar        = s.Of(s.Width(240), s.Height(8))
	sTextPanel  = s.Of(s.Width(640), s.MaxWidth(640), s.MaxHeight(560))
	sTextScroll = s.Of(s.Width(s.Fill), s.MaxHeight(380), s.Padding(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6))
	sMono       = s.Of(s.FontSize(12))
	sScrollPage = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10))
)

// sidebarItem 描述侧栏导航项。
type sidebarItem struct {
	id, label, section string
}

var navItems = []sidebarItem{
	{"/", "仪表盘", "主要页面"},
	{"/packages", "软件管理", "主要页面"},
	{"/updates", "软件更新", "主要页面"},
	{"/backup", "备份管理", "主要页面"},
	{"/cache", "缓存管理", "主要页面"},
	{"/proxy", "代理设置", "主要页面"},
	{"/settings", "设置", "工具与管理"},
	{"/licenses", "许可证管理", "工具与管理"},
	{"/languages", "编程语言管理", "工具与管理"},
	{"/logs", "日志查看", "工具与管理"},
}

// sidebar 渲染左侧导航（选中项与当前路由双向同步）。
func (a *app) sidebar() {
	ui.Sidebar(a.page, func() {
		ui.SidebarSection("主要页面", nil, func() {
			for _, it := range navItems {
				if it.section == "主要页面" {
					ui.SidebarItem(it.id, nil, it.label)
				}
			}
		})
		ui.SidebarSection("工具与管理", nil, func() {
			for _, it := range navItems {
				if it.section == "工具与管理" {
					ui.SidebarItem(it.id, nil, it.label)
				}
			}
		})
	}).Style(s.Of(s.Width(190))).Label("主导航")
}

func navHas(id string) bool {
	for _, it := range navItems {
		if it.id == id {
			return true
		}
	}
	return false
}

// syncPageSignal 在路由与侧栏选中信号之间做单向同步，并在路由变化时刷新页面数据。
func (a *app) syncPageSignal() {
	ui.Effect(func() { a.page.Set(routeBase(a.router.Path())) })
	ui.Effect(func() {
		p := a.page.Get()
		cur := ui.Untrack(a.router.Path)
		if p != "" && p != routeBase(cur) {
			a.router.Push(p)
		}
	})
	ui.Effect(func() {
		cur := a.router.Path()
		ui.Untrack(func() int { a.reloadRoute(cur); return 0 })
	})
}

// taskBar 渲染全局任务进度、取消按钮与错误文本。
func (a *app) taskBar() {
	ui.Row().Style(sRowFill).Children(func() {
		ui.ProgressBar(a.progress).Style(sBar).Label("任务进度")
		ui.Text(a.taskText).Style(sMuted)
		ui.Show(a.running, func() {
			ui.Spinner().Style(s.Of(s.Width(16), s.Height(16)))
		})
		ui.Button("取消任务").Disabled(func() bool { return !a.running.Get() }).OnClick(a.stopTask)
		ui.Spacer()
		ui.Button(func() string {
			if a.dark.Get() {
				return "浅色主题"
			}
			return "深色主题"
		}).OnClick(func() {
			ctx := ui.Current()
			if a.dark.Peek() {
				a.dark.Set(false)
				ctx.SetTheme(ui.LightTheme())
			} else {
				a.dark.Set(true)
				ctx.SetTheme(ui.DarkTheme())
			}
		})
		ui.Text(func() string {
			if a.dbPath == "" {
				return ""
			}
			return "数据库: " + a.dbPath
		}).Style(sMuted)
	})
}

// pageHeader 返回统一页面标题 + 说明 + 右侧操作区的横向容器。
func pageHeader(title, subtitle string, actions func()) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
			ui.Text(title).Style(sTitle)
			if subtitle != "" {
				ui.Text(subtitle).Style(sMuted)
			}
		})
		ui.Spacer()
		if actions != nil {
			ui.Row().Style(sRow).Children(actions)
		}
	})
}

// optStr 将可空字符串转为显示文本。
func optStr(p *string) string {
	if p == nil || *p == "" {
		return "—"
	}
	return *p
}

// formatUnix 将可空 Unix 秒时间戳格式化为本地时间文本。
func formatUnix(p *int64) string {
	if p == nil || *p <= 0 {
		return "—"
	}
	return time.Unix(*p, 0).Format("2006-01-02 15:04")
}

// int64Str 将可空 int64 转为显示文本。
func int64Str(p *int64) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprintf("%d", *p)
}

// packageTypeLabel 返回包类型显示名。
func packageTypeLabel(id model.PackageType) string {
	switch id {
	case model.PackageBinary:
		return "Binary"
	case model.PackageGit:
		return "Git"
	case model.PackageAppImage:
		return "AppImage"
	default:
		return "Compiled"
	}
}

// checkerTypeLabel 返回检查器显示名。
func checkerTypeLabel(id model.CheckerType) string {
	switch id {
	case model.CheckerGitHubTags:
		return "GitHubTags"
	case model.CheckerGitHubAPI:
		return "GitHubAPI"
	case model.CheckerGitee:
		return "Gitee"
	case model.CheckerGitLab:
		return "GitLab"
	case model.CheckerRedirect:
		return "Redirect"
	case model.CheckerHTTP:
		return "Http"
	case model.CheckerBrowser:
		return "Browser"
	default:
		return "Manual"
	}
}

// statusLabel 返回是否需更新的显示文本。
func statusLabel(outdated bool) string {
	if outdated {
		return "需更新"
	}
	return "最新"
}

// pageOf 计算分页切片边界（page 从 0 开始）。
func pageBounds(total, page, size int) (start, end int) {
	if size <= 0 {
		size = 50
	}
	if page < 0 {
		page = 0
	}
	start = page * size
	if start > total {
		start = total
	}
	end = start + size
	if end > total {
		end = total
	}
	return start, end
}

// pageTotal 计算总页数（至少 1 页）。
func pageTotal(total, size int) int {
	if size <= 0 {
		size = 50
	}
	if total == 0 {
		return 1
	}
	return (total + size - 1) / size
}

// pageSize 读取列表分页行数设置，非法或缺失时回落默认值。
func (a *app) pageSize(key string, def int) int {
	if v, ok := a.st.GetSettingValue(key); ok {
		n := 0
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// newSliceSignal 创建切片信号（切片不可比较，变化时总是通知）。
func newSliceSignal[T any]() *ui.Signal[[]T] {
	return ui.NewSignalFunc[[]T](nil, nil)
}
