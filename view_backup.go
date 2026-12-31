// view_backup.go 实现备份管理页：列表/子目录与架构筛选/分页/多选、扫描目录、清空记录、
// 去重、删除与批量安装（免密 sudoers 检测）。
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/service"
)

// backupPage 持有备份管理页状态。
type backupPage struct {
	a        *app
	items    *ui.Signal[[]model.BackupSoftwareEntry]
	query    *ui.Signal[string]
	subdirF  *ui.Signal[string]
	archF    *ui.Signal[string]
	page     *ui.Signal[int]
	chosen   *ui.Set[int64]
	pageSize *ui.Signal[int]
	tableH   *ui.Signal[float64]
	errMsg   *ui.Signal[string]
}

func newBackupPage(a *app) *backupPage {
	return &backupPage{
		a: a, items: newSliceSignal[model.BackupSoftwareEntry](),
		query: ui.NewSignal(""), subdirF: ui.NewSignal("全部"), archF: ui.NewSignal("全部"),
		page: ui.NewSignal(0), chosen: ui.NewSet[int64](), pageSize: ui.NewSignal(50), tableH: ui.NewSignal(0.0),
		errMsg: ui.NewSignal(""),
	}
}

func (p *backupPage) reload() {
	p.pageSize.Set(p.a.listPageSize("list_page_size_backup", 50, p.tableH.Peek(), 34))
	items, err := service.ListBackupSoftware(p.a.st)
	if err != nil {
		p.errMsg.Set("加载备份列表失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
	if p.page.Get() >= pageTotal(len(p.filtered()), p.pageSize.Get()) {
		p.page.Set(0)
	}
}

func (p *backupPage) subdirOptions() []string {
	seen := map[string]bool{"": true}
	out := []string{"全部"}
	for _, it := range p.items.Get() {
		sub := ""
		if it.Subdirectory != nil {
			sub = *it.Subdirectory
		}
		if !seen[sub] {
			seen[sub] = true
			out = append(out, sub)
		}
	}
	return out
}

func (p *backupPage) archOptions() []string {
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

func (p *backupPage) filtered() []model.BackupSoftwareEntry {
	all := p.items.Get()
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	sf, af := p.subdirF.Get(), p.archF.Get()
	out := make([]model.BackupSoftwareEntry, 0, len(all))
	for _, it := range all {
		if af != "全部" && it.Arch != af {
			continue
		}
		sub := ""
		if it.Subdirectory != nil {
			sub = *it.Subdirectory
		}
		if sf != "全部" && sub != sf {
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

func (p *backupPage) pageItems() []model.BackupSoftwareEntry {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *backupPage) selectedEntries() []model.BackupSoftwareEntry {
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
	out := []model.BackupSoftwareEntry{}
	for _, it := range p.items.Peek() {
		if want[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

func (p *backupPage) render() {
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

func backupColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 48, Fixed: true, Align: s.Center},
		{ID: "idx", Title: "序号", Width: 64, Fixed: true, Align: s.Center},
		{ID: "pkgname", Title: "软件包", MinWidth: 160},
		{ID: "epoch", Title: "Epoch", MinWidth: 70},
		{ID: "version", Title: "版本", MinWidth: 110},
		{ID: "pkgrel", Title: "PkgRel", MinWidth: 76},
		{ID: "arch", Title: "架构", MinWidth: 80},
		{ID: "subdir", Title: "子目录", MinWidth: 120},
		{ID: "actions", Title: "操作", Width: 112, Fixed: true},
	}
}

func (p *backupPage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	tbl := ui.Table(items, func(it model.BackupSoftwareEntry) int64 { return it.ID }, backupColumns(), func(it model.BackupSoftwareEntry, col int) {
		rowIdx := rowIndexOf(items.Get(), func(x model.BackupSoftwareEntry) int64 { return x.ID }, it.ID)
		stripeCell(rowIdx, func() {
			switch col {
			case 0:
				selectMark(func() bool { return p.chosen.Has(it.ID) })
			case 1:
				ui.Text(rowNumberText(items.Get(), func(x model.BackupSoftwareEntry) int64 { return x.ID },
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
				ui.Text(optStr(it.Subdirectory)).Style(s.Of(s.NoWrap(true)))
			case 8:
				p.renderRowActions(it)
			}

		})
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.BackupSoftwareEntry) string { return it.Filename }).
		HeaderCell(centerTableHeader).Label("备份列表").Style(sTable)
	bindAutoPageSize(p.a, tbl, "list_page_size_backup", 50, 34, p.tableH, p.pageSize, p.page, func() int { return len(p.filtered()) })
}

func (p *backupPage) renderFooter() {
	pagerFooter(p.a, p.page,
		func() int { return len(p.filtered()) },
		func() int { return p.chosen.Len() },
		func() int { return len(p.pageItems()) },
		func() int { return p.pageSize.Get() })
}
