// view_packages.go 实现软件管理页：虚拟表格、搜索/状态/类型/检查器筛选、分页、
// 多选（按 pkgname 同步）与批量/同步/检查/导入/删除操作入口。
package main

import (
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
	tableH   *ui.Signal[float64]
	order    *ui.Signal[ui.SortOrder]
	errMsg   *ui.Signal[string]
}

func newPackagesPage(a *app) *packagesPage {
	return &packagesPage{
		a: a, items: newSliceSignal[model.SoftwareListEntry](),
		query: ui.NewSignal(""), statusF: ui.NewSignal("全部"), typeF: ui.NewSignal("全部"),
		checkerF: ui.NewSignal("全部"), page: ui.NewSignal(0), chosen: ui.NewSet[string](),
		pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0), order: ui.NewSignal(ui.SortOrder{Column: "pkgname"}),
		errMsg: ui.NewSignal(""),
	}
}

// reload 读取软件列表视图并刷新分页大小设置。
func (p *packagesPage) reload() {
	p.pageSize.Set(p.a.listPageSize("list_page_size_software", 50, p.tableH.Peek(), 34))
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
		{ID: "pick", Title: "", Width: 48, Fixed: true, Align: s.Center},
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "pkgname", Title: "软件包", MinWidth: 180, Sortable: true},
		{ID: "aur", Title: "AUR 版本", MinWidth: 110, Sortable: true},
		{ID: "aur_updated", Title: "AUR 最后提交", MinWidth: 120, Align: s.Center},
		{ID: "upstream", Title: "上游版本", MinWidth: 110, Sortable: true},
		{ID: "upstream_checked", Title: "上游检查日期", MinWidth: 120, Align: s.Center},
		{ID: "actions", Title: "操作", Width: 190, Fixed: true},
	}
}

func (p *packagesPage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		_ = p.chosen.Len()
		ui.Column().Style(sPage).Children(func() {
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
	tbl := ui.Table(pageItems, func(it model.SoftwareListEntry) string { return it.Pkgname }, pkgColumns(), func(it model.SoftwareListEntry, col int) {
		rowIdx := rowIndexOf(pageItems.Get(), func(x model.SoftwareListEntry) string { return x.Pkgname }, it.Pkgname)
		stripeCell(rowIdx, func() {
			switch col {
			case 0:
				selectMark(func() bool { return p.chosen.Has(it.Pkgname) })
			case 1:
				ui.Text(rowNumberText(pageItems.Get(), func(x model.SoftwareListEntry) string { return x.Pkgname },
					it.Pkgname, p.page.Get(), p.pageSize.Get())).Style(sMuted)
			case 2:
				style := s.Of(s.NoWrap(true), s.FontWeight(s.Bold))
				if it.IsOutdated {
					style = s.Of(s.NoWrap(true), s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
				}
				ui.Text(it.Pkgname).Style(style)
			case 3:
				ui.Text(optStr(it.AurVersion)).Style(s.Of(s.NoWrap(true)))
			case 4:
				ui.Text(formatDateUnix(it.AurLastUpdated)).Style(s.Of(s.NoWrap(true)))
			case 5:
				ui.Text(optStr(it.UpstreamVersion)).Style(s.Of(s.NoWrap(true)))
			case 6:
				ui.Text(formatDateUnix(it.UpstreamLastChecked)).Style(s.Of(s.NoWrap(true)))
			case 7:
				p.renderRowActions(it)
			}

		})
	}).Sort(p.order).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		OnActivate(func(it model.SoftwareListEntry) {
			p.a.router.Push("/packages/" + it.Pkgname)
		}).RowLabel(func(it model.SoftwareListEntry) string { return it.Pkgname }).
		HeaderCell(centerTableHeader).Label("软件列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_software", 50, 34, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *packagesPage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		func() int { return p.chosen.Len() },
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
}
