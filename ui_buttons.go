// ui_buttons.go 提供统一的图标/文字按钮工厂与「显示设置」中的按钮显示模式：
// icon=仅图标、text=仅文字、both=图标和文字。模式信号变化时按钮内容实时显隐。
package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	buttonModeIcon = "icon"
	buttonModeText = "text"
	buttonModeBoth = "both"

	// buttonModeSettingKey 是设置在 settings 表中的键名。
	buttonModeSettingKey = "display_button_mode"
)

var buttonModeOptions = []string{buttonModeIcon, buttonModeText, buttonModeBoth}

// buttonModeName 返回按钮显示模式的界面名称。
func buttonModeName(v string) string {
	switch v {
	case buttonModeIcon:
		return "仅显示图标"
	case buttonModeText:
		return "仅显示文字"
	default:
		return "图标和文字"
	}
}

// normalizeButtonMode 将未知/空值归一化为默认的图标和文字模式。
func normalizeButtonMode(v string) string {
	for _, opt := range buttonModeOptions {
		if v == opt {
			return opt
		}
	}
	return buttonModeBoth
}

// showButtonIcon 报告该显示模式下按钮是否渲染图标。
func showButtonIcon(mode string) bool { return mode != buttonModeText }

// showButtonText 报告该显示模式下按钮是否渲染文字。
func showButtonText(mode string) bool { return mode != buttonModeIcon }

// btn 创建普通按钮：图标与文字随 a.btnMode 信号动态显隐。
func btn[V ui.StringValue, I ui.SVGValue](a *app, icon I, label V) ui.Element {
	return makeButton(a, icon, label, false)
}

// primaryBtn 创建强调色主按钮（样式同 btn）。
func primaryBtn[V ui.StringValue, I ui.SVGValue](a *app, icon I, label V) ui.Element {
	return makeButton(a, icon, label, true)
}

// buttonIcon 生成按钮内的语义着色图标：14×14 与表格行操作图标保持一致。
func buttonIcon[I ui.SVGValue](icon I, label string) ui.Element {
	return ui.Icon(icon).Style(s.Of(s.Width(14), s.Height(14),
		s.TextColor(buttonIconColor(buttonIconToneFor(icon, label)))))
}

// makeButton 构造包含图标/文字子元素的按钮，Label/Tooltip 始终给出可访问名称。
// 仅图标模式下按钮收紧为 24×24 的紧凑样式，与操作列图标按钮一致。
func makeButton[V ui.StringValue, I ui.SVGValue](a *app, icon I, label V, primary bool) ui.Element {
	var el ui.Element
	if primary {
		el = ui.PrimaryButton("")
	} else {
		el = ui.Button("")
	}
	el.Label(label)
	el.Tooltip(label)
	// 所有按钮去掉默认的填充背景与边框，仅保留悬停/按下反馈；
	// 主按钮改用常规文字色，避免透明背景下对比度丢失。
	flat := []s.Attr{
		s.Background(s.Transparent), s.BorderWidth(0),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	}
	if primary {
		flat = append(flat, s.TextColor(s.Palette.Text))
	}
	el.Style(s.Of(flat...))
	iconLabel := stringValueText(label)
	el.Style(s.When(func() bool { return a.btnMode.Get() == buttonModeIcon }, s.Of(
		s.Width(24), s.Height(24), s.Padding(0), s.Gap(0))))
	el.Children(func() {
		ui.Show(func() bool { return showButtonIcon(a.btnMode.Get()) }, func() {
			buttonIcon(icon, iconLabel)
		})
		ui.Show(func() bool { return showButtonText(a.btnMode.Get()) }, func() {
			ui.Text(label).Style(s.Of(s.NoWrap(true)))
		})
	})
	return el
}

// loadButtonMode 从数据库读取按钮显示模式设置。
func loadButtonMode(st interface {
	GetSettingValue(key string) (string, bool)
}) string {
	if v, ok := st.GetSettingValue(buttonModeSettingKey); ok {
		return normalizeButtonMode(v)
	}
	return buttonModeBoth
}
