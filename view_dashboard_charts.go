// view_dashboard_charts.go 实现仪表盘的 3×3 图表卡片网格：
// 使用环形图（需更新/已是最新/代理/数据库）与柱状图（备份/缓存/许可证/语言）展示统计。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// chartSlice 描述环形图的一段（数值与颜色）。
type chartSlice struct {
	value float64
	color s.Color
}

// renderGrid 渲染 3×3 表格，每行等分剩余高度，每张卡片等分宽度。
func (p *dashboardPage) renderGrid() {
	st := p.stats.Get()
	get := func(fn func(*model.DashboardStats) int64) int64 {
		if st == nil {
			return 0
		}
		return fn(st)
	}
	pkgTotal := get(func(x *model.DashboardStats) int64 { return x.PkgTotal })
	pkgOutdated := get(func(x *model.DashboardStats) int64 { return x.PkgOutdated })
	pkgUpdated := get(func(x *model.DashboardStats) int64 { return x.PkgUpdated })
	backup := get(func(x *model.DashboardStats) int64 { return x.BackupTotal })
	cache := get(func(x *model.DashboardStats) int64 { return x.CacheTotal })
	proxyTotal := get(func(x *model.DashboardStats) int64 { return x.ProxyTotal })
	proxyActive := get(func(x *model.DashboardStats) int64 { return x.ProxyActive })
	license := get(func(x *model.DashboardStats) int64 { return x.LicenseTotal })
	language := get(func(x *model.DashboardStats) int64 { return x.LanguageTotal })
	pct := func(n, total int64) string {
		if total <= 0 {
			return "0%"
		}
		return fmt.Sprintf("%.0f%%", float64(n)*100/float64(total))
	}

	row := func(build func()) {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Stretch),
			s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0))).Children(build)
	}
	dataLabels := []string{"备份", "缓存", "许可", "语言"}
	dataValues := []int64{backup, cache, license, language}

	// 第一行：软件包总览（环形图 + 两个占比环形）。
	row(func() {
		parts := []chartSlice{
			{value: float64(pkgUpdated), color: s.Palette.Success},
			{value: float64(pkgOutdated), color: s.Palette.Warning},
		}
		dashChartCard(ic.Packages, "软件总数", fmt.Sprintf("%d", pkgTotal), "本地跟踪的 AUR 软件包", func() {
			donutBox(parts, fmt.Sprintf("%d", pkgTotal), "软件更新状态")
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill))).Children(func() {
				legendItem(s.Palette.Warning, fmt.Sprintf("需更新 %d", pkgOutdated))
				legendItem(s.Palette.Success, fmt.Sprintf("已是最新 %d", pkgUpdated))
			})
		})
		dashChartCard(ic.StatusWarning, "需更新", fmt.Sprintf("%d", pkgOutdated), "上游版本高于 AUR/本地", func() {
			rest := pkgTotal - pkgOutdated
			if rest < 0 {
				rest = 0
			}
			donutBox([]chartSlice{
				{value: float64(pkgOutdated), color: s.Palette.Warning},
				{value: float64(rest), color: s.Palette.Border.Alpha(0.4)},
			}, pct(pkgOutdated, pkgTotal), "需更新占比")
			ui.Text(fmt.Sprintf("需更新 %d / 总计 %d", pkgOutdated, pkgTotal)).Style(sMuted)
		})
		dashChartCard(ic.StatusSuccess, "已是最新", fmt.Sprintf("%d", pkgUpdated), "无需处理", func() {
			rest := pkgTotal - pkgUpdated
			if rest < 0 {
				rest = 0
			}
			donutBox([]chartSlice{
				{value: float64(pkgUpdated), color: s.Palette.Success},
				{value: float64(rest), color: s.Palette.Border.Alpha(0.4)},
			}, pct(pkgUpdated, pkgTotal), "已是最新占比")
			ui.Text(fmt.Sprintf("共 %d 个已是最新", pkgUpdated)).Style(sMuted)
		})
	})

	// 第二行：数据资产柱状图与代理环形图。
	row(func() {
		dashChartCard(ic.Backup, "备份总数", fmt.Sprintf("%d", backup), "backup_software 记录", func() {
			barChartBox(dataLabels, dataValues, 0, "备份总数对比")
		})
		dashChartCard(ic.Cache, "缓存总数", fmt.Sprintf("%d", cache), "cache_software 记录", func() {
			barChartBox(dataLabels, dataValues, 1, "缓存总数对比")
		})
		dashChartCard(ic.Proxy, "代理", fmt.Sprintf("%d / %d", proxyActive, proxyTotal), "启用 / 全部代理", func() {
			donutBox([]chartSlice{
				{value: float64(proxyActive), color: s.Palette.Success},
				{value: float64(proxyTotal - proxyActive), color: s.Palette.TextMuted.Alpha(0.45)},
			}, fmt.Sprintf("%d / %d", proxyActive, proxyTotal), "代理启用占比")
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Width(s.Fill))).Children(func() {
				legendItem(s.Palette.Success, fmt.Sprintf("启用 %d", proxyActive))
				legendItem(s.Palette.TextMuted.Alpha(0.6), fmt.Sprintf("停用 %d", proxyTotal-proxyActive))
			})
		})
	})

	// 第三行：枚举表柱状图与数据库状态环形图。
	row(func() {
		dashChartCard(ic.Licenses, "许可证", fmt.Sprintf("%d", license), "enum_licenses", func() {
			barChartBox(dataLabels, dataValues, 2, "许可证总数对比")
		})
		dashChartCard(ic.Languages, "编程语言", fmt.Sprintf("%d", language), "enum_programming_languages", func() {
			barChartBox(dataLabels, dataValues, 3, "编程语言总数对比")
		})
		dashChartCard(ic.MemoryStick, "数据库", "已连接", p.a.dbPath, func() {
			size := "—"
			if info, err := os.Stat(p.a.dbPath); err == nil {
				size = humanSize(info.Size())
			}
			donutBox([]chartSlice{
				{value: 1, color: s.Palette.Success},
			}, size, "数据库状态")
			ui.Text(filepath.Base(p.a.dbPath)).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))).
				Tooltip(p.a.dbPath)
		})
	})
}

// dashChartCard 渲染一张纵向图表卡片：标题行（图标 + 名称 + 数值）与图表主体。
func dashChartCard(icon *ui.SVG, title, value, hint string, body func()) {
	ui.Column().Style(sDashCardV).Tooltip(hint).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill))).Children(func() {
			if icon != nil {
				ui.Column().Style(s.Of(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Accent.Alpha(0.16)), s.Radius(7))).Children(func() {
					ui.Icon(icon).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent)))
				})
			}
			ui.Text(title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true)))
			ui.Spacer()
			ui.Text(value).Style(s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.NoWrap(true)))
		})
		body()
	})
}

// legendItem 渲染带色块的图例项。
func legendItem(color s.Color, text string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))).Children(func() {
		ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(color)))
		ui.Text(text).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)))
	})
}

// donutBox 渲染自适应大小的环形图，中心叠加说明文本。
func donutBox(parts []chartSlice, center, label string) {
	ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Height(0), s.MinHeight(0))).Label(label).
		Draw(func(p *ui.Painter, r ui.Rect) {
			side := r.W
			if r.H < side {
				side = r.H
			}
			radius := side/2 - 2
			if radius < 8 {
				return
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			inner := radius * 0.66
			track := (&ui.Path{}).Circle(cx, cy, radius).Circle(cx, cy, inner).FillRule(ui.EvenOdd)
			p.FillPath(track, s.Palette.Border.Alpha(0.4))
			values := make([]float64, len(parts))
			for i, part := range parts {
				values[i] = part.value
			}
			pieces := chart.Pie(values, 0.05)
			for i, part := range parts {
				if part.value <= 0 {
					continue
				}
				p.FillPath(chart.Sector(cx, cy, inner, radius, pieces[i]), part.color)
			}
			if center != "" {
				text := p.ShapeText(center, s.Of(s.FontSize(18), s.FontWeight(s.Bold), s.NoWrap(true)), 0)
				p.Text(text, cx-text.Width/2, cy-text.Height/2, s.Palette.Text)
			}
		})
}

// barChartBox 渲染自适应大小的柱状图（当前模块高亮，其余淡色对比）。
func barChartBox(labels []string, values []int64, highlight int, label string) {
	ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Height(0), s.MinWidth(0), s.MinHeight(0))).Label(label).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if len(values) == 0 || r.W <= 0 || r.H <= 0 {
				return
			}
			maxV := int64(1)
			for _, v := range values {
				if v > maxV {
					maxV = v
				}
			}
			const bottomPad, topPad = float32(16), float32(14)
			plotH := r.H - bottomPad - topPad
			if plotH < 4 {
				return
			}
			slot := r.W / float32(len(values))
			barW := slot * 0.46
			if barW > 34 {
				barW = 34
			}
			for i, v := range values {
				cx := r.X + slot*(float32(i)+0.5)
				h := plotH * float32(v) / float32(maxV)
				if v > 0 && h < 2 {
					h = 2
				}
				barY := r.Y + topPad + plotH - h
				barColor := s.Palette.Accent.Alpha(0.28)
				textColor := s.Palette.TextMuted
				if i == highlight {
					barColor = s.Palette.Accent
					textColor = s.Palette.Text
				}
				if h > 0 {
					p.Fill(ui.Rect{X: cx - barW/2, Y: barY, W: barW, H: h}, barColor, 4)
				}
				valText := p.ShapeText(strconv.FormatInt(v, 10),
					s.Of(s.FontSize(10), s.NoWrap(true)), 0)
				p.Text(valText, cx-valText.Width/2, barY-valText.Height-2, textColor)
				labText := p.ShapeText(labels[i], s.Of(s.FontSize(11), s.NoWrap(true)), 0)
				p.Text(labText, cx-labText.Width/2, r.Y+r.H-labText.Height, textColor)
			}
		})
}

// humanSize 将字节数格式化为紧凑的易读文本。
func humanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}
