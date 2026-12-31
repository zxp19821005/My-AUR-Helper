// view_settings_parts.go 实现设置页的子区块：显示设置、令牌字段与内存缓存状态卡片。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// renderDisplaySettings 渲染显示设置：按钮显示方式（仅图标 / 仅文字 / 图标和文字）。
func (p *settingsPage) renderDisplaySettings() {
	ui.Form(func() {
		ui.Field("按钮显示方式", func() {
			ui.SelectNamed(p.draft(buttonModeSettingKey), buttonModeOptions, buttonModeName).
				Style(s.Of(s.Width(240)))
		}).Description("控制工具栏与操作按钮的显示样式：仅显示图标、仅显示文字，或图标和文字同时显示")
	})
	ui.Row().Style(sRow).Children(func() {
		ui.Text("当前选择预览：").Style(sMuted)
		ui.Show(func() bool {
			return showButtonIcon(normalizeButtonMode(p.draft(buttonModeSettingKey).Get()))
		}, func() {
			ui.Icon(ic.Check).Style(s.Of(s.Width(16), s.Height(16)))
		})
		ui.Show(func() bool {
			return showButtonText(normalizeButtonMode(p.draft(buttonModeSettingKey).Get()))
		}, func() {
			ui.Text("示例按钮").Style(s.Of(s.FontSize(12)))
		})
	})
}

// renderThemeSettings 渲染主题设置：多张主题卡片（跟随系统/深色/浅色及常见配色预设），
// 点击即应用并写入数据库。
func (p *settingsPage) renderThemeSettings() {
	ui.Column().Style(s.Of(s.Gap(8), s.Width(s.Fill))).Children(func() {
		ui.Text("界面主题").Style(sSubTitle)
		ui.Text("选择后立即生效并保存：跟随系统外观，或使用内置配色（One Dark / Nord / Dracula / Gruvbox / Catppuccin）。").Style(sMuted)
		opts := themeOptions
		for i := 0; i < len(opts); i += 4 {
			end := i + 4
			if end > len(opts) {
				end = len(opts)
			}
			row := opts[i:end]
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill))).Children(func() {
				for _, opt := range row {
					opt := opt
					themeCard(p, opt)
				}
			})
		}
	})
}

// themeCard 渲染单张主题卡片；选中态使用主按钮高亮，点击立即应用并持久化。
func themeCard(p *settingsPage, opt themeOption) {
	ui.Dynamic(func() {
		selected := normalizeThemeKey(p.draft(themeSettingKey).Get()) == opt.key
		b := ui.Button("").Label(opt.label).Tooltip("切换到 " + opt.label)
		b.Style(s.Of(
			s.Grow(1), s.Padding(8, 10), s.Background(s.Transparent), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover))))
		if selected {
			b.Style(s.Of(s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent)))
		}
		b.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center))).Children(func() {
				swatches := themeSwatches(opt)
				for _, c := range swatches {
					ui.Column().Style(s.Of(s.Width(12), s.Height(12), s.Radius(3), s.Background(c),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {})
				}
				ui.Text(opt.label).Style(s.Of(s.FontSize(12), s.NoWrap(true)))
				if selected {
					ui.Icon(ic.Check).Style(s.Of(s.Width(14), s.Height(14)))
				}
			})
		})
		b.OnClick(func() {
			if err := p.a.setSvc.SetSettingWithMeta(themeSettingKey, opt.key,
				"界面主题（system/dark/light/one_dark/nord/dracula/gruvbox/catppuccin）", "theme"); err != nil {
				p.msg.Set("保存主题失败: " + err.Error())
				return
			}
			p.draft(themeSettingKey).Set(opt.key)
			p.saved[themeSettingKey] = opt.key
			p.a.theme.Set(opt.key)
			applyTheme(ui.Current(), opt.key)
			p.msg.Set("主题已切换：" + opt.label)
		})
	})
}

// themeSwatches 返回主题卡片的预览色块（背景、表面、强调色）。
func themeSwatches(opt themeOption) []s.Color {
	if opt.key == themeSystem {
		return []s.Color{s.Hex("#f6f6fb"), s.Hex("#2e3440"), s.Hex("#6c63ff")}
	}
	c := opt.colors
	return []s.Color{s.Hex(c.bg), s.Hex(c.surface), s.Hex(c.accent)}
}

// saveThemeSettings 持久化当前草稿选中的主题并应用到窗口（卡片点击时已即时保存）。
func (p *settingsPage) saveThemeSettings() {
	val := normalizeThemeKey(p.draft(themeSettingKey).Peek())
	if err := p.a.setSvc.SetSettingWithMeta(themeSettingKey, val,
		"界面主题（system/dark/light/one_dark/nord/dracula/gruvbox/catppuccin）", "theme"); err != nil {
		p.msg.Set("保存主题失败: " + err.Error())
		return
	}
	p.saved[themeSettingKey] = val
	p.a.theme.Set(val)
	applyTheme(ui.Current(), val)
	p.msg.Set("主题已保存：" + themeOptionName(val))
}

// settingLabel 返回字段显示名（优先使用库内描述）。
func settingLabel(st model.Setting) string {
	if st.Description != nil && strings.TrimSpace(*st.Description) != "" {
		return *st.Description
	}
	return st.Key
}

func (p *settingsPage) renderTokenField(st model.Setting) {
	ui.Field(settingLabel(st), func() {
		ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
			ui.Text(func() string {
				status := "未配置"
				for _, it := range p.items.Get() {
					if it.Key == st.Key && strings.TrimSpace(it.Value) != "" {
						status = "已配置"
					}
				}
				return "状态: " + status + "（" + st.Key + "）"
			}).Style(sMuted)
			ui.Row().Style(sRow).Children(func() {
				ui.TextInput(p.draft(st.Key)).Password(true).Style(s.Of(s.Width(360)))
				btn(p.a, ic.Delete, "清除令牌").OnClick(func() {
					if err := p.a.setSvc.SetSetting(st.Key, ""); err != nil {
						p.msg.Set("清除失败: " + err.Error())
						return
					}
					p.reload()
					p.msg.Set(st.Key + " 已清除")
				})
			})
		})
	}).Description(st.Key)
}

func (p *settingsPage) renderMemoryCache() {
	if p.a.cacheMgr == nil {
		ui.Text("内存缓存未启用（无管理器）").Style(sMuted)
		return
	}
	stats := p.a.mem.Stats()
	ui.Column().Style(sCard).Children(func() {
		ui.Text("内存缓存状态").Style(sSubTitle)
		ui.Text(fmt.Sprintf("启用: %v · 条目上限: %d · TTL: %d 秒 · 写盘周期: %d 秒",
			stats.Enabled, stats.MaxEntries, stats.TTLSecs, stats.WriteIntervalSecs)).Style(sMuted)
		ui.Text(fmt.Sprintf("缓存目录: %s · 当前条目: %d", stats.CacheDir, stats.TotalEntries)).Style(sMuted)
		ui.Row().Style(sRow).Children(func() {
			btn(p.a, ic.Save, "立即写盘").OnClick(func() {
				n, err := p.a.mem.Flush()
				if err != nil {
					p.msg.Set("写盘失败: " + err.Error())
					return
				}
				p.msg.Set(fmt.Sprintf("已写盘 %d 个域", n))
			})
			btn(p.a, ic.ClearTable, "清空缓存").OnClick(func() {
				p.a.confirm("清空内存缓存", "确定清空全部内存缓存域？", func() {
					if err := p.a.mem.Clear(); err != nil {
						p.msg.Set("清空失败: " + err.Error())
						return
					}
					p.msg.Set("内存缓存已清空")
				})
			})
		})
	})
}

// pageSizeOptions 是列表分页设置的可选值；auto 表示按窗口高度自适应。
var pageSizeOptions = []string{"auto", "10", "20", "30", "50", "100", "200"}

// normalizePageSizeSetting 将自动相关的写法统一为 auto。
func normalizePageSizeSetting(v string) string {
	t := strings.TrimSpace(v)
	if t == "" || strings.EqualFold(t, "auto") || t == "自动" || t == "0" {
		return "auto"
	}
	return t
}

// pageSizeOptionName 返回列表分页设置项的界面名称。
func pageSizeOptionName(v string) string {
	if normalizePageSizeSetting(v) == "auto" {
		return "自动（按窗口高度）"
	}
	return strings.TrimSpace(v) + " 条/页"
}

// renderListSettings 渲染列表分页设置：每页条数支持「自动」或固定数值。
func (p *settingsPage) renderListSettings() {
	ui.Form(func() {
		for _, st := range p.categoryItems("list") {
			setting := st
			ui.Field(settingLabel(setting), func() {
				sig := p.draft(setting.Key)
				cur := normalizePageSizeSetting(sig.Peek())
				opts := make([]string, 0, len(pageSizeOptions)+1)
				if cur != "" {
					opts = append(opts, cur)
				}
				for _, o := range pageSizeOptions {
					if o != cur {
						opts = append(opts, o)
					}
				}
				ui.SelectNamed(sig, opts, pageSizeOptionName).Style(s.Of(s.Width(220), s.MinWidth(220)))
			}).Description(setting.Key + "（auto=自动按窗口高度）")
		}
	})
}
