// view_license.go 实现许可证管理页：列表搜索/分页、新增/编辑/删除与 SPDX 在线同步。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// licensePage 持有许可证管理页状态。
type licensePage struct {
	a        *app
	items    *ui.Signal[[]model.EnumLicense]
	query    *ui.Signal[string]
	page     *ui.Signal[int]
	pageSize *ui.Signal[int]
	tableH   *ui.Signal[float64]
	selected *ui.Signal[int64]
	errMsg   *ui.Signal[string]

	editOpen *ui.Signal[bool]
	editID   *ui.Signal[int64]
	editSPDX *ui.Signal[string]
	editFull *ui.Signal[string]
	editErr  *ui.Signal[string]
}

func newLicensePage(a *app) *licensePage {
	return &licensePage{
		a: a, items: newSliceSignal[model.EnumLicense](), query: ui.NewSignal(""),
		page: ui.NewSignal(0), pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0), selected: ui.NewSignal(int64(0)),
		errMsg: ui.NewSignal(""), editOpen: ui.NewSignal(false), editID: ui.NewSignal(int64(0)),
		editSPDX: ui.NewSignal(""), editFull: ui.NewSignal(""), editErr: ui.NewSignal(""),
	}
}

func (p *licensePage) reload() {
	p.pageSize.Set(p.a.listPageSize("list_page_size_license", 50, p.tableH.Peek(), 34))
	items, err := p.a.enums.GetLicenses()
	if err != nil {
		p.errMsg.Set("加载许可证失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
}

func (p *licensePage) filtered() []model.EnumLicense {
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	out := []model.EnumLicense{}
	for _, it := range p.items.Get() {
		if q == "" || strings.Contains(strings.ToLower(it.SPDXID), q) ||
			strings.Contains(strings.ToLower(it.FullName), q) {
			out = append(out, it)
		}
	}
	return out
}

func (p *licensePage) pageItems() []model.EnumLicense {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *licensePage) findByID(id int64) *model.EnumLicense {
	for _, it := range p.items.Peek() {
		if it.ID == id {
			v := it
			return &v
		}
	}
	return nil
}

func (p *licensePage) openEdit(lic *model.EnumLicense) {
	if lic == nil {
		p.editID.Set(0)
		p.editSPDX.Set("")
		p.editFull.Set("")
	} else {
		p.editID.Set(lic.ID)
		p.editSPDX.Set(lic.SPDXID)
		p.editFull.Set(lic.FullName)
	}
	p.editErr.Set("")
	p.editOpen.Set(true)
}

func (p *licensePage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		ui.Column().Style(sPage).Children(func() {
			p.renderToolbar()
			ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
				ui.Text(p.errMsg).Style(sDanger)
			})
			p.renderTable()
			p.renderFooter()
			p.renderEditDialog()
		})
	})
}

func (p *licensePage) renderToolbar() {
	ui.Row().Style(sRowFill).Children(func() {
		primaryBtn(p.a, ic.Add, "新增").OnClick(func() { p.openEdit(nil) })
		btn(p.a, ic.Edit, "编辑所选").Disabled(func() bool { return p.selected.Get() == 0 }).OnClick(func() {
			p.openEdit(p.findByID(p.selected.Peek()))
		})
		btn(p.a, ic.Delete, "删除所选").Disabled(func() bool { return p.selected.Get() == 0 }).OnClick(func() {
			lic := p.findByID(p.selected.Peek())
			if lic == nil {
				return
			}
			p.a.confirm("删除许可证", fmt.Sprintf("确定删除许可证 %s？", lic.SPDXID), func() {
				if err := p.a.enums.DeleteLicense(lic.ID); err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				p.selected.Set(0)
				p.reload()
			})
		})
		btn(p.a, ic.RefreshCcw, "同步 SPDX").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			c := ui.Current()
			p.a.startTask(c, "从 SPDX 同步许可证列表…", func(ctx context.Context, report func(string, float64)) string {
				report("下载 SPDX licenses.json…", 0.3)
				n, err := p.a.enums.SyncLicensesFromSPDX(ctx, httpclient.Shared())
				if err != nil {
					return "SPDX 同步失败: " + err.Error()
				}
				return fmt.Sprintf("SPDX 同步完成，共 %d 条许可证", n)
			})
		})
		btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		ui.Spacer()
		ui.SearchField(p.query).Placeholder("搜索 SPDX / 全称").Label("搜索许可证").
			Style(s.Of(s.Width(240))).OnChange(func() { p.page.Set(0) })
	})
}

func licenseColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "spdx", Title: "SPDX ID", MinWidth: 160, Sortable: true},
		{ID: "name", Title: "全名", MinWidth: 220, Sortable: true},
		{ID: "actions", Title: "操作", Width: 76, Fixed: true},
	}
}

func (p *licensePage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	tbl := ui.Table(items, func(it model.EnumLicense) int64 { return it.ID }, licenseColumns(), func(it model.EnumLicense, col int) {
		rowIdx := rowIndexOf(items.Get(), func(x model.EnumLicense) int64 { return x.ID }, it.ID)
		stripeCell(rowIdx, func() {
			switch col {
			case 0:
				ui.Text(rowNumberText(items.Get(), func(x model.EnumLicense) int64 { return x.ID },
					it.ID, p.page.Get(), p.pageSize.Get())).Style(sMuted)
			case 1:
				ui.Text(it.SPDXID)
			case 2:
				ui.Text(it.FullName).Style(s.Of(s.NoWrap(true)))
			case 3:
				lic := it
				ui.Row().Style(sRowActions).Children(func() {
					rowActionBtn(ic.Edit, "编辑", nil, func() { p.openEdit(&lic) })
					rowActionBtn(ic.Delete, "删除", nil, func() {
						p.a.confirm("删除许可证", fmt.Sprintf("确定删除 License %q 吗？", lic.SPDXID), func() {
							if err := p.a.enums.DeleteLicense(lic.ID); err != nil {
								ui.Current().Toast("删除失败: " + err.Error())
								return
							}
							ui.Current().Toast("已删除 License")
							if p.selected.Peek() == lic.ID {
								p.selected.Set(0)
							}
							p.reload()
						})
					})
				})
			}

		})
	}).Select(p.selected).RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.EnumLicense) string { return it.SPDXID }).
		HeaderCell(centerTableHeader).Label("许可证列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_license", 50, 34, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *licensePage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		nil,
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
}

func (p *licensePage) renderEditDialog() {
	ui.Dialog(p.editOpen, func(panel ui.Element) {
		panel.Label("编辑许可证")
		ui.Text(func() string {
			if p.editID.Get() == 0 {
				return "新增许可证"
			}
			return "编辑许可证"
		}).Style(sTitle)
		ui.Form(func() {
			ui.Field("SPDX ID", func() { ui.TextInput(p.editSPDX) }).Description("例如 MIT、Apache-2.0")
			ui.Field("全称", func() { ui.TextInput(p.editFull) })
		})
		ui.Show(func() bool { return p.editErr.Get() != "" }, func() {
			ui.Text(p.editErr).Style(sDanger)
		})
		ui.Row().Style(sRowEnd).Children(func() {
			btn(p.a, ic.Clear, "取消").OnClick(func() { p.editOpen.Set(false) })
			primaryBtn(p.a, ic.Save, "保存").OnClick(func() {
				spdx := strings.TrimSpace(p.editSPDX.Peek())
				full := strings.TrimSpace(p.editFull.Peek())
				if spdx == "" || full == "" {
					p.editErr.Set("SPDX ID 与全称不能为空")
					return
				}
				var err error
				if p.editID.Peek() == 0 {
					_, err = p.a.enums.AddLicense(spdx, full)
				} else {
					err = p.a.enums.UpdateLicense(p.editID.Peek(), spdx, full)
				}
				if err != nil {
					p.editErr.Set("保存失败: " + err.Error())
					return
				}
				p.editOpen.Set(false)
				p.reload()
			})
		})
	})
}
