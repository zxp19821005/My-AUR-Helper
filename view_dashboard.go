// view_dashboard.go 实现仪表盘页：一次聚合统计、软件更新占比与模块入口。
package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// dashboardPage 持有仪表盘页的响应式状态。
type dashboardPage struct {
	a     *app
	stats *ui.Signal[*model.DashboardStats]
	err   *ui.Signal[string]
}

func newDashboardPage(a *app) *dashboardPage {
	return &dashboardPage{a: a, stats: ui.NewSignal[*model.DashboardStats](nil), err: ui.NewSignal("")}
}

// reload 重新读取聚合统计。
func (p *dashboardPage) reload() {
	stats, err := p.a.dash.GetDashboardStats()
	if err != nil {
		p.err.Set(err.Error())
		return
	}
	p.err.Set("")
	p.stats.Set(stats)
}

// ratio 返回需更新包占总数比例（用于进度条）。
func (p *dashboardPage) ratio() float64 {
	st := p.stats.Get()
	if st == nil || st.PkgTotal <= 0 {
		return 0
	}
	return float64(st.PkgOutdated) / float64(st.PkgTotal)
}

func (p *dashboardPage) render() {
	ui.Dynamic(func() {
		_ = p.stats.Get()
		ui.Column().Style(sDash).Children(func() {
			pageHeader(ic.Dashboard, "仪表盘", "软件包、备份、缓存与代理的总览", func() {
				btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
			})
			if msg := p.err.Get(); msg != "" {
				ui.Text("加载统计失败: " + msg).Style(sDanger)
			}
			p.renderCards()
			p.renderOutdated()
			p.renderEntries()
			p.renderTools()
		})
	})
}

// statCard 渲染一张紧凑统计卡片（图标 + 名称 + 数值），说明文字放在悬停提示中。
func statCard(icon *ui.SVG, label, value, hint string) {
	ui.Row().Style(sDashCard).Tooltip(hint).Children(func() {
		if icon != nil {
			ui.Column().Style(s.Of(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.16)), s.Radius(7))).Children(func() {
				ui.Icon(icon).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent)))
			})
		}
		ui.Column().Style(s.Of(s.MinWidth(0), s.Gap(0))).Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)))
			ui.Text(value).Style(sDashNum)
		})
	})
}

func (p *dashboardPage) renderCards() {
	st := p.stats.Get()
	get := func(fn func(*model.DashboardStats) int64) int64 {
		if st == nil {
			return 0
		}
		return fn(st)
	}
	ui.Row().Style(sRowFill).Children(func() {
		statCard(ic.Packages, "软件总数", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.PkgTotal })), "本地跟踪的 AUR 软件包")
		statCard(ic.StatusInfo, "需更新", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.PkgOutdated })), "上游版本高于 AUR/本地")
		statCard(ic.StatusSuccess, "已是最新", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.PkgUpdated })), "无需处理")
	})
	ui.Row().Style(sRowFill).Children(func() {
		statCard(ic.Backup, "备份总数", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.BackupTotal })), "backup_software 记录")
		statCard(ic.Cache, "缓存总数", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.CacheTotal })), "cache_software 记录")
		statCard(ic.Proxy, "代理", fmt.Sprintf("%d / %d", get(func(x *model.DashboardStats) int64 { return x.ProxyActive }),
			get(func(x *model.DashboardStats) int64 { return x.ProxyTotal })), "启用 / 全部代理")
	})
	ui.Row().Style(sRowFill).Children(func() {
		statCard(ic.Licenses, "许可证", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.LicenseTotal })), "enum_licenses")
		statCard(ic.Languages, "编程语言", fmt.Sprintf("%d", get(func(x *model.DashboardStats) int64 { return x.LanguageTotal })), "enum_programming_languages")
		statCard(ic.MemoryStick, "数据库", "已连接", p.a.dbPath)
	})
}

func (p *dashboardPage) renderOutdated() {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill),
		s.Padding(8, 12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8),
		s.Background(s.Palette.Surface))).Children(func() {
		ui.Text("软件更新占比").Style(sDashTitle)
		ui.Text(func() string {
			st := p.stats.Get()
			if st == nil || st.PkgTotal == 0 {
				return "暂无软件包数据"
			}
			return fmt.Sprintf("需更新 %d / 总计 %d（%.1f%%）", st.PkgOutdated, st.PkgTotal, p.ratio()*100)
		}).Style(sMuted)
		ui.ProgressBar(ui.NewMemoFunc(p.ratio, nil)).Style(s.Of(s.Grow(1), s.Height(8))).Label("软件更新占比")
	})
}

func (p *dashboardPage) renderEntries() {
	type entry struct {
		label, path string
		icon        *ui.SVG
	}
	rows := [][]entry{
		{
			{"软件管理", "/packages", ic.Packages},
			{"软件更新", "/updates", ic.Updates},
			{"备份管理", "/backup", ic.Backup},
			{"缓存管理", "/cache", ic.Cache},
			{"代理设置", "/proxy", ic.Proxy},
		},
		{
			{"设置", "/settings", ic.Settings},
			{"许可证管理", "/licenses", ic.Licenses},
			{"编程语言管理", "/languages", ic.Languages},
			{"日志查看", "/logs", ic.Logs},
		},
	}
	ui.Column().Style(s.Of(s.Padding(8, 12), s.Gap(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Radius(8), s.Background(s.Palette.Surface))).Children(func() {
		ui.Text("模块入口").Style(sDashTitle)
		for _, row := range rows {
			items := row
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
				for _, e := range items {
					path := e.path
					btn(p.a, e.icon, e.label).OnClick(func() { p.a.router.Push(path) })
				}
			})
		}
	})
}
