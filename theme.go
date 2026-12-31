// theme.go 定义 My-AUR-Helper 的主题选项与内置配色预设（深色/浅色/One Dark/Nord/Dracula/Gruvbox/Catppuccin）。
package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// themeSettingKey 是设置在 settings 表中的键名。
	themeSettingKey = "display_theme"

	themeSystem     = "system"
	themeDark       = "dark"
	themeLight      = "light"
	themeOneDark    = "one_dark"
	themeNord       = "nord"
	themeDracula    = "dracula"
	themeGruvbox    = "gruvbox"
	themeCatppuccin = "catppuccin"
)

// themeColors 描述一套主题的关键颜色（十六进制字符串）。
type themeColors struct {
	bg, surface, hover, pressed, border string
	text, muted                         string
	accent, accentHover, accentPressed  string
	accentText                          string
	danger, warning, success            string
}

// themeOption 是「主题」设置页中的一个可选主题。
type themeOption struct {
	key, label string
	colors     themeColors // 用于设置页色块预览；跟随系统不单独展示
	dark       bool
}

var themeOptions = []themeOption{
	{key: themeSystem, label: "跟随系统", dark: true},
	{key: themeDark, label: "深色主题", dark: true, colors: themeColors{
		bg: "#14141a", surface: "#1e1e27", hover: "#272733", pressed: "#313142", border: "#343443",
		text: "#f1f1f6", muted: "#9c9cb2", accent: "#6c63ff", accentHover: "#8179ff", accentPressed: "#5a52e0",
		accentText: "#ffffff", danger: "#f87171", warning: "#fbbf24", success: "#4ade80",
	}},
	{key: themeLight, label: "浅色主题", dark: false, colors: themeColors{
		bg: "#f6f6fb", surface: "#ffffff", hover: "#f0f0f7", pressed: "#e3e3ee", border: "#dcdce8",
		text: "#191923", muted: "#6d6d86", accent: "#6c63ff", accentHover: "#5a52e0", accentPressed: "#4a42c4",
		accentText: "#ffffff", danger: "#dc2626", warning: "#d97706", success: "#16a34a",
	}},
	{key: themeOneDark, label: "One Dark", dark: true, colors: themeColors{
		bg: "#282c34", surface: "#2c313a", hover: "#353b45", pressed: "#3e4451", border: "#3e4451",
		text: "#abb2bf", muted: "#7f848e", accent: "#61afef", accentHover: "#74b9f5", accentPressed: "#4d9fdc",
		accentText: "#1e2227", danger: "#e06c75", warning: "#e5c07b", success: "#98c379",
	}},
	{key: themeNord, label: "Nord", dark: true, colors: themeColors{
		bg: "#2e3440", surface: "#3b4252", hover: "#434c5e", pressed: "#4c566a", border: "#4c566a",
		text: "#eceff4", muted: "#a3abb8", accent: "#88c0d0", accentHover: "#9ad0de", accentPressed: "#81a1c1",
		accentText: "#2e3440", danger: "#bf616a", warning: "#ebcb8b", success: "#a3be8c",
	}},
	{key: themeDracula, label: "Dracula", dark: true, colors: themeColors{
		bg: "#282a36", surface: "#343746", hover: "#424558", pressed: "#4d5066", border: "#44475a",
		text: "#f8f8f2", muted: "#8892b0", accent: "#bd93f9", accentHover: "#caa9fa", accentPressed: "#a87ff0",
		accentText: "#282a36", danger: "#ff5555", warning: "#f1fa8c", success: "#50fa7b",
	}},
	{key: themeGruvbox, label: "Gruvbox", dark: true, colors: themeColors{
		bg: "#282828", surface: "#32302f", hover: "#3c3836", pressed: "#504945", border: "#504945",
		text: "#ebdbb2", muted: "#a89984", accent: "#fabd2f", accentHover: "#ffd165", accentPressed: "#d79921",
		accentText: "#282828", danger: "#fb4934", warning: "#fe8019", success: "#b8bb26",
	}},
	{key: themeCatppuccin, label: "Catppuccin", dark: true, colors: themeColors{
		bg: "#1e1e2e", surface: "#181825", hover: "#313244", pressed: "#45475a", border: "#313244",
		text: "#cdd6f4", muted: "#a6adc8", accent: "#cba6f7", accentHover: "#d8b9ff", accentPressed: "#b48ae8",
		accentText: "#1e1e2e", danger: "#f38ba8", warning: "#f9e2af", success: "#a6e3a1",
	}},
}

// buildTheme 由颜色表与明暗基座构造 MyGo 主题。
func buildTheme(dark bool, c themeColors) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Dark = dark
	t.Background = style.Hex(c.bg)
	t.Surface = style.Hex(c.surface)
	t.SurfaceHover = style.Hex(c.hover)
	t.SurfacePressed = style.Hex(c.pressed)
	t.Border = style.Hex(c.border)
	t.Text = style.Hex(c.text)
	t.TextMuted = style.Hex(c.muted)
	t.Accent = style.Hex(c.accent)
	t.AccentHover = style.Hex(c.accentHover)
	t.AccentPressed = style.Hex(c.accentPressed)
	t.AccentText = style.Hex(c.accentText)
	t.Danger = style.Hex(c.danger)
	t.Warning = style.Hex(c.warning)
	t.Success = style.Hex(c.success)
	t.Radius = 8
	return t
}

// applyTheme 将指定主题键应用到当前窗口；无色表的 system 使用自定义明暗配对跟随桌面。
func applyTheme(c *ui.Context, key string) {
	key = normalizeThemeKey(key)
	if key == themeSystem {
		c.SetThemes(presetTheme(themeLight), presetTheme(themeDark))
		return
	}
	c.SetTheme(presetTheme(key))
}

// presetTheme 返回主题键对应的具体主题（system 回退为深色）。
func presetTheme(key string) *ui.Theme {
	if key == themeSystem {
		key = themeDark
	}
	for _, opt := range themeOptions {
		if opt.key == key && opt.colors.bg != "" {
			return buildTheme(opt.dark, opt.colors)
		}
	}
	return darkFallbackTheme()
}

// darkFallbackTheme 返回默认的靛蓝深色主题（兼容旧版自定义配色）。
func darkFallbackTheme() *ui.Theme {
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

// normalizeThemeKey 将未知/空主题键归一化为默认的深色主题。
func normalizeThemeKey(v string) string {
	for _, opt := range themeOptions {
		if opt.key == v {
			return opt.key
		}
	}
	return themeDark
}

// themeOptionName 返回主题键的界面名称。
func themeOptionName(key string) string {
	key = normalizeThemeKey(key)
	for _, opt := range themeOptions {
		if opt.key == key {
			return opt.label
		}
	}
	return key
}

// loadThemeSetting 从数据库读取主题设置。
func loadThemeSetting(st interface {
	GetSettingValue(key string) (string, bool)
}) string {
	if v, ok := st.GetSettingValue(themeSettingKey); ok {
		return normalizeThemeKey(v)
	}
	return themeDark
}
