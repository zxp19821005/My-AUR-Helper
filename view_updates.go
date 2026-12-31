// view_updates.go 实现软件更新工作台：is_outdated 列表、状态筛选/分页/多选、
// dry-run diff 预览与应用写回 PKGBUILD。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

var updateStatusOptions = []string{"全部", "pending", "local_updated", "missing", "no_upstream"}

// updatesPage 持有软件更新工作台状态。
type updatesPage struct {
	a        *app
	items    *ui.Signal[[]model.SoftwareUpdateItem]
	statusF  *ui.Signal[string]
	query    *ui.Signal[string]
	page     *ui.Signal[int]
	chosen   *ui.Set[string]
	pageSize *ui.Signal[int]
	errMsg   *ui.Signal[string]

	previewOpen *ui.Signal[bool]
	previews    *ui.Signal[[]model.SoftwareUpdatePreview]
}

func newUpdatesPage(a *app) *updatesPage {
	return &updatesPage{
		a: a, items: newSliceSignal[model.SoftwareUpdateItem](),
		statusF: ui.NewSignal("全部"), query: ui.NewSignal(""), page: ui.NewSignal(0),
		chosen: ui.NewSet[string](), pageSize: ui.NewSignal(50), errMsg: ui.NewSignal(""),
		previewOpen: ui.NewSignal(false), previews: newSliceSignal[model.SoftwareUpdatePreview](),
	}
}

func updateStatusLabel(st model.SoftwareUpdateStatus) string {
	switch st {
	case model.UpdateLocalUpdated:
		return "本地已更新"
	case model.UpdateMissing:
		return "缺少 PKGBUILD"
	case model.UpdateNoUpstream:
		return "无上游版本"
	default:
		return "待写回"
	}
}

func (p *updatesPage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_update", 50))
	items, err := p.a.upd.ListSoftwareUpdates()
	if err != nil {
		p.items.Set(nil)
		p.errMsg.Set(err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func (p *updatesPage) filtered() []model.SoftwareUpdateItem {
	all := p.items.Get()
	stF := p.statusF.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	out := make([]model.SoftwareUpdateItem, 0, len(all))
	for _, it := range all {
		if stF != "全部" && string(it.Status) != stF {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Pkgname), q) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (p *updatesPage) pageItems() []model.SoftwareUpdateItem {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *updatesPage) targets() []string {
	if p.chosen.PeekLen() > 0 {
		return p.chosen.PeekKeys()
	}
	list := p.filtered()
	out := make([]string, 0, len(list))
	for _, it := range list {
		out = append(out, it.Pkgname)
	}
	return out
}

func (p *updatesPage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		_ = p.chosen.Len()
		ui.Column().Style(sPage).Children(func() {
			pageHeader(ic.Updates, "软件更新", "对 is_outdated=1 的软件包预览 diff 并写回本地 PKGBUILD（不改数据库）", nil)
			p.renderToolbar()
			ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
				ui.Text(p.errMsg).Style(sDanger)
			})
			p.renderTable()
			p.renderFooter()
			p.renderPreviewDialog()
		})
	})
}

func (p *updatesPage) renderToolbar() {
	ui.Row().Style(sRowFill).Children(func() {
		btn(p.a, ic.UpdatePreview, "预览 diff").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			names := p.targets()
			if len(names) == 0 {
				ui.Current().Toast("没有可预览的软件包")
				return
			}
			previews := p.a.upd.PreviewSoftwareUpdates(names)
			p.previews.Set(previews)
			p.previewOpen.Set(true)
		})
		primaryBtn(p.a, ic.UpdateApply, "应用写回").Disabled(func() bool { return p.a.running.Get() || len(p.targets()) == 0 }).OnClick(func() {
			names := p.targets()
			if len(names) == 0 {
				ui.Current().Toast("没有可应用的软件包")
				return
			}
			p.a.confirm("应用软件更新", fmt.Sprintf("将备份为 PKGBUILD.bak 并写回 %d 个 PKGBUILD（pkgrel 重置为 1），确定继续？", len(names)), func() {
				c := ui.Current()
				p.a.startTask(c, fmt.Sprintf("写回 %d 个 PKGBUILD…", len(names)), func(ctx context.Context, report func(string, float64)) string {
					results := p.a.upd.ApplySoftwareUpdates(names)
					ok := 0
					failed := []string{}
					for _, r := range results {
						if r.Success {
							ok++
						} else {
							failed = append(failed, r.Pkgname)
						}
					}
					msg := fmt.Sprintf("写回完成：成功 %d / 共 %d", ok, len(results))
					if len(failed) > 0 {
						msg += "，失败: " + strings.Join(failed, ", ")
					}
					return msg
				})
			})
		})
		btn(p.a, ic.Clear, "清空选择").OnClick(func() { p.chosen.Clear() })
		btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		ui.Select(p.statusF, updateStatusOptions).Label("状态筛选").Style(s.Of(s.Width(150)))
		ui.Spacer()
		ui.SearchField(p.query).Placeholder("搜索包名").Label("搜索更新").
			Style(s.Of(s.Width(220))).OnChange(func() { p.page.Set(0) })
	})
}

func updateColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 40, Fixed: true},
		{ID: "pkgname", Title: "包名", MinWidth: 200},
		{ID: "aur", Title: "AUR 版本", Width: 120},
		{ID: "upstream", Title: "上游版本", Width: 120},
		{ID: "target", Title: "目标版本", Width: 120},
		{ID: "local", Title: "本地 pkgver-pkgrel", Width: 150},
		{ID: "status", Title: "状态", Width: 110},
		{ID: "path", Title: "PKGBUILD 路径", MinWidth: 220},
	}
}

func (p *updatesPage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	ui.Table(items, func(it model.SoftwareUpdateItem) string { return it.Pkgname }, updateColumns(), func(it model.SoftwareUpdateItem, col int) {
		switch col {
		case 0:
			ui.Text(func() string {
				if p.chosen.Has(it.Pkgname) {
					return "☑"
				}
				return "☐"
			})
		case 1:
			ui.Text(it.Pkgname).Style(s.Of(s.NoWrap(true)))
		case 2:
			ui.Text(optStr(it.AurVersion))
		case 3:
			ui.Text(optStr(it.UpstreamVersion))
		case 4:
			ui.Text(it.TargetVersion)
		case 5:
			ui.Text(func() string {
				if it.LocalPkgver == nil {
					return "—"
				}
				return *it.LocalPkgver + "-" + optStr(it.LocalPkgrel)
			})
		case 6:
			ui.Text(updateStatusLabel(it.Status))
		case 7:
			ui.Text(optStr(it.PkgbuildPath)).Style(s.Of(s.NoWrap(true)))
		}
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.SoftwareUpdateItem) string { return it.Pkgname }).
		Label("更新列表").Style(sTable)
}

func (p *updatesPage) renderFooter() {
	ui.Row().Style(sRowFill).Children(func() {
		btn(p.a, ic.PagePrev, "上一页").Disabled(func() bool { return p.page.Get() <= 0 }).OnClick(func() {
			p.page.Update(func(v int) int {
				if v > 0 {
					return v - 1
				}
				return v
			})
		})
		ui.Text(func() string {
			return fmt.Sprintf("第 %d / %d 页", p.page.Get()+1, pageTotal(len(p.filtered()), p.pageSize.Get()))
		})
		btn(p.a, ic.PageNext, "下一页").Disabled(func() bool {
			return p.page.Get()+1 >= pageTotal(len(p.filtered()), p.pageSize.Get())
		}).OnClick(func() { p.page.Update(func(v int) int { return v + 1 }) })
		ui.Text(func() string {
			return fmt.Sprintf("共 %d 条 · 已选 %d 条 · 本页 %d 行 / 每页 %d 行",
				len(p.filtered()), p.chosen.Len(), len(p.pageItems()), p.pageSize.Get())
		}).Style(sMuted)
	})
}

func (p *updatesPage) renderPreviewDialog() {
	ui.Dialog(p.previewOpen, func(panel ui.Element) {
		panel.Label("更新预览")
		panel.Style(s.Of(s.Width(820), s.MaxWidth(820)))
		ui.Text("PKGBUILD 更新预览（dry-run，未写盘）").Style(sTitle)
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(460))).Scrollbars(false).Children(func() {
			for _, pv := range p.previews.Peek() {
				ui.Column().Style(s.Of(s.Padding(8), s.Gap(4), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6))).Children(func() {
					ui.Text(pv.Pkgname).Style(sSubTitle)
					if pv.Error != nil {
						ui.Text("错误: " + *pv.Error).Style(sDanger)
						return
					}
					ui.Text(fmt.Sprintf("pkgver: %s → %s · pkgrel: %s → %s · %s",
						pv.OldPkgver, pv.NewPkgver, pv.OldPkgrel, pv.NewPkgrel, pv.PkgbuildPath)).Style(sMuted)
					ui.Text(pv.Diff).Style(sMono)
				})
			}
		})
		ui.Row().Style(sRowEnd).Children(func() {
			primaryBtn(p.a, ic.Clear, "关闭").OnClick(func() { p.previewOpen.Set(false) })
		})
	})
}
