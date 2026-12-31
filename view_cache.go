// view_cache.go 实现缓存管理页：缓存包列表/筛选/分页/多选、扫描所有缓存目录、清空记录、
// 备份新版到已有位置、备份到子目录、清理系统/自定义缓存与安装（含免密 sudoers 检测）。
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// cachePage 持有缓存管理页状态。
type cachePage struct {
	a        *app
	items    *ui.Signal[[]model.CacheSoftwareEntry]
	query    *ui.Signal[string]
	archF    *ui.Signal[string]
	page     *ui.Signal[int]
	chosen   *ui.Set[int64]
	pageSize *ui.Signal[int]
	tableH   *ui.Signal[float64]
	errMsg   *ui.Signal[string]
}

func newCachePage(a *app) *cachePage {
	return &cachePage{
		a: a, items: newSliceSignal[model.CacheSoftwareEntry](),
		query: ui.NewSignal(""), archF: ui.NewSignal("全部"), page: ui.NewSignal(0),
		chosen: ui.NewSet[int64](), pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0), errMsg: ui.NewSignal(""),
	}
}

func (p *cachePage) reload() {
	p.pageSize.Set(p.a.listPageSize("list_page_size_cache", 50, p.tableH.Peek(), 34))
	items, err := p.a.st.GetAllCacheEntries()
	if err != nil {
		p.errMsg.Set("加载缓存列表失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func (p *cachePage) archOptions() []string {
	seen := map[string]bool{"": true}
	out := []string{"全部"}
	for _, it := range p.items.Get() {
		if !seen[it.Arch] {
			seen[it.Arch] = true
			out = append(out, it.Arch)
		}
	}
	return out
}

func (p *cachePage) filtered() []model.CacheSoftwareEntry {
	all := p.items.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	af := p.archF.Get()
	out := make([]model.CacheSoftwareEntry, 0, len(all))
	for _, it := range all {
		if af != "全部" && it.Arch != af {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.Filename), q) &&
			!strings.Contains(strings.ToLower(it.Pkgname), q) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (p *cachePage) pageItems() []model.CacheSoftwareEntry {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *cachePage) selectedEntries() []model.CacheSoftwareEntry {
	want := map[int64]bool{}
	if p.chosen.PeekLen() > 0 {
		for _, id := range p.chosen.PeekKeys() {
			want[id] = true
		}
	} else {
		for _, it := range p.filtered() {
			want[it.ID] = true
		}
	}
	out := []model.CacheSoftwareEntry{}
	for _, it := range p.items.Peek() {
		if want[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

func (p *cachePage) render() {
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

func cacheColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 48, Fixed: true, Align: s.Center},
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "pkgname", Title: "软件包", MinWidth: 160},
		{ID: "epoch", Title: "Epoch", MinWidth: 70},
		{ID: "version", Title: "版本", MinWidth: 110},
		{ID: "pkgrel", Title: "PkgRel", MinWidth: 76},
		{ID: "arch", Title: "架构", MinWidth: 80},
		{ID: "dir", Title: "缓存目录", MinWidth: 160},
		{ID: "actions", Title: "操作", Width: 112, Fixed: true},
	}
}

func (p *cachePage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	tbl := ui.Table(items, func(it model.CacheSoftwareEntry) int64 { return it.ID }, cacheColumns(), func(it model.CacheSoftwareEntry, col int) {
		rowIdx := rowIndexOf(items.Get(), func(x model.CacheSoftwareEntry) int64 { return x.ID }, it.ID)
		stripeCell(rowIdx, func() {
			switch col {
			case 0:
				selectMark(func() bool { return p.chosen.Has(it.ID) })
			case 1:
				ui.Text(rowNumberText(items.Get(), func(x model.CacheSoftwareEntry) int64 { return x.ID },
					it.ID, p.page.Get(), p.pageSize.Get())).Style(sMuted)
			case 2:
				ui.Text(it.Pkgname).Style(s.Of(s.FontWeight(s.Bold), s.NoWrap(true)))
			case 3:
				ui.Text(epochText(it.Epoch))
			case 4:
				ui.Text(it.Pkgver).Style(s.Of(s.NoWrap(true)))
			case 5:
				ui.Text(it.Pkgrel)
			case 6:
				ui.Text(it.Arch)
			case 7:
				ui.Text(it.CacheDirectory).Style(s.Of(s.NoWrap(true)))
			case 8:
				p.renderRowActions(it)
			}

		})
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.CacheSoftwareEntry) string { return it.Filename }).
		HeaderCell(centerTableHeader).Label("缓存列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_cache", 50, 34, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *cachePage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		func() int { return p.chosen.Len() },
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
}
