// view.go 构建 P0 的 MyGo 原生界面：搜索、分页、虚拟表格、多选、详情弹窗、
// 长任务进度与取消、主题切换、中文输入测试。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	rootStyle   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(10))
	titleStyle  = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	mutedStyle  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	tableStyle  = s.Of(s.Grow(1), s.Height(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	barStyle    = s.Of(s.Width(220), s.Height(8))
	footerStyle = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
)

// softwareColumns 定义表格列（ID 与排序比较器的列名一致）。
func softwareColumns() []ui.TableColumn {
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

// view 是窗口的视图函数，只在窗口打开时执行一次。
func (a *app) view() {
	filtered := ui.NewMemoFunc(func() []Software {
		return a.filteredSorted()
	}, nil)
	pageItems := ui.NewMemoFunc(func() []Software {
		return a.pageSlice(filtered.Get(), a.page.Get())
	}, nil)
	ui.Column().Style(rootStyle).Children(func() {
		a.viewHeader()
		a.viewToolbar()
		a.viewTable(pageItems)
		a.viewFooter(filtered)
		a.viewProgress()
		a.viewInputTest()
		a.viewDetailDialog()
	})
}

// viewHeader 顶部标题与统计信息。
func (a *app) viewHeader() {
	ui.Row().Style(footerStyle, s.Justify(s.SpaceBetween), s.Width(s.Fill)).Children(func() {
		ui.Text("My-AUR-Helper · MyGo POC").Style(titleStyle)
		ui.Text(func() string {
			if a.loadErr != nil {
				return "数据库加载失败"
			}
			return fmt.Sprintf("数据源: %s", a.dbPath)
		}).Style(mutedStyle, s.MaxWidth(520))
	})
	if a.loadErr != nil {
		ui.Text("加载失败: " + a.loadErr.Error()).Style(s.TextColor(s.Palette.Danger))
	}
}

// viewToolbar 搜索框、批量检查、主题切换与输入测试入口。
func (a *app) viewToolbar() {
	ui.Row().Style(footerStyle, s.Width(s.Fill)).Children(func() {
		ui.SearchField(a.query).Placeholder("搜索包名 / 版本 / 说明").Label("搜索软件").
			Style(s.Width(320)).OnChange(func() { a.page.Set(0) })

		ui.PrimaryButton(func() string {
			if n := a.chosen.Len(); n > 0 {
				return fmt.Sprintf("检查所选 (%d)", n)
			}
			return "检查全部筛选结果"
		}).Disabled(func() bool {
			return a.running.Get() || len(a.filteredSorted()) == 0
		}).OnClick(func() {
			a.startCheck(ui.Current(), a.targets())
		})

		ui.Button("取消").Disabled(func() bool { return !a.running.Get() }).OnClick(a.stopCheck)

		ui.Button(func() string {
			if a.dark.Get() {
				return "切换浅色"
			}
			return "切换深色"
		}).OnClick(func() {
			ctx := ui.Current()
			if a.dark.Peek() {
				a.dark.Set(false)
				ctx.SetTheme(ui.LightTheme())
			} else {
				a.dark.Set(true)
				ctx.SetTheme(ui.DarkTheme())
			}
		})

		ui.Text(func() string {
			return fmt.Sprintf("共 %d 条 · 已选 %d 条", len(a.filteredSorted()), a.chosen.Len())
		}).Style(mutedStyle)
	})
}

// targets 返回批量检查目标：有勾选则用所选包名，否则用当前筛选结果。
func (a *app) targets() []string {
	if a.chosen.PeekLen() > 0 {
		want := make(map[int64]bool)
		for _, id := range a.chosen.PeekKeys() {
			want[id] = true
		}
		var names []string
		for _, s := range a.items {
			if want[s.ID] {
				names = append(names, s.Pkgname)
			}
		}
		return names
	}
	list := a.filteredSorted()
	names := make([]string, 0, len(list))
	for _, s := range list {
		names = append(names, s.Pkgname)
	}
	return names
}

// viewTable 虚拟化表格：只构建可见行，支持多选（Ctrl/Shift/点击切换）与排序。
func (a *app) viewTable(pageItems *ui.Memo[[]Software]) {
	ui.Table(pageItems, func(sw Software) int64 { return sw.ID }, softwareColumns(), func(sw Software, col int) {
		switch col {
		case 0:
			ui.Text(func() string {
				if a.chosen.Has(sw.ID) {
					return "☑"
				}
				return "☐"
			})
		case 1:
			ui.Text(sw.Pkgname).Style(s.NoWrap(true))
		case 2:
			ui.Text(sw.AurVersion).Style(s.NoWrap(true))
		case 3:
			ui.Text(sw.UpstreamVersion).Style(s.NoWrap(true))
		case 4:
			ui.Text(packageTypeName(sw.PackageTypeID))
		case 5:
			ui.Text(checkerTypeName(sw.CheckerTypeID))
		case 6:
			ui.Text(func() string {
				if sw.Outdated {
					return "需更新"
				}
				return "最新"
			})
		}
	}).Sort(a.order).SelectMany(a.chosen).Toggles().RowHeight(34).
		OnActivate(func(sw Software) {
			v := sw
			a.detail.Set(&v)
		}).RowLabel(func(sw Software) string { return sw.Pkgname }).
		Label("软件列表").Style(tableStyle)
}

// viewFooter 分页控制与页码信息。
func (a *app) viewFooter(filtered *ui.Memo[[]Software]) {
	ui.Row().Style(footerStyle, s.Width(s.Fill)).Children(func() {
		ui.Button("上一页").Disabled(func() bool { return a.page.Get() <= 0 }).OnClick(func() {
			a.page.Update(func(p int) int {
				if p > 0 {
					return p - 1
				}
				return p
			})
		})
		ui.Text(func() string {
			total := len(filtered.Get())
			return fmt.Sprintf("第 %d / %d 页", a.page.Get()+1, a.pageCount(total))
		})
		ui.Button("下一页").Disabled(func() bool {
			total := len(filtered.Get())
			return a.page.Get()+1 >= a.pageCount(total)
		}).OnClick(func() {
			a.page.Update(func(p int) int { return p + 1 })
		})
		ui.Text(func() string {
			return fmt.Sprintf("本页 %d 行 / 每页 %d 行", len(a.pageSlice(filtered.Get(), a.page.Get())), a.pageSize)
		}).Style(mutedStyle)
	})
}

// viewProgress 长任务进度条与状态文本。
func (a *app) viewProgress() {
	ui.Row().Style(footerStyle, s.Width(s.Fill)).Children(func() {
		ui.ProgressBar(a.progress).Style(barStyle).Label("检查进度")
		ui.Text(a.taskText).Style(mutedStyle)
		ui.Show(a.running, func() {
			ui.Spinner().Style(s.Width(16), s.Height(16))
		})
	})
}

// viewInputTest 中文输入法验证区域。
func (a *app) viewInputTest() {
	ui.Row().Style(footerStyle, s.Width(s.Fill)).Children(func() {
		ui.Text("输入法测试:").Style(mutedStyle)
		ui.TextInput(a.inputTest).Placeholder("请用中文输入法输入内容").Label("中文输入测试").
			Style(s.Width(280))
		ui.Text(func() string { return "已输入: " + a.inputTest.Get() }).Style(mutedStyle)
	})
}

// viewDetailDialog 双击行或回车打开的软件详情弹窗。
func (a *app) viewDetailDialog() {
	ui.DialogFor(a.detail, func(sw *Software, panel ui.Element) {
		panel.Label("软件详情")
		ui.Text(sw.Pkgname).Style(s.FontSize(18), s.FontWeight(s.Bold))
		a.detailRow("AUR 版本", sw.AurVersion)
		a.detailRow("上游版本", sw.UpstreamVersion)
		a.detailRow("上游地址", orNone(sw.UpstreamURL))
		a.detailRow("包类型", packageTypeName(sw.PackageTypeID))
		a.detailRow("检查器", checkerTypeName(sw.CheckerTypeID))
		a.detailRow("版本正则", orNone(sw.Regex))
		a.detailRow("说明", orNone(strings.TrimSpace(sw.Pkgdesc)))
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.PrimaryButton("关闭").OnClick(func() { a.detail.Set(nil) })
		})
	})
}

// detailRow 渲染详情弹窗中的一行键值。
func (a *app) detailRow(label, value string) {
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Width(80), mutedStyle)
		ui.Text(value).Style(s.Grow(1))
	})
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
