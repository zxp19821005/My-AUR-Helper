// view_packages_actions.go 实现软件管理页工具栏（新增、同步 AUR、更新上游信息、删除、
// 筛选与刷新）及行内操作。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/service"
)

func (p *packagesPage) renderToolbar() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
			ui.Text(p.errMsg).Style(sDanger)
		})
		ui.Row().Style(sRowFill).Children(func() {
			btn(p.a, ic.Add, "新增").OnClick(func() {
				p.a.pkgForm.openAdd(p.reload)
			})
			btn(p.a, ic.RefreshCcw, "同步 AUR").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				c := ui.Current()
				p.a.startTask(c, "同步 AUR 全量元数据…", func(ctx context.Context, report func(string, float64)) string {
					res, err := p.a.syncSvc.SyncFromAur(ctx)
					if err != nil {
						return "同步 AUR 失败: " + err.Error()
					}
					return fmt.Sprintf("AUR 同步完成：处理 %d 条，新增 %d，失败 %d", res.Synced, res.Created, res.Failed)
				})
			})
			btn(p.a, ic.Refresh, "更新上游信息").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				names := p.targets()
				if len(names) == 0 {
					ui.Current().Toast("没有可更新的软件包")
					return
				}
				runCheckTask(p.a, ui.Current(), names)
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
			ui.Select(p.statusF, pkgStatusOptions).Label("按更新筛选").Style(s.Of(s.Width(100), s.MinWidth(100)))
			ui.Select(p.typeF, typeFilterOptions()).Label("按包类型筛选").Style(s.Of(s.Width(108), s.MinWidth(108)))
			ui.Select(p.checkerF, checkerFilterOptions()).Label("按检查器筛选").Style(s.Of(s.Width(124), s.MinWidth(124)))
			btn(p.a, ic.Filter, "筛选").OnClick(func() {
				p.page.Set(0)
				p.reload()
			})
			ui.Spacer()
			ui.SearchField(p.query).Placeholder("搜索包名").Label("搜索软件").
				Style(s.Of(s.Width(170), s.MinWidth(170))).OnChange(func() { p.page.Set(0) })
			btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		})
	})
}

// runCheckTask 启动上游版本检查任务（全部或指定包名）。
func runCheckTask(a *app, c *ui.Context, names []string) {
	a.startTask(c, fmt.Sprintf("检查 %d 个软件包的上游版本…", len(names)), func(ctx context.Context, report func(string, float64)) string {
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
			p.a.router.Push("/packages/" + name)
		})
		rowActionBtn(ic.Edit, "软件编辑", nil, func() {
			p.a.pkgForm.openEdit(name, p.reload)
		})
		rowActionBtn(ic.RefreshCcw, "从AUR同步", func() bool { return p.a.running.Get() }, func() {
			c := ui.Current()
			p.a.startTask(c, "同步 AUR 信息："+name+"…", func(ctx context.Context, report func(string, float64)) string {
				res, err := p.a.syncSvc.UpdateAurInfo(ctx, []string{name})
				if err != nil {
					return "AUR 同步失败: " + err.Error()
				}
				return fmt.Sprintf("AUR 信息更新完成：成功 %d，失败 %d", res.Updated, res.Failed)
			})
		})
		rowActionBtn(ic.SyncPkgbuild, "从PKGBUILD同步", func() bool { return p.a.running.Get() }, func() {
			dir, _ := p.a.st.GetSettingValue("aur_packages_dir")
			dir = strings.TrimSpace(dir)
			if dir == "" {
				ui.Current().Toast("请先在设置中配置 AUR 包文件目录")
				return
			}
			c := ui.Current()
			p.a.startTask(c, "从 PKGBUILD 同步 "+name+"…", func(ctx context.Context, report func(string, float64)) string {
				res, err := service.SyncFromPkgbuild(p.a.st, service.ExpandPath(dir), name)
				if err != nil {
					return "PKGBUILD 同步失败: " + err.Error()
				}
				return fmt.Sprintf("PKGBUILD 同步完成：同步 %d，新增 %d，更新 %d，跳过 %d",
					res.Synced, res.Created, res.Updated, res.Skipped)
			})
		})
		rowActionBtn(ic.Search, "更新上游信息", func() bool { return p.a.running.Get() }, func() {
			runCheckTask(p.a, ui.Current(), []string{name})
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
