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
	sMain       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0))
	sPage       = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10, 10, 8), s.Gap(8))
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
	sStatusBar  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill),
		s.Padding(6, 10), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(10))
	sDash      = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10, 10, 8), s.Gap(8))
	sDashCardV = s.Of(s.Grow(1), s.MinWidth(0), s.Padding(12), s.Gap(8), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(10), s.Background(s.Palette.Surface))
	sDashTitle = s.Of(s.FontSize(13), s.FontWeight(s.Bold))
)

// syncPageSignal 在路由与侧栏选中信号之间同步，并在路由变化时刷新页面数据。
// 使用 ui.Watch：其 apply 允许写信号（ui.Effect 只读，在其中 Set 会触发响应式图警告）。
func (a *app) syncPageSignal() {
	ui.Watch(a.router.Path, func(path, _ string) {
		a.page.Set(routeBase(path))
		a.openTab(path)
		a.reloadRoute(path)
	})
	ui.Watch(a.page.Get, func(p, _ string) {
		cur := ui.Untrack(a.router.Path)
		if p != "" && p != routeBase(cur) {
			a.router.Push(p)
		}
	})
	ui.Watch(a.tabIdx.Get, func(idx, _ int) {
		paths := a.tabs.Peek()
		if idx < 0 || idx >= len(paths) {
			return
		}
		if paths[idx] != ui.Untrack(a.router.Path) {
			a.router.Push(paths[idx])
		}
	})
}

// taskBar 渲染全局任务进度、取消按钮与错误文本。
func (a *app) taskBar() {
	ui.Row().Style(sStatusBar).Children(func() {
		ui.Show(a.running, func() {
			ui.Spinner().Style(s.Of(s.Width(16), s.Height(16)))
			ui.ProgressBar(a.progress).Style(sBar).Label("任务进度")
			ui.Text(func() string {
				f := a.progress.Get()
				if f < 0 {
					f = 0
				}
				if f > 1 {
					f = 1
				}
				return fmt.Sprintf("%d%%", int(f*100+0.5))
			}).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(40), s.NoWrap(true)))
		})
		ui.Text(a.taskText).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.NoWrap(true)))
		ui.Show(a.running, func() {
			btn(a, ic.Clear, "取消任务").OnClick(a.stopTask)
		})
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

// listPageSize 读取列表每页显示行数设置；值为 auto/自动/0/空时按表格高度自适应，
// 非法或缺失时回落默认值。
func (a *app) listPageSize(key string, def int, tableH, rowHeight float64) int {
	v, ok := a.st.GetSettingValue(key)
	if !ok {
		return def
	}
	raw := strings.TrimSpace(strings.ToLower(v))
	if raw == "" || raw == "auto" || raw == "自动" || raw == "0" {
		if n := autoPageSize(tableH, rowHeight); n > 0 {
			return n
		}
		return def
	}
	n := 0
	if _, err := fmt.Sscanf(raw, "%d", &n); err == nil && n > 0 {
		return n
	}
	return def
}

// bindAutoPageSize 监听表格高度变化：自动模式下重算每页行数并修正越界页码。
func bindAutoPageSize[T any, K comparable](a *app, tbl *ui.TableElement[T, K], key string, def int,
	rowHeight float32, tableH *ui.Signal[float64], pageSize *ui.Signal[int], page *ui.Signal[int], total func() int) {
	sz := tbl.Size()
	ui.Watch(sz.Get, func(v ui.Size, _ ui.Size) {
		if v.Height <= 0 {
			return
		}
		h := float64(v.Height)
		if tableH.Peek() == h {
			return
		}
		tableH.Set(h)
		n := a.listPageSize(key, def, h, float64(rowHeight))
		if n == pageSize.Peek() {
			return
		}
		pageSize.Set(n)
		if page.Peek() >= pageTotal(total(), n) {
			page.Set(0)
		}
	})
}

// newSliceSignal 创建切片信号（切片不可比较，变化时总是通知）。
func newSliceSignal[T any]() *ui.Signal[[]T] {
	return ui.NewSignalFunc[[]T](nil, nil)
}
