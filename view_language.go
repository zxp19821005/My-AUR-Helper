// view_language.go 实现编程语言管理页：列表搜索/分页、新增/编辑（名称+简称）与删除。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// languagePage 持有编程语言管理页状态。
type languagePage struct {
	a        *app
	items    *ui.Signal[[]model.EnumProgrammingLanguage]
	query    *ui.Signal[string]
	page     *ui.Signal[int]
	pageSize *ui.Signal[int]
	selected *ui.Signal[string]
	errMsg   *ui.Signal[string]

	editOpen  *ui.Signal[bool]
	editOrig  *ui.Signal[string]
	editName  *ui.Signal[string]
	editShort *ui.Signal[string]
	editErr   *ui.Signal[string]
}

func newLanguagePage(a *app) *languagePage {
	return &languagePage{
		a: a, items: newSliceSignal[model.EnumProgrammingLanguage](), query: ui.NewSignal(""),
		page: ui.NewSignal(0), pageSize: ui.NewSignal(50), selected: ui.NewSignal(""),
		errMsg: ui.NewSignal(""), editOpen: ui.NewSignal(false), editOrig: ui.NewSignal(""),
		editName: ui.NewSignal(""), editShort: ui.NewSignal(""), editErr: ui.NewSignal(""),
	}
}

func (p *languagePage) reload() {
	p.pageSize.Set(p.a.pageSize("list_page_size_language", 50))
	items, err := p.a.enums.GetLanguages()
	if err != nil {
		p.errMsg.Set("加载语言失败: " + err.Error())
		return
	}
	p.errMsg.Set("")
	p.items.Set(items)
}

func (p *languagePage) filtered() []model.EnumProgrammingLanguage {
	q := strings.ToLower(strings.TrimSpace(p.query.Get()))
	out := []model.EnumProgrammingLanguage{}
	for _, it := range p.items.Get() {
		if q == "" || strings.Contains(strings.ToLower(it.Name), q) ||
			strings.Contains(strings.ToLower(optStr(it.ShortName)), q) {
			out = append(out, it)
		}
	}
	return out
}

func (p *languagePage) pageItems() []model.EnumProgrammingLanguage {
	list := p.filtered()
	start, end := pageBounds(len(list), p.page.Get(), p.pageSize.Get())
	return list[start:end]
}

func (p *languagePage) findByName(name string) *model.EnumProgrammingLanguage {
	for _, it := range p.items.Peek() {
		if it.Name == name {
			v := it
			return &v
		}
	}
	return nil
}

func (p *languagePage) openEdit(lang *model.EnumProgrammingLanguage) {
	if lang == nil {
		p.editOrig.Set("")
		p.editName.Set("")
		p.editShort.Set("")
	} else {
		p.editOrig.Set(lang.Name)
		p.editName.Set(lang.Name)
		p.editShort.Set(optStrEmpty(lang.ShortName))
	}
	p.editErr.Set("")
	p.editOpen.Set(true)
}

func (p *languagePage) render() {
	ui.Dynamic(func() {
		_ = p.items.Get()
		ui.Column().Style(sPage).Children(func() {
			pageHeader(ic.Languages, "编程语言管理", "enum_programming_languages：语言名称与简称", nil)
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

func (p *languagePage) renderToolbar() {
	ui.Row().Style(sRowFill).Children(func() {
		primaryBtn(p.a, ic.Add, "新增").OnClick(func() { p.openEdit(nil) })
		btn(p.a, ic.Edit, "编辑所选").Disabled(func() bool { return p.selected.Get() == "" }).OnClick(func() {
			p.openEdit(p.findByName(p.selected.Peek()))
		})
		btn(p.a, ic.Delete, "删除所选").Disabled(func() bool { return p.selected.Get() == "" }).OnClick(func() {
			name := p.selected.Peek()
			p.a.confirm("删除语言", fmt.Sprintf("确定删除编程语言 %s？", name), func() {
				if err := p.a.enums.DeleteLanguage(name); err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				p.selected.Set("")
				p.reload()
			})
		})
		btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		ui.Spacer()
		ui.SearchField(p.query).Placeholder("搜索名称 / 简称").Label("搜索语言").
			Style(s.Of(s.Width(240))).OnChange(func() { p.page.Set(0) })
	})
}

func languageColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "name", Title: "语言名称", MinWidth: 260, Sortable: true},
		{ID: "short", Title: "简称", Width: 160},
	}
}

func (p *languagePage) renderTable() {
	items := ui.NewMemoFunc(p.pageItems, nil)
	ui.Table(items, func(it model.EnumProgrammingLanguage) string { return it.Name }, languageColumns(), func(it model.EnumProgrammingLanguage, col int) {
		if col == 0 {
			ui.Text(it.Name)
		} else {
			ui.Text(optStr(it.ShortName))
		}
	}).Select(p.selected).RowHeight(34).Scrollbars(false).
		RowLabel(func(it model.EnumProgrammingLanguage) string { return it.Name }).
		Label("语言列表").Style(sTable)
}

func (p *languagePage) renderFooter() {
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
		ui.Text(fmt.Sprintf("共 %d 条 · 本页 %d 行 / 每页 %d 行",
			len(p.filtered()), len(p.pageItems()), p.pageSize.Get())).Style(sMuted)
	})
}

func (p *languagePage) renderEditDialog() {
	ui.Dialog(p.editOpen, func(panel ui.Element) {
		panel.Label("编辑编程语言")
		ui.Text(func() string {
			if p.editOrig.Get() == "" {
				return "新增编程语言"
			}
			return "编辑编程语言"
		}).Style(sTitle)
		ui.Form(func() {
			ui.Field("语言名称", func() {
				ui.TextInput(p.editName).Disabled(func() bool { return p.editOrig.Get() != "" })
			})
			ui.Field("简称", func() { ui.TextInput(p.editShort) })
		})
		ui.Show(func() bool { return p.editErr.Get() != "" }, func() {
			ui.Text(p.editErr).Style(sDanger)
		})
		ui.Row().Style(sRowEnd).Children(func() {
			btn(p.a, ic.Clear, "取消").OnClick(func() { p.editOpen.Set(false) })
			primaryBtn(p.a, ic.Save, "保存").OnClick(func() {
				name := strings.TrimSpace(p.editName.Peek())
				if name == "" {
					p.editErr.Set("语言名称不能为空")
					return
				}
				short := optionalString(p.editShort.Peek())
				orig := p.editOrig.Peek()
				if orig != "" && orig != name {
					// 名称不可直接改：删除旧名再创建
					if err := p.a.enums.DeleteLanguage(orig); err != nil {
						p.editErr.Set("重命名失败: " + err.Error())
						return
					}
				}
				if _, err := p.a.enums.UpsertLanguage(&model.EnumProgrammingLanguage{Name: name, ShortName: short}); err != nil {
					p.editErr.Set("保存失败: " + err.Error())
					return
				}
				p.editOpen.Set(false)
				p.reload()
			})
		})
	})
}
