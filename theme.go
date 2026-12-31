// theme.go 定义 My-AUR-Helper 的明暗主题（沿用旧版靛蓝强调色 #6c63ff 与更柔和的层次）。
package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appDarkTheme 返回深色主题。
func appDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#14141a")
	t.Surface = style.Hex("#1e1e27")
	t.SurfaceHover = style.Hex("#272733")
	t.SurfacePressed = style.Hex("#313142")
	t.Border = style.Hex("#343443")
	t.Text = style.Hex("#f1f1f6")
	t.TextMuted = style.Hex("#9c9cb2")
	t.Accent = style.Hex("#6c63ff")
	t.AccentHover = style.Hex("#8179ff")
	t.AccentPressed = style.Hex("#5a52e0")
	t.AccentText = style.Hex("#ffffff")
	t.Selection = style.RGBA(108, 99, 255, 0.42)
	t.Focus = style.RGBA(129, 121, 255, 0.65)
	t.Radius = 8
	return t
}

// appLightTheme 返回浅色主题。
func appLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#f6f6fb")
	t.Surface = style.Hex("#ffffff")
	t.SurfaceHover = style.Hex("#f0f0f7")
	t.SurfacePressed = style.Hex("#e3e3ee")
	t.Border = style.Hex("#dcdce8")
	t.Text = style.Hex("#191923")
	t.TextMuted = style.Hex("#6d6d86")
	t.Accent = style.Hex("#6c63ff")
	t.AccentHover = style.Hex("#5a52e0")
	t.AccentPressed = style.Hex("#4a42c4")
	t.AccentText = style.Hex("#ffffff")
	t.Selection = style.RGBA(108, 99, 255, 0.22)
	t.Focus = style.RGBA(108, 99, 255, 0.5)
	t.Radius = 8
	return t
}

// themeFor 按明暗标记返回对应主题。
func themeFor(dark bool) *ui.Theme {
	if dark {
		return appDarkTheme()
	}
	return appLightTheme()
}
