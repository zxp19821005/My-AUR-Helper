// view_backup.go 实现备份管理页：列表/子目录与架构筛选/分页/多选、扫描目录、清空记录、
// 去重、删除与批量安装（免密 sudoers 检测）。
package main

import (
	"fmt"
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
	errMsg   *ui.Signal[string]
}

func newBackupPage(a *app) *backupPage {
	return &backupPage{
		a: a, items: newSliceSignal[model.BackupSoftwareEntry](),
		query: ui.NewSignal(""), subdirF: ui.NewSignal("全部"), archF: ui.NewSignal("全部"),
		page: ui.NewSignal(0), chosen: ui.NewSet[int64](), pageSize: ui.NewSignal(50),
		errMsg: ui.NewSignal(""),
	}
}

func (p *backupPage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_backup", 50))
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
			pageHeader(ic.Backup, "备份管理", "本地备份的 pacman 包记录、目录扫描、去重与安装", nil)
			p.renderToolbar()
			p.renderTable()
			p.renderFooter()
		})
	})
}

func backupColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pick", Title: "", Width: 40, Fixed: true},
		{ID: "filename", Title: "文件名", MinWidth: 280},
		{ID: "pkgname", Title: "包名", Width: 180},
		{ID: "version", Title: "版本", Width: 130},
		{ID: "arch", Title: "架构", Width: 80},
		{ID: "subdir", Title: "子目录", Width: 120},
		{ID: "path", Title: "完整路径", MinWidth: 240},
	}
}

func (p *backupPage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	ui.Table(items, func(it model.BackupSoftwareEntry) int64 { return it.ID }, backupColumns(), func(it model.BackupSoftwareEntry, col int) {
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
			ui.Text(optStr(it.Subdirectory))
		case 6:
			ui.Text(it.FullPath).Style(s.Of(s.NoWrap(true)))
		}
	}).SelectMany(p.chosen).Toggles().RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.BackupSoftwareEntry) string { return it.Filename }).
		Label("备份列表").Style(sTable)
}

func (p *backupPage) renderFooter() {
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
