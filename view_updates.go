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
	tableH   *ui.Signal[float64]
	errMsg   *ui.Signal[string]

	previewOpen *ui.Signal[bool]
	previews    *ui.Signal[[]model.SoftwareUpdatePreview]
}

func newUpdatesPage(a *app) *updatesPage {
	return &updatesPage{
		a: a, items: newSliceSignal[model.SoftwareUpdateItem](),
		statusF: ui.NewSignal("全部"), query: ui.NewSignal(""), page: ui.NewSignal(0),
		chosen: ui.NewSet[string](), pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0), errMsg: ui.NewSignal(""),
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
	p.pageSize.Set(p.a.listPageSize("list_page_size_update", 50, p.tableH.Peek(), 34))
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
		{ID: "pick", Title: "", Width: 48, Fixed: true, Align: s.Center},
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "pkgname", Title: "软件包", MinWidth: 180},
		{ID: "aur", Title: "AUR 版本", MinWidth: 110},
		{ID: "upstream", Title: "上游版本", MinWidth: 110},
		{ID: "local", Title: "本地 PKGBUILD", MinWidth: 130},
		{ID: "status", Title: "状态", MinWidth: 100},
		{ID: "actions", Title: "操作", Width: 60, Fixed: true},
	}
}

func (p *updatesPage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	tbl := ui.Table(items, func(it model.SoftwareUpdateItem) string { return it.Pkgname }, updateColumns(), func(it model.SoftwareUpdateItem, col int) {
		rowIdx := rowIndexOf(items.Get(), func(x model.SoftwareUpdateItem) string { return x.Pkgname }, it.Pkgname)
		stripeCell(rowIdx, func() {
			switch col {
			case 0:
				selectMark(func() bool { return p.chosen.Has(it.Pkgname) })
			case 1:
				ui.Text(rowNumberText(items.Get(), func(x model.SoftwareUpdateItem) string { return x.Pkgname },
					it.Pkgname, p.page.Get(), p.pageSize.Get())).Style(sMuted)
			case 2:
				ui.Text(it.Pkgname).Style(s.Of(s.FontWeight(s.Bold), s.NoWrap(true)))
			case 3:
				ui.Text(optStr(it.AurVersion))
			case 4:
				ui.Text(optStr(it.UpstreamVersion))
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
				name := it.Pkgname
				rowActionBtn(ic.UpdateApply, "预览并写回该包",
					func() bool { return p.a.running.Get() || it.Status == model.UpdateNoUpstream },
					func() {
						previews := p.a.upd.PreviewSoftwareUpdates([]string{name})
						p.previews.Set(previews)
						p.previewOpen.Set(true)
					})
			}

		})
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.SoftwareUpdateItem) string { return it.Pkgname }).
		HeaderCell(centerTableHeader).Label("更新列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_update", 50, 34, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *updatesPage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		func() int { return p.chosen.Len() },
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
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
