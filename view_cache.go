// view_cache.go 实现缓存管理页：缓存包列表/筛选/分页/多选、扫描所有缓存目录、清空记录、
// 备份新版到已有位置、备份到子目录、清理系统/自定义缓存与安装（含免密 sudoers 检测）。
package main

import (
	"fmt"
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
	errMsg   *ui.Signal[string]
}

func newCachePage(a *app) *cachePage {
	return &cachePage{
		a: a, items: newSliceSignal[model.CacheSoftwareEntry](),
		query: ui.NewSignal(""), archF: ui.NewSignal("全部"), page: ui.NewSignal(0),
		chosen: ui.NewSet[int64](), pageSize: ui.NewSignal(50), errMsg: ui.NewSignal(""),
	}
}

func (p *cachePage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_cache", 50))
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
			pageHeader(ic.Cache, "缓存管理", "pacman/paru/yay 缓存包记录、备份与缓存清理", nil)
			p.renderToolbar()
			p.renderTable()
			p.renderFooter()
		})
	})
}

func cacheColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 40, Fixed: true},
		{ID: "filename", Title: "文件名", MinWidth: 280},
		{ID: "pkgname", Title: "包名", Width: 180},
		{ID: "version", Title: "版本", Width: 130},
		{ID: "arch", Title: "架构", Width: 80},
		{ID: "dir", Title: "缓存目录", MinWidth: 220},
	}
}

func (p *cachePage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	ui.Table(items, func(it model.CacheSoftwareEntry) int64 { return it.ID }, cacheColumns(), func(it model.CacheSoftwareEntry, col int) {
		switch col {
		case 0:
			ui.Text(func() string {
				if p.chosen.Has(it.ID) {
					return "☑"
				}
				return "☐"
			})
		case 1:
			ui.Text(it.Filename).Style(s.Of(s.NoWrap(true)))
		case 2:
			ui.Text(it.Pkgname)
		case 3:
			ui.Text(fmt.Sprintf("%s-%s", it.Pkgver, it.Pkgrel))
		case 4:
			ui.Text(it.Arch)
		case 5:
			ui.Text(it.CacheDirectory).Style(s.Of(s.NoWrap(true)))
		}
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.CacheSoftwareEntry) string { return it.Filename }).
		Label("缓存列表").Style(sTable)
}

func (p *cachePage) renderFooter() {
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
