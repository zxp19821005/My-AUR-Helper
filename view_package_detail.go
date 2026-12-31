// view_package_detail.go 实现软件详情页：信息表（描述→上游→依赖→语言）→ 状态开关行 →
// 分隔线 → 侧卡片（许可证/语言/版本/错误）→ 底部工具栏。
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// detailPage 持有软件详情页状态。
type detailPage struct {
	a       *app
	current string
	detail  *ui.Signal[*model.SoftwareDetail]
	entry   *ui.Signal[*model.SoftwareListEntry]
	prev    *ui.Signal[*string]
	next    *ui.Signal[*string]
	errMsg  *ui.Signal[string]
	msg     *ui.Signal[string]

	autoCheck   *ui.Signal[bool]
	testVersion *ui.Signal[bool]
	binaryFiles *ui.Signal[bool]
	skipCheck   *ui.Signal[bool]
	checker     *ui.Signal[string]
}

func newDetailPage(a *app) *detailPage {
	return &detailPage{
		a: a, detail: ui.NewSignal[*model.SoftwareDetail](nil),
		entry: ui.NewSignal[*model.SoftwareListEntry](nil),
		prev:  ui.NewSignal[*string](nil), next: ui.NewSignal[*string](nil),
		errMsg: ui.NewSignal(""), msg: ui.NewSignal(""),
		autoCheck: ui.NewSignal(false), testVersion: ui.NewSignal(false),
		binaryFiles: ui.NewSignal(false), skipCheck: ui.NewSignal(false),
		checker: ui.NewSignal("Manual"),
	}
}

// reload 按包名重新读取详情、列表条目与相邻导航。
func (d *detailPage) reload(pkgname string) {
	d.current = pkgname
	d.msg.Set("")
	detail, err := d.a.sw.GetSoftwareDetail(pkgname)
	if err != nil {
		d.detail.Set(nil)
		d.errMsg.Set("加载详情失败: " + err.Error())
		return
	}
	if detail == nil {
		d.detail.Set(nil)
		d.errMsg.Set("软件包不存在: " + pkgname)
		return
	}
	d.errMsg.Set("")
	d.detail.Set(detail)
	entry, _ := d.a.sw.GetSoftwareListEntry(pkgname)
	d.entry.Set(entry)
	prev, next, _ := d.a.sw.GetPrevNextSoftware(pkgname)
	d.prev.Set(prev)
	d.next.Set(next)
	d.autoCheck.Set(detail.AutoCheckEnabled)
	d.testVersion.Set(detail.CheckTestVersions)
	d.binaryFiles.Set(detail.CheckBinaryFiles)
	d.skipCheck.Set(detail.SkipCheckUpstream)
	d.checker.Set(checkerTypeLabel(detail.CheckerTypeID))
}

func (d *detailPage) render(pkgname string) {
	if d.current != pkgname {
		d.reload(pkgname)
	}
	ui.Dynamic(func() {
		_ = d.detail.Get()
		ui.Column().Style(sPage).Children(func() {
			pageHeader(ic.Packages, "软件详情", "包名: "+pkgname, func() {
				btn(d.a, ic.ArrowLeft, "返回列表").OnClick(func() { d.a.router.Push("/packages") })
			})
			ui.Show(func() bool { return d.errMsg.Get() != "" }, func() {
				ui.Text(d.errMsg).Style(sDanger)
			})
			ui.Show(func() bool { return d.detail.Get() != nil }, func() {
				ui.ScrollView().Style(s.Of(s.Grow(1), s.Height(0), s.Width(s.Fill))).Scrollbars(false).Children(func() {
					ui.Column().Style(s.Of(s.Gap(12), s.Width(s.Fill), s.Padding(0, 8, 0, 8))).Children(func() {
						d.renderInfo()
						ui.Text("检查状态").Style(sSubTitle)
						d.renderStatusRow()
						ui.Divider()
						d.renderSideCards()
					})
				})
				d.renderToolbar()
				ui.Show(func() bool { return d.msg.Get() != "" }, func() {
					ui.Text(d.msg).Style(sMuted)
				})
			})
		})
	})
}

func (d *detailPage) renderInfo() {
	ui.Column().Style(sCard).Children(func() {
		ui.Text("基本信息").Style(sSubTitle)
		infoRow("描述", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.AurPkgdesc)
			}
			return "—"
		})
		infoRow("上游地址", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.UpstreamURL)
			}
			return "—"
		})
		infoRow("依赖", func() string {
			if det := d.detail.Get(); det != nil {
				return joinOptional(det.Depends, det.MakeDepends, det.OptDepends)
			}
			return "—"
		})
		infoRow("包类型 / 版本正则", func() string {
			det := d.detail.Get()
			if det == nil {
				return "—"
			}
			return packageTypeLabel(det.PackageTypeID) + " / " + optStr(det.VersionExtractRegex)
		})
		infoRow("语言", func() string { return "见下方「编程语言」卡片" })
	})
}

func joinOptional(depends, makeDeps, optDeps *string) string {
	parts := []string{}
	add := func(label string, p *string) {
		if p != nil && strings.TrimSpace(*p) != "" {
			parts = append(parts, label+": "+*p)
		}
	}
	add("depends", depends)
	add("makedepends", makeDeps)
	add("optdepends", optDeps)
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, "；")
}

func infoRow(label string, value func() string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Width(s.Fill))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(120), s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		ui.Text(value).Style(s.Of(s.Grow(1)))
	})
}

// renderStatusRow 渲染 自动检查→测试版本→二进制→检查器→跳过检查 与保存按钮。
func (d *detailPage) renderStatusRow() {
	ui.Row().Style(sRowFill).Children(func() {
		ui.Field("自动检查", func() { ui.Switch(d.autoCheck, "") })
		ui.Field("测试版本", func() { ui.Switch(d.testVersion, "") })
		ui.Field("二进制文件", func() { ui.Switch(d.binaryFiles, "") })
		ui.Field("检查器", func() { ui.Select(d.checker, checkerLabels()).Style(s.Of(s.Width(150))) })
		ui.Field("跳过检查", func() { ui.Switch(d.skipCheck, "") })
		primaryBtn(d.a, ic.Save, "保存状态").OnClick(d.saveStatus)
	})
}
