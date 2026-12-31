// ui_pager.go 提供统一的底部分页工具栏：居中分页控制 + 右侧统计信息。
package main

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pagerFooter 渲染居中的分页控件（首页/上一页/页码输入/下一页/尾页）与右侧统计信息。
// selected 为 nil 时已选择数显示为 0。
func pagerFooter(a *app, page *ui.Signal[int], total, selected, shown, size func() int) {
	jump := ui.NewSignal("")
	totalPages := func() int { return pageTotal(total(), size()) }
	goPage := func(n int) {
		last := pageTotal(total(), size()) - 1
		if n < 0 {
			n = 0
		}
		if n > last {
			n = last
		}
		page.Set(n)
		jump.Set("")
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(32))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal),
			s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
			btn(a, ic.PageFirst, "首页").Disabled(func() bool { return page.Get() <= 0 }).
				OnClick(func() { goPage(0) })
			btn(a, ic.PagePrev, "上一页").Disabled(func() bool { return page.Get() <= 0 }).
				OnClick(func() { goPage(page.Peek() - 1) })
			jumpIn := ui.TextInput(jump).Placeholder(func() string { return strconv.Itoa(page.Get() + 1) })
			jumpIn.Label("跳转页码")
			jumpIn.OnSubmit(func() {
				raw := strings.TrimSpace(jump.Peek())
				if raw == "" {
					return
				}
				n, err := strconv.Atoi(raw)
				if err != nil {
					jump.Set("")
					return
				}
				goPage(n - 1)
			})
			jumpIn.Style(s.Of(s.Width(68), s.MinWidth(68), s.Height(28), s.Padding(4, 6)))
			btn(a, ic.PageNext, "下一页").Disabled(func() bool {
				return page.Get()+1 >= totalPages()
			}).OnClick(func() { goPage(page.Peek() + 1) })
			btn(a, ic.PageLast, "尾页").Disabled(func() bool {
				return page.Get()+1 >= totalPages()
			}).OnClick(func() { goPage(totalPages() - 1) })
		})
		ui.Row().Style(s.Of(s.Position(s.Absolute), s.Right(2), s.Top(0), s.Height(s.Fill),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End))).Children(func() {
			ui.Text(func() string {
				sel := 0
				if selected != nil {
					sel = selected()
				}
				return fmt.Sprintf("共 %d 条，已选择 %d 条，本页 %d 条，共 %d 页",
					total(), sel, shown(), totalPages())
			}).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)))
		})
	})
}
