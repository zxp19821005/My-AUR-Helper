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
