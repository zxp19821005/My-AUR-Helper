// ui_row_actions.go 提供表格行号、时间格式与紧凑行操作按钮等辅助。
package main

import (
	"fmt"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sRowActions 是行操作单元格的横向按钮组样式。
var sRowActions = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))

// rowActionBtn 创建表格行内图标操作按钮（始终仅图标，带 Label/Tooltip 可访问名）。
func rowActionBtn[I ui.SVGValue](icon I, label string, disabled func() bool, on func()) ui.Element {
	el := ui.Button("").Label(label).Tooltip(label).OnClick(on).
		Style(s.Of(s.Width(24), s.Height(24), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(5), s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))))
	if disabled != nil {
		el.Disabled(disabled)
	}
	el.Children(func() {
		buttonIcon(icon, label)
	})
	return el
}

// rowNumberText 计算当前页某行的序号（从 1 开始，含分页偏移）。
func rowNumberText[T any, K comparable](items []T, key func(T) K, target K, page, size int) string {
	for i, it := range items {
		if key(it) == target {
			return fmt.Sprintf("%d", page*size+i+1)
		}
	}
	return ""
}

// formatDateUnix 将可空 Unix 秒时间戳格式化为定长 YYYY-MM-DD，空值返回 "-"。
func formatDateUnix(p *int64) string {
	if p == nil {
		return "-"
	}
	return time.Unix(*p, 0).Format("2006-01-02")
}

// epochText 将 Epoch 数值格式化为文本，0 显示为 "-"。
func epochText(epoch int64) string {
	if epoch == 0 {
		return "-"
	}
	return fmt.Sprintf("%d", epoch)
}

// truncateRunes 按字符数截断文本并追加省略号，避免过宽。
func truncateRunes(sv string, max int) string {
	if utf8.RuneCountInString(sv) <= max {
		return sv
	}
	r := []rune(sv)
	return string(r[:max]) + "…"
}

// centerTableHeader 让所有列表的表头内容居中显示（数据单元格保持原有对齐）。
func centerTableHeader(cell ui.Element, _ int) {
	cell.Style(s.Of(s.Justify(s.Center)))
}

// selectMark 渲染表格行首的复选框标记，字号与正文相当避免显示过小。
func selectMark(chosen func() bool) ui.Element {
	return ui.Text(func() string {
		if chosen() {
			return "☑"
		}
		return "☐"
	}).Style(s.Of(s.FontSize(16), s.NoWrap(true)))
}
