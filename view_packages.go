// view_packages.go 实现软件管理页：虚拟表格、搜索/状态/类型/检查器筛选、分页、
// 多选（按 pkgname 同步）与批量/同步/检查/导入/删除操作入口。
package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

var pkgStatusOptions = []string{"全部", "需更新", "最新"}

// packagesPage 持有软件列表页状态。
type packagesPage struct {
	a        *app
	items    *ui.Signal[[]model.SoftwareListEntry]
	query    *ui.Signal[string]
	statusF  *ui.Signal[string]
	typeF    *ui.Signal[string]
	checkerF *ui.Signal[string]
	page     *ui.Signal[int]
	chosen   *ui.Set[string]
	pageSize *ui.Signal[int]
	order    *ui.Signal[ui.SortOrder]
	errMsg   *ui.Signal[string]
}

func newPackagesPage(a *app) *packagesPage {
	return &packagesPage{
		a: a, items: newSliceSignal[model.SoftwareListEntry](),
		query: ui.NewSignal(""), statusF: ui.NewSignal("全部"), typeF: ui.NewSignal("全部"),
		checkerF: ui.NewSignal("全部"), page: ui.NewSignal(0), chosen: ui.NewSet[string](),
		pageSize: ui.NewSignal(50), order: ui.NewSignal(ui.SortOrder{Column: "pkgname"}),
		errMsg: ui.NewSignal(""),
	}
}

// reload 读取软件列表视图并刷新分页大小设置。
func (p *packagesPage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_software", 50))
	items, err := p.a.sw.ListSoftwareView()
	if err != nil {
		p.errMsg.Set("加载软件列表失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func typeFilterOptions() []string {
	out := []string{"全部"}
	for _, o := range pkgTypeOptions {
		out = append(out, o.label)
	}
	return out
}

func checkerFilterOptions() []string {
	return append([]string{"全部"}, checkerLabels()...)
}

// filtered 应用搜索与状态/类型/检查器筛选，并按当前排序规则排序。
func (p *packagesPage) filtered() []model.SoftwareListEntry {
	all := p.items.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	stF, tyF, ckF := p.statusF.Get(), p.typeF.Get(), p.checkerF.Get()
	out := make([]model.SoftwareListEntry, 0, len(all))
	for _, it := range all {
		if stF == "需更新" && !it.IsOutdated {
			continue
		}
		if stF == "最新" && it.IsOutdated {
			continue
		}
		if tyF != "全部" && packageTypeLabel(it.PackageTypeID) != tyF {
			continue
		}
		if ckF != "全部" && checkerTypeLabel(it.CheckerTypeID) != ckF {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Pkgname), q) {
			continue
		}
		out = append(out, it)
	}
	order := p.order.Get()
	slices.SortStableFunc(out, func(a, b model.SoftwareListEntry) int {
		d := compareEntries(a, b, order.Column)
		if order.Descending {
			return -d
		}
		return d
	})
	return out
}

func cmpVersion(a, b string) int {
	c := version.CompareVercmp(a, b)
	if c == version.GreaterThan {
		return 1
	}
	if c == version.LessThan {
		return -1
	}
	return 0
}

func compareEntries(a, b model.SoftwareListEntry, col string) int {
	switch col {
	case "aur":
		return cmpVersion(optStr(a.AurVersion), optStr(b.AurVersion))
	case "upstream":
		return cmpVersion(optStr(a.UpstreamVersion), optStr(b.UpstreamVersion))
	case "type":
		return int(a.PackageTypeID) - int(b.PackageTypeID)
	case "checker":
		return int(a.CheckerTypeID) - int(b.CheckerTypeID)
	case "status":
		return boolInt(a.IsOutdated) - boolInt(b.IsOutdated)
	default:
		return strings.Compare(strings.ToLower(a.Pkgname), strings.ToLower(b.Pkgname))
	}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (p *packagesPage) pageItems() []model.SoftwareListEntry {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

// targets 返回批量操作目标包名：有勾选取所选，否则取当前筛选结果。
func (p *packagesPage) targets() []string {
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

func pkgColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 40, Fixed: true},
		{ID: "pkgname", Title: "包名", MinWidth: 220, Sortable: true},
		{ID: "aur", Title: "AUR 版本", Width: 130, Sortable: true},
		{ID: "upstream", Title: "上游版本", Width: 130, Sortable: true},
		{ID: "type", Title: "类型", Width: 90, Sortable: true},
		{ID: "checker", Title: "检查器", Width: 110, Sortable: true},
		{ID: "status", Title: "状态", Width: 80, Sortable: true},
	}
}

func (p *packagesPage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		_ = p.chosen.Len()
		ui.Column().Style(sPage).Children(func() {
			pageHeader(ic.Packages, "软件管理", "跟踪的 AUR 软件包、上游版本与检查状态", nil)
			p.renderToolbar()
			p.renderTable()
			p.renderFooter()
		})
	})
}

func (p *packagesPage) renderTable() {
	filtered := ui.NewMemoFunc(p.filtered, nil)
	pageItems := ui.NewMemoFunc(func() []model.SoftwareListEntry {
		list := filtered.Get()
		start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
		return list[start:end]
	}, nil)
	ui.Table(pageItems, func(it model.SoftwareListEntry) string { return it.Pkgname }, pkgColumns(), func(it model.SoftwareListEntry, col int) {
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
			ui.Text(optStr(it.AurVersion)).Style(s.Of(s.NoWrap(true)))
		case 3:
			ui.Text(optStr(it.UpstreamVersion)).Style(s.Of(s.NoWrap(true)))
		case 4:
			ui.Text(packageTypeLabel(it.PackageTypeID))
		case 5:
			ui.Text(checkerTypeLabel(it.CheckerTypeID))
		case 6:
			ui.Text(statusLabel(it.IsOutdated))
		}
	}).Sort(p.order).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		OnActivate(func(it model.SoftwareListEntry) {
			p.a.router.Push("/packages/" + it.Pkgname)
		}).RowLabel(func(it model.SoftwareListEntry) string { return it.Pkgname }).
		Label("软件列表").Style(sTable)
}

func (p *packagesPage) renderFooter() {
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
