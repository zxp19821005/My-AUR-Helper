// view_pkg_detail_dialog.go 实现软件详情弹窗：与旧版 SoftwareDetailModal 对齐，
// 标题居中显示包名 + 状态徽章，主体为信息表 → 状态行 → 分隔线 → AUR/上游双栏卡片，
// 底部为居中的图标工具栏（编辑 | 更新 AUR · 检查上游 | 删除）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// pkgDetailState 持有软件详情弹窗的打开状态与当前条目。
type pkgDetailState struct {
	a       *app
	open    *ui.Signal[bool]
	name    *ui.Signal[string]
	detail  *ui.Signal[*model.SoftwareDetail]
	entry   *ui.Signal[*model.SoftwareListEntry]
	langTxt *ui.Signal[string]
	prev    *ui.Signal[*string]
	next    *ui.Signal[*string]
}

func newPkgDetailState(a *app) *pkgDetailState {
	return &pkgDetailState{
		a: a, open: ui.NewSignal(false), name: ui.NewSignal(""),
		detail:  ui.NewSignal[*model.SoftwareDetail](nil),
		entry:   ui.NewSignal[*model.SoftwareListEntry](nil),
		langTxt: ui.NewSignal("—"),
		prev:    ui.NewSignal[*string](nil),
		next:    ui.NewSignal[*string](nil),
	}
}

// openDetail 载入指定软件包的详情并打开弹窗。
func (d *pkgDetailState) openDetail(pkgname string) {
	detail, err := d.a.sw.GetSoftwareDetail(pkgname)
	if err != nil {
		return
	}
	if detail == nil {
		return
	}
	entry, _ := d.a.sw.GetSoftwareListEntry(pkgname)
	d.name.Set(pkgname)
	d.detail.Set(detail)
	d.entry.Set(entry)
	d.langTxt.Set(softwareLanguageNames(d.a, detail.LanguageIDs))
	d.updateNeighbors(pkgname)
	d.open.Set(true)
}

// updateNeighbors 根据软件管理页当前筛选/搜索/排序结果计算上一个/下一个包名，
// 无筛选时使用默认全量列表，有筛选条件时使用筛选后的列表。
func (d *pkgDetailState) updateNeighbors(pkgname string) {
	prev, next := d.a.pkgP.neighborsOf(pkgname)
	d.prev.Set(prev)
	d.next.Set(next)
}

// reload 重新读取当前弹窗软件包的详情（任务完成或编辑保存后调用）。
func (d *pkgDetailState) reload() {
	name := d.name.Peek()
	if name == "" {
		return
	}
	detail, err := d.a.sw.GetSoftwareDetail(name)
	if err != nil || detail == nil {
		return
	}
	entry, _ := d.a.sw.GetSoftwareListEntry(name)
	d.detail.Set(detail)
	d.entry.Set(entry)
	d.langTxt.Set(softwareLanguageNames(d.a, detail.LanguageIDs))
	d.updateNeighbors(name)
}

// softwareLanguageNames 将语言 ID 列表转为逗号分隔名称。
func softwareLanguageNames(a *app, ids []int64) string {
	if len(ids) == 0 {
		return "—"
	}
	langs, err := a.enums.GetLanguages()
	if err != nil {
		return fmt.Sprintf("%v", ids)
	}
	byID := map[int64]string{}
	for _, l := range langs {
		byID[l.ID] = l.Name
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if name, ok := byID[id]; ok {
			out = append(out, name)
		} else {
			out = append(out, fmt.Sprintf("#%d", id))
		}
	}
	return strings.Join(out, ", ")
}

// detailTone 是详情状态胶囊的语义色调。
type detailTone int

const (
	detailToneSuccess detailTone = iota
	detailToneDanger
	detailToneInfo
	detailToneWarning
)

// detailPillColors 返回色调对应的文字色与底色。
func detailPillColors(tone detailTone) (fg, bg s.Color) {
	switch tone {
	case detailToneSuccess:
		return s.Palette.Success, s.RGBA(74, 222, 128, 0.14)
	case detailToneDanger:
		return s.Palette.Danger, s.RGBA(248, 113, 113, 0.14)
	case detailToneInfo:
		return s.Palette.Accent, s.RGBA(108, 99, 255, 0.16)
	default:
		return s.Palette.Warning, s.RGBA(251, 191, 36, 0.16)
	}
}

// detailPill 绘制圆角状态胶囊。
func detailPill(text string, tone detailTone) ui.Element {
	fg, bg := detailPillColors(tone)
	return ui.Box().Style(s.Of(s.Padding(2, 10), s.Radius(10), s.Background(bg))).Children(func() {
		ui.Text(text).Style(s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true)))
	})
}

// detailInfoRow 渲染信息表的一行：固定宽度的灰色标签 + 自适应宽度的值。
func detailInfoRow(label, value string) ui.Element {
	return ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8),
		s.Width(s.Fill), s.Padding(5, 0))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(120), s.NoShrink(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
		ui.Text(value).Style(s.Of(s.Grow(1), s.FontSize(14), s.TextColor(s.Palette.Text)))
	})
}

// detailURLRow 渲染上游地址行（与旧版一致仅在地址非空时显示）：
// 地址以链接呈现，点击后通过默认浏览器打开，同时仍支持在可选中容器中拖选复制。
func detailURLRow(label, url string) ui.Element {
	return ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8),
		s.Width(s.Fill), s.Padding(5, 0))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(120), s.NoShrink(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
		ui.RichText(func() {
			ui.Link(url, url).Style(s.Of(s.FontSize(14)))
		}).Style(s.Of(s.Grow(1), s.FontSize(14)))
	})
}

// detailStatusItem 渲染状态行中的一项：灰色标签 + 语义色胶囊。
func detailStatusItem(label, value string, tone detailTone) ui.Element {
	return ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center))).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		detailPill(value, tone)
	})
}

// detailSideCard 渲染双栏信息卡片（标题居中，无边框，与旧版 SoftwareSideCards 一致）。
func detailSideCard(title string, rows [][2]string) ui.Element {
	return ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.Center), s.Padding(0, 0, 4, 0))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
		})
		for _, kv := range rows {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8),
				s.Width(s.Fill), s.Padding(4, 0))).Children(func() {
				ui.Text(kv[0]).Style(s.Of(s.Width(96), s.NoShrink(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
				ui.Text(kv[1]).Style(s.Of(s.Grow(1), s.FontSize(14), s.TextColor(s.Palette.Text)))
			})
		}
	})
}

// formatDeps 解析 AUR 依赖 JSON 数组为逗号分隔文本，非 JSON 时原样返回。
func formatDeps(p *string) string {
	if p == nil {
		return "—"
	}
	raw := strings.TrimSpace(*p)
	if raw == "" {
		return "—"
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err == nil {
		if len(list) == 0 {
			return "—"
		}
		return strings.Join(list, ", ")
	}
	return raw
}

// render 构建详情弹窗（仅在打开期间显示）。
func (d *pkgDetailState) render() {
	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Label("软件详情")
		panel.Style(s.Of(s.Width(800), s.MaxWidth(800), s.Gap(8)))
		ui.Dynamic(func() {
			det := d.detail.Get()
			if det == nil {
				return
			}
			prev, next := d.prev.Get(), d.next.Get()
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill))).Children(func() {
				detailToolBtn(ic.ArrowLeft, "上一个", func() bool { return prev == nil }, func() {
					if p := d.prev.Peek(); p != nil {
						d.openDetail(*p)
					}
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8))).Children(func() {
					// 标题（居中包名，可选中复制）与状态徽章
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.Center))).Selectable().Children(func() {
						ui.Text(d.name.Get()).Style(s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text)))
					})
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.Center))).Selectable().Children(func() {
						if det.IsOutdated {
							detailPill("需更新", detailToneWarning)
						} else {
							detailPill("已最新", detailToneSuccess)
						}
					})
					// 可滚动主体（整块文本可拖选/双击/Ctrl+C 复制）
					ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(470), s.Padding(0, 4))).Scrollbars(false).Children(func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Selectable().Children(func() {
							// 信息表
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(1))).Children(func() {
								detailInfoRow("包描述", optStr(det.AurPkgdesc))
								if det.UpstreamURL != nil && strings.TrimSpace(*det.UpstreamURL) != "" {
									detailURLRow("上游地址", strings.TrimSpace(*det.UpstreamURL))
								}
								detailInfoRow("运行时依赖", formatDeps(det.Depends))
								detailInfoRow("构建依赖", formatDeps(det.MakeDepends))
								detailInfoRow("可选依赖", formatDeps(det.OptDepends))
								detailInfoRow("编程语言", d.langTxt.Get())
							})
							// 状态行
							ui.Divider()
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(16), s.Wrap(true),
								s.Align(s.Center), s.Width(s.Fill))).Children(func() {
								if det.AutoCheckEnabled {
									detailStatusItem("自动检查", "已启用", detailToneSuccess)
								} else {
									detailStatusItem("自动检查", "已禁用", detailToneDanger)
								}
								if det.CheckTestVersions {
									detailStatusItem("测试版本", "已启用", detailToneSuccess)
								} else {
									detailStatusItem("测试版本", "已禁用", detailToneDanger)
								}
								if det.CheckBinaryFiles {
									detailStatusItem("二进制文件", "已启用", detailToneSuccess)
								} else {
									detailStatusItem("二进制文件", "已禁用", detailToneDanger)
								}
								detailStatusItem("上游检查器", checkerTypeLabel(det.CheckerTypeID), detailToneInfo)
								if det.SkipCheckUpstream {
									detailStatusItem("跳过上游检查", "已跳过", detailToneDanger)
								} else {
									detailStatusItem("跳过上游检查", "未跳过", detailToneSuccess)
								}
							})
							// 分隔线
							ui.Divider()
							// AUR 信息 / 上游信息 双栏
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16), s.Width(s.Fill))).Children(func() {
								detailSideCard("AUR 信息", [][2]string{
									{"AUR 版本", optStr(det.AurVersion)},
									{"AUR License", optStr(det.AurLicenseName)},
									{"最后提交", formatUnix(det.AurLastUpdated)},
								})
								detailSideCard("上游信息", [][2]string{
									{"上游版本", optStr(det.UpstreamVersion)},
									{"上游 License", optStr(det.UpstreamLicenseName)},
									{"上次检查", formatUnix(det.UpstreamLastChecked)},
								})
							})
							// 同步/检查错误（有值时显示）
							if e := d.entry.Get(); e != nil {
								if e.AurSyncError != nil && strings.TrimSpace(*e.AurSyncError) != "" {
									ui.Text("AUR 同步错误：" + strings.TrimSpace(*e.AurSyncError)).Style(sDanger)
								}
								if e.UpstreamCheckError != nil && strings.TrimSpace(*e.UpstreamCheckError) != "" {
									ui.Text("上游检查错误：" + strings.TrimSpace(*e.UpstreamCheckError)).Style(sDanger)
								}
							}
						})
					})
					// 底部工具栏
					d.renderFooterToolbar()
				})
				detailToolBtn(ic.ArrowRight, "下一个", func() bool { return next == nil }, func() {
					if n := d.next.Peek(); n != nil {
						d.openDetail(*n)
					}
				})
			})
		})
	})
}

// detailToolDivider 绘制工具栏中的竖分隔条。
func detailToolDivider() ui.Element {
	return ui.Box().Style(s.Of(s.Width(1), s.Height(24), s.Background(s.Palette.Border)))
}

// detailToolBtn 创建方形纯图标工具按钮（36×36，18px 语义着色图标，带 Tooltip）。
func detailToolBtn[I ui.SVGValue](icon I, label string, disabled func() bool, on func()) ui.Element {
	el := ui.Button("").Label(label).Tooltip(label).OnClick(on).
		Style(s.Of(s.Width(36), s.Height(36), s.Padding(0), s.Gap(0),
			s.Align(s.Center), s.Justify(s.Center), s.Radius(6),
			s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover))))
	if disabled != nil {
		el.Disabled(disabled)
	}
	el.Children(func() {
		ui.Icon(icon).Style(s.Of(s.Width(18), s.Height(18),
			s.TextColor(buttonIconColor(buttonIconToneFor(icon, label)))))
	})
	return el
}

// renderFooterToolbar 渲染弹窗底部居中工具栏（编辑 | 更新AUR · 检查上游 | 删除）。
func (d *pkgDetailState) renderFooterToolbar() {
	busySync := func() bool {
		name := d.name.Peek()
		return d.a.taskBusy(rowSyncKey(name)) || d.a.taskBusy(batchSyncAurKey)
	}
	busyCheck := func() bool {
		name := d.name.Peek()
		return d.a.taskBusy(rowCheckKey(name)) || d.a.taskBusy(batchCheckUpstreamKey)
	}
	busyRow := func() bool { return busySync() || busyCheck() }
	ui.Divider()
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center),
		s.Justify(s.End), s.Width(s.Fill), s.Padding(2, 0))).Children(func() {
		detailToolBtn(ic.Edit, "编辑", nil, func() {
			name := d.name.Peek()
			d.a.pkgForm.openEdit(name, d.reload)
		})
		detailToolDivider()
		detailToolBtn(ic.RefreshCcw, "更新 AUR 信息", busySync, func() {
			name := d.name.Peek()
			c := ui.Current()
			d.a.startParallelTask(c, []string{rowSyncKey(name)}, "更新 AUR 信息："+name+"…", func(ctx context.Context, report func(string, float64)) string {
				ctx = withSyncStages(ctx, report)
				res, err := d.a.syncSvc.UpdateAurInfo(ctx, []string{name})
				if err != nil {
					return "更新失败: " + err.Error()
				}
				return fmt.Sprintf("AUR 信息更新完成：成功 %d，失败 %d", res.Updated, res.Failed)
			})
		})
		detailToolBtn(ic.Search, "检查上游更新", busyCheck, func() {
			name := d.name.Peek()
			runCheckTask(d.a, ui.Current(), []string{name}, []string{rowCheckKey(name)})
		})
		detailToolDivider()
		detailToolBtn(ic.Delete, "删除", busyRow, func() {
			name := d.name.Peek()
			det := d.detail.Peek()
			if det == nil {
				return
			}
			d.a.confirm("删除软件", "确认删除 "+name+" 及其关联数据？", func() {
				if _, err := d.a.sw.BatchDeleteSoftware([]string{name}); err != nil {
					return
				}
				d.open.Set(false)
				d.a.pkgP.reload()
				d.a.dashP.reload()
			})
		})
		detailToolDivider()
		detailToolBtn(ic.Clear, "关闭", nil, func() { d.open.Set(false) })
	})
}
