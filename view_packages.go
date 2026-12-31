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

const filterAll = "全部"

var pkgStatusOptions = []string{filterAll, "需更新", "最新"}

// 快速筛选条件（来自原项目 FilterBar，满足任一条件即命中）。
type quickFilterOption struct {
	key   string
	label string
	desc  string
}

const (
	qfUpstreamURLEmpty     = "upstream_url_empty"
	qfAurUpdateFailed      = "aur_update_failed"
	qfUpstreamUpdateFailed = "upstream_update_failed"
	qfUpstreamURLAbnormal  = "upstream_url_abnormal"
	qfLicenseMissing       = "license_missing"
)

var quickFilterOptions = []quickFilterOption{
	{qfUpstreamURLEmpty, "上游URL为空", "未配置上游仓库地址"},
	{qfAurUpdateFailed, "AUR更新失败", "未获取到AUR版本信息"},
	{qfUpstreamUpdateFailed, "上游更新失败", "未获取到上游版本信息"},
	{qfUpstreamURLAbnormal, "上游地址异常", "上游URL验证不通过"},
	{qfLicenseMissing, "License缺失", "未获取到上游License信息"},
}

// 下拉框为各筛选项赋予明确的“全部”文案，避免三个下拉都显示“全部”。
func pkgStatusFilterName(v string) string {
	if v == filterAll {
		return "全部软件"
	}
	return v
}

func pkgTypeFilterName(v string) string {
	if v == filterAll {
		return "全部类型"
	}
	return v
}

func pkgCheckerFilterName(v string) string {
	if v == filterAll {
		return "全部检查器"
	}
	return v
}

func pkgLangFilterName(v string) string {
	if v == filterAll {
		return "全部语言"
	}
	return v
}

// langFilterOptions 返回语言筛选下拉选项（来自编程语言管理表中的全部语言）。
func (p *packagesPage) langFilterOptions() []string {
	out := []string{filterAll}
	out = append(out, p.langOpts.Get()...)
	return out
}

// packagesPage 持有软件列表页状态。
type packagesPage struct {
	a          *app
	items      *ui.Signal[[]model.SoftwareListEntry]
	query      *ui.Signal[string]
	statusF    *ui.Signal[string]
	typeF      *ui.Signal[string]
	checkerF   *ui.Signal[string]
	langF      *ui.Signal[string]
	langOpts   *ui.Signal[[]string]
	page       *ui.Signal[int]
	chosen     *ui.Set[string]
	pageSize   *ui.Signal[int]
	tableH     *ui.Signal[float64]
	order      *ui.Signal[ui.SortOrder]
	errMsg     *ui.Signal[string]
	filterOpen *ui.Signal[bool]
	quickF     *ui.Set[string]
}

func newPackagesPage(a *app) *packagesPage {
	return &packagesPage{
		a: a, items: newSliceSignal[model.SoftwareListEntry](),
		query: ui.NewSignal(""), statusF: ui.NewSignal(filterAll), typeF: ui.NewSignal(filterAll),
		checkerF: ui.NewSignal(filterAll), langF: ui.NewSignal(filterAll), langOpts: newSliceSignal[string](),
		page: ui.NewSignal(0), chosen: ui.NewSet[string](),
		pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0), order: ui.NewSignal(ui.SortOrder{Column: "pkgname"}),
		errMsg: ui.NewSignal(""), filterOpen: ui.NewSignal(false), quickF: ui.NewSet[string](),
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
	if langs, err := p.a.enums.GetLanguages(); err == nil {
		names := make([]string, 0, len(langs))
		hasCurrent := false
		cur := p.langF.Peek()
		for _, l := range langs {
			names = append(names, l.Name)
			if l.Name == cur {
				hasCurrent = true
			}
		}
		p.langOpts.Set(names)
		if cur != filterAll && !hasCurrent {
			p.langF.Set(filterAll)
		}
	}
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func typeFilterOptions() []string {
	out := []string{filterAll}
	for _, o := range pkgTypeOptions {
		out = append(out, o.label)
	}
	return out
}

func checkerFilterOptions() []string {
	return append([]string{filterAll}, checkerLabels()...)
}

// activeFilterCount 返回当前生效的筛选条件数量（三个条件下拉 + 快速筛选）。
func (p *packagesPage) activeFilterCount() int {
	n := p.quickF.Len()
	if p.statusF.Get() != filterAll {
		n++
	}
	if p.typeF.Get() != filterAll {
		n++
	}
	if p.checkerF.Get() != filterAll {
		n++
	}
	if p.langF.Get() != filterAll {
		n++
	}
	return n
}

// clearFilters 清空全部筛选条件并回到第一页。
func (p *packagesPage) clearFilters() {
	p.statusF.Set(filterAll)
	p.typeF.Set(filterAll)
	p.checkerF.Set(filterAll)
	p.langF.Set(filterAll)
	p.quickF.Clear()
	p.page.Set(0)
}

// languageIDsByName 返回指定语言名称对应的枚举 ID 集合。
func (p *packagesPage) languageIDsByName(name string) map[int64]bool {
	out := map[int64]bool{}
	langs, err := p.a.enums.GetLanguages()
	if err != nil {
		return out
	}
	for _, l := range langs {
		if strings.EqualFold(l.Name, name) {
			out[l.ID] = true
		}
	}
	return out
}

// hasLanguageID 判断软件的语言 ID 列表是否命中任一目标语言。
func hasLanguageID(ids []int64, want map[int64]bool) bool {
	for _, id := range ids {
		if want[id] {
			return true
		}
	}
	return false
}

// matchesQuickFilter 判断条目是否命中当前激活的快速筛选（OR 逻辑，无激活条件时通过）。
func (p *packagesPage) matchesQuickFilter(it model.SoftwareListEntry) bool {
	if p.quickF.PeekLen() == 0 {
		return true
	}
	if p.quickF.PeekHas(qfUpstreamURLEmpty) && (it.UpstreamURL == nil || strings.TrimSpace(*it.UpstreamURL) == "") {
		return true
	}
	if p.quickF.PeekHas(qfAurUpdateFailed) && (it.AurVersion == nil || strings.TrimSpace(*it.AurVersion) == "") {
		return true
	}
	if p.quickF.PeekHas(qfUpstreamUpdateFailed) && (it.UpstreamVersion == nil || strings.TrimSpace(*it.UpstreamVersion) == "") {
		return true
	}
	if p.quickF.PeekHas(qfUpstreamURLAbnormal) && it.UpstreamURLStatus != nil && *it.UpstreamURLStatus != model.URLStatusOK {
		return true
	}
	if p.quickF.PeekHas(qfLicenseMissing) && (it.UpstreamLicenseID == nil || strings.TrimSpace(*it.UpstreamLicenseID) == "") {
		return true
	}
	return false
}

// filtered 应用搜索与状态/类型/检查器筛选，并按当前排序规则排序。
func (p *packagesPage) filtered() []model.SoftwareListEntry {
	all := p.items.Get()
	_ = p.quickF.Len()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	stF, tyF, ckF := p.statusF.Get(), p.typeF.Get(), p.checkerF.Get()
	langF := p.langF.Get()
	var langIDs map[int64]bool
	if langF != filterAll {
		langIDs = p.languageIDsByName(langF)
	}
	out := make([]model.SoftwareListEntry, 0, len(all))
	for _, it := range all {
		if stF == "需更新" && !it.IsOutdated {
			continue
		}
		if stF == "最新" && it.IsOutdated {
			continue
		}
		if tyF != filterAll && packageTypeLabel(it.PackageTypeID) != tyF {
			continue
		}
		if ckF != filterAll && checkerTypeLabel(it.CheckerTypeID) != ckF {
			continue
		}
		if langF != filterAll && !hasLanguageID(it.LanguageIDs, langIDs) {
			continue
		}
		if !p.matchesQuickFilter(it) {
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

// neighborsOf 返回当前筛选/搜索/排序结果中指定包名的前一个与后一个包名；
// 无筛选条件时使用默认全量列表，若有筛选条件则使用筛选后的列表。
func (p *packagesPage) neighborsOf(name string) (prev, next *string) {
	entries := p.filtered()
	idx := slices.IndexFunc(entries, func(it model.SoftwareListEntry) bool { return it.Pkgname == name })
	if idx < 0 {
		return nil, nil
	}
	if idx > 0 {
		v := entries[idx-1].Pkgname
		prev = &v
	}
	if idx+1 < len(entries) {
		v := entries[idx+1].Pkgname
		next = &v
	}
	return prev, next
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
	ui.Column().Style(sPage).Children(func() {
		p.renderToolbar()
		p.renderTable()
		p.renderFooter()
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
			p.a.pkgDetail.openDetail(it.Pkgname)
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
