// view_dashboard.go 实现仪表盘页：一次聚合统计并以 3×3 图表卡片填满页面。
package main

import (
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
			p.renderGrid()
		})
	})
}
