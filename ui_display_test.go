// ui_display_test.go 验证显示设置（按钮仅图标/仅文字/图标和文字）、图标加载与配置目录。
package main

import (
	"bytes"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestButtonDisplayModes 验证按钮文字随显示模式实时显隐，且不产生响应式写入违规。
func TestButtonDisplayModes(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if !tt.HasText("刷新") {
		t.Fatalf("默认图标和文字模式应显示按钮文字: %v", tt.Texts())
	}
	// 纯函数判定与信号驱动：图标模式只渲染图标，文字模式只渲染文字。
	if showButtonText(buttonModeIcon) || !showButtonIcon(buttonModeIcon) {
		t.Fatal("仅图标模式的显隐判定有误")
	}
	if showButtonIcon(buttonModeText) || !showButtonText(buttonModeText) {
		t.Fatal("仅文字模式的显隐判定有误")
	}
	if !showButtonIcon(buttonModeBoth) || !showButtonText(buttonModeBoth) {
		t.Fatal("图标和文字模式的显隐判定有误")
	}
	a.btnMode.Set(buttonModeIcon)
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("仅图标模式仍应可通过可访问名称点击: %v", err)
	}
	a.btnMode.Set(buttonModeText)
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("仅文字模式应可点击按钮: %v", err)
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Fatalf("切换按钮显示模式存在响应式写入违规: %v", w)
	}
}

// TestDisplaySettingSaveAndReset 验证显示设置分类可见、保存写库并立即生效、重置回退。
func TestDisplaySettingSaveAndReset(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	a.router.Push("/settings")
	tt.Frame()
	if err := tt.Click("显示设置"); err != nil {
		t.Fatalf("点击显示设置标签失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("按钮显示方式") {
		t.Fatalf("显示设置未展示按钮显示方式: %v", tt.Texts())
	}
	a.setP.draft(buttonModeSettingKey).Set(buttonModeIcon)
	a.setP.saveCategory("display")
	tt.Frame()
	if a.btnMode.Peek() != buttonModeIcon {
		t.Fatalf("保存后按钮模式未生效: %q", a.btnMode.Peek())
	}
	got, err := st.GetSetting(buttonModeSettingKey)
	if err != nil || got == nil {
		t.Fatalf("读取持久化显示设置失败: %v %v", got, err)
	}
	if got.Value != buttonModeIcon || got.Category != "display" {
		t.Fatalf("持久化显示设置不符: %+v", got)
	}
	a.setP.draft(buttonModeSettingKey).Set(buttonModeText)
	a.setP.resetCategory("display")
	if a.setP.draft(buttonModeSettingKey).Peek() != buttonModeIcon {
		t.Fatalf("重置应回退到上次保存值: %q", a.setP.draft(buttonModeSettingKey).Peek())
	}
}

// TestConfigRootUsesMyAurHelper 验证配置根目录为 $XDG_CONFIG_HOME/my_aur_helper。
func TestConfigRootUsesMyAurHelper(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	want := filepath.Join(tmp, "my_aur_helper")
	if got := configRoot(); got != want {
		t.Fatalf("配置根目录不符: got %q want %q", got, want)
	}
}

// TestMigrateLegacyPaths 验证旧配置目录的日志/缓存路径设置会迁移到新目录。
func TestMigrateLegacyPaths(t *testing.T) {
	_, st := newTestApp(t)
	oldLog := "~/.config/com.zxp19821005.aur-helper/logs"
	if err := st.SetSetting("log_dir", oldLog); err != nil {
		t.Fatal(err)
	}
	migrateLegacyPaths(st)
	got, ok := st.GetSettingValue("log_dir")
	if !ok || got != "~/.config/my_aur_helper/logs" {
		t.Fatalf("日志目录未迁移: %q", got)
	}
}

// TestWindowIconPNGResized 验证窗口图标缩为 128×128 的合法 PNG。
func TestWindowIconPNGResized(t *testing.T) {
	data := windowIconPNG()
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("窗口图标不是合法 PNG: %v", err)
	}
	if cfg.Width != 128 || cfg.Height != 128 {
		t.Fatalf("窗口图标尺寸不符: %dx%d", cfg.Width, cfg.Height)
	}
}

// TestThemeCategoryAndPersistence 验证设置页「主题」分类列出多个主题，点击即时应用并写库，
// 且状态栏不再有旧的主题切换按钮。
func TestThemeCategoryAndPersistence(t *testing.T) {
	a, st := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 950)
	tt.Frame()
	if tt.HasText("浅色主题") || tt.HasText("深色主题") {
		t.Fatalf("状态栏不应再包含主题切换按钮: %v", tt.Texts())
	}
	a.router.Push("/settings")
	tt.Frame()
	if err := tt.Click("主题"); err != nil {
		t.Fatalf("点击主题标签失败: %v", err)
	}
	tt.Frame()
	for _, name := range []string{"跟随系统", "深色主题", "浅色主题", "One Dark", "Nord", "Dracula", "Gruvbox", "Catppuccin"} {
		if !tt.HasText(name) {
			t.Fatalf("主题设置缺少选项 %q: %v", name, tt.Texts())
		}
	}
	if err := tt.Click("Nord"); err != nil {
		t.Fatalf("点击 Nord 主题失败: %v", err)
	}
	tt.Frame()
	if a.theme.Peek() != themeNord {
		t.Fatalf("切换主题后信号未更新: %q", a.theme.Peek())
	}
	got, err := st.GetSetting(themeSettingKey)
	if err != nil || got == nil || got.Value != themeNord || got.Category != "theme" {
		t.Fatalf("主题设置未持久化: %+v %v", got, err)
	}
	// 纯函数校验主题键归一化与名称。
	if normalizeThemeKey("unknown") != themeDark || themeOptionName(themeOneDark) != "One Dark" {
		t.Fatal("主题键归一化或名称映射有误")
	}
}
