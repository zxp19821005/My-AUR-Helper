// view_packages_actions.go 实现软件管理页工具栏（新增、同步 AUR、更新上游信息、删除、
// 筛选与刷新）及行内操作。
package main

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// 软件包同步/检查任务的忙碌键：行级按包名区分，批量任务共用对应键。
const (
	batchSyncAurKey       = "batch:sync-aur"
	batchCheckUpstreamKey = "batch:check-upstream"
)

func rowSyncKey(name string) string  { return "row:sync-aur:" + name }
func rowCheckKey(name string) string { return "row:check-upstream:" + name }

func (p *packagesPage) renderToolbar() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
			ui.Text(p.errMsg).Style(sDanger)
		})
		ui.Row().Style(sRowFill).Children(func() {
			btn(p.a, ic.Add, "新增").OnClick(func() {
				p.a.pkgForm.openAdd(p.reload)
			})
			btn(p.a, ic.RefreshCcw, "同步 AUR").Disabled(func() bool { return p.a.taskBusy(batchSyncAurKey) }).OnClick(func() {
				c := ui.Current()
				p.a.startParallelTask(c, []string{batchSyncAurKey}, "同步 AUR 全量元数据…", func(ctx context.Context, report func(string, float64)) string {
					ctx = withSyncStages(ctx, report)
					res, err := p.a.syncSvc.SyncFromAur(ctx)
					if err != nil {
						return "同步 AUR 失败: " + err.Error()
					}
					return fmt.Sprintf("AUR 同步完成：处理 %d 条，新增 %d，失败 %d", res.Synced, res.Created, res.Failed)
				})
			})
			btn(p.a, ic.Search, "更新上游信息").Disabled(func() bool { return p.a.taskBusy(batchCheckUpstreamKey) }).OnClick(func() {
				names := p.targets()
				if len(names) == 0 {
					ui.Current().Toast("没有可更新的软件包")
					return
				}
				runCheckTask(p.a, ui.Current(), names, []string{batchCheckUpstreamKey})
			})
			btn(p.a, ic.Delete, "删除").OnClick(func() {
				names := p.targets()
				if len(names) == 0 {
					ui.Current().Toast("没有可删除的软件包")
					return
				}
				p.a.confirm("批量删除软件", fmt.Sprintf("确定删除 %d 个软件包及其关联数据？", len(names)), func() {
					n, err := p.a.sw.BatchDeleteSoftware(names)
					if err != nil {
						ui.Current().Toast("批量删除失败: " + err.Error())
						return
					}
					p.chosen.Clear()
					ui.Current().Toast(fmt.Sprintf("已删除 %d 个软件包", n))
					p.reload()
					p.a.dashP.reload()
				})
			})
			ui.SelectNamed(p.statusF, pkgStatusOptions, pkgStatusFilterName).Label("按更新筛选").
				Style(s.Of(s.Width(108), s.MinWidth(108))).OnChange(func() { p.page.Set(0) })
			ui.SelectNamed(p.typeF, typeFilterOptions(), pkgTypeFilterName).Label("按包类型筛选").
				Style(s.Of(s.Width(108), s.MinWidth(108))).OnChange(func() { p.page.Set(0) })
			ui.SelectNamed(p.checkerF, checkerFilterOptions(), pkgCheckerFilterName).Label("按检查器筛选").
				Style(s.Of(s.Width(124), s.MinWidth(124))).OnChange(func() { p.page.Set(0) })
			filterBtn := btn(p.a, ic.Filter, "筛选").OnClick(func() {
				p.filterOpen.Set(!p.filterOpen.Peek())
			})
			ui.Popover(filterBtn, p.filterOpen, func(ui.Element) {
				p.renderFilterPanel()
			})
			ui.Show(func() bool { return p.activeFilterCount() > 0 }, func() {
				btn(p.a, ic.Clear, "清除筛选条件").OnClick(func() { p.clearFilters() })
			})
			ui.Spacer()
			ui.SearchField(p.query).Placeholder("搜索包名").Label("搜索软件").
				Style(s.Of(s.Width(170), s.MinWidth(170))).OnChange(func() { p.page.Set(0) })
			btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		})
	})
}

// renderFilterPanel 渲染筛选按钮弹出的快速筛选面板（多个条件按 OR 逻辑生效）。
func (p *packagesPage) renderFilterPanel() {
	ui.Column().Style(s.Of(s.Width(300), s.Gap(6))).Children(func() {
		ui.Text("筛选条件").Style(s.Of(s.FontSize(14), s.FontWeight(s.Bold)))
		ui.Text("快速筛选（满足任一条件）").Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		for _, opt := range quickFilterOptions {
			opt := opt
			ui.Box().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.Padding(6, 8), s.Radius(6), s.Width(s.Fill), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)))).OnClick(func() {
				p.quickF.Toggle(opt.key)
				p.page.Set(0)
			}).Children(func() {
				selectMark(func() bool { return p.quickF.Has(opt.key) })
				ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
					ui.Text(opt.label).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.Text)))
					ui.Text(opt.desc).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
				})
			})
		}
		ui.Divider()
		ui.Row().Style(s.Of(s.Justify(s.End), s.Width(s.Fill))).Children(func() {
			btn(p.a, ic.Clear, "清空筛选").OnClick(func() { p.clearFilters() })
		})
	})
}

// runCheckTask 启动上游版本检查任务（全部或指定包名），keys 用于并行任务追踪。
func runCheckTask(a *app, c *ui.Context, names []string, keys []string) {
	a.startParallelTask(c, keys, fmt.Sprintf("检查 %d 个软件包的上游版本…", len(names)), func(ctx context.Context, report func(string, float64)) string {
		results, err := a.chk.CheckSelectedUpstream(ctx, names)
		if err != nil {
			return "上游检查失败: " + err.Error()
		}
		report(fmt.Sprintf("检查完成，共 %d 个包", len(results)), 1)
		return fmt.Sprintf("上游检查完成：%d 个包", len(results))
	})
}

// renderRowActions 渲染软件列表行内操作按钮组（与旧版 PackageRowActions 对齐）。
func (p *packagesPage) renderRowActions(it model.SoftwareListEntry) {
	name := it.Pkgname
	ui.Row().Style(sRowActions).Children(func() {
		rowActionBtn(ic.Info, "查看详情", nil, func() {
			p.a.pkgDetail.openDetail(name)
		})
		rowActionBtn(ic.Edit, "软件编辑", nil, func() {
			p.a.pkgForm.openEdit(name, p.reload)
		})
		rowActionBtn(ic.RefreshCcw, "从AUR同步", func() bool {
			return p.a.taskBusy(rowSyncKey(name)) || p.a.taskBusy(batchSyncAurKey)
		}, func() {
			c := ui.Current()
			p.a.startParallelTask(c, []string{rowSyncKey(name)}, "同步 AUR 信息："+name+"…", func(ctx context.Context, report func(string, float64)) string {
				ctx = withSyncStages(ctx, report)
				res, err := p.a.syncSvc.UpdateAurInfo(ctx, []string{name})
				if err != nil {
					return "AUR 同步失败: " + err.Error()
				}
				return fmt.Sprintf("AUR 信息更新完成：成功 %d，失败 %d", res.Updated, res.Failed)
			})
		})
		rowActionBtn(ic.Search, "更新上游信息", func() bool {
			return p.a.taskBusy(rowCheckKey(name)) || p.a.taskBusy(batchCheckUpstreamKey)
		}, func() {
			runCheckTask(p.a, ui.Current(), []string{name}, []string{rowCheckKey(name)})
		})
		rowActionBtn(ic.Delete, "删除", nil, func() {
			p.a.confirm("删除软件", "确认删除 "+name+" 及其关联数据？", func() {
				if _, err := p.a.sw.BatchDeleteSoftware([]string{name}); err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				p.chosen.Delete(name)
				ui.Current().Toast("已删除 " + name)
				p.reload()
				p.a.dashP.reload()
			})
		})
	})
}
