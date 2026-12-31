// view_pkg_detail_dialog.go 实现软件详情弹窗：从软件列表行内“查看详情”打开，
// 以对话框形式展示基本信息、检查状态、版本与许可以及同步/检查错误。
package main

import (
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
}

func newPkgDetailState(a *app) *pkgDetailState {
	return &pkgDetailState{
		a: a, open: ui.NewSignal(false), name: ui.NewSignal(""),
		detail:  ui.NewSignal[*model.SoftwareDetail](nil),
		entry:   ui.NewSignal[*model.SoftwareListEntry](nil),
		langTxt: ui.NewSignal("—"),
	}
}

// open 载入指定软件包的详情并打开弹窗。
func (d *pkgDetailState) openDetail(pkgname string) {
	detail, err := d.a.sw.GetSoftwareDetail(pkgname)
	if err != nil {
		ui.Current().Toast("读取详情失败: " + err.Error())
		return
	}
	if detail == nil {
		ui.Current().Toast("软件包不存在: " + pkgname)
		return
	}
	entry, _ := d.a.sw.GetSoftwareListEntry(pkgname)
	d.name.Set(pkgname)
	d.detail.Set(detail)
	d.entry.Set(entry)
	d.langTxt.Set(softwareLanguageNames(d.a, detail.LanguageIDs))
	d.open.Set(true)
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

func (d *pkgDetailState) render() {
	ui.Dialog(d.open, func(panel ui.Element) {
		panel.Label("软件详情")
		panel.Style(s.Of(s.Width(660), s.MaxWidth(660)))
		ui.Text(func() string { return "详情: " + d.name.Get() }).Style(sTitle)
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(440), s.Padding(0, 4, 0, 4))).
			Scrollbars(false).Children(func() {
			ui.Show(func() bool { return d.detail.Get() != nil }, func() {
				d.renderInfo()
				ui.Divider()
				d.renderStatus()
				ui.Divider()
				d.renderVersions()
				ui.Divider()
				d.renderMeta()
			})
		})
		ui.Row().Style(sRowEnd).Children(func() {
			btn(d.a, ic.Edit, "编辑").OnClick(func() {
				name := d.name.Peek()
				d.open.Set(false)
				d.a.pkgForm.openEdit(name, nil)
			})
			primaryBtn(d.a, ic.Clear, "关闭").OnClick(func() { d.open.Set(false) })
		})
	})
}

func (d *pkgDetailState) renderInfo() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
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
	})
}

func (d *pkgDetailState) renderStatus() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Text("检查状态").Style(sSubTitle)
		infoRow("包类型 / 版本正则", func() string {
			det := d.detail.Get()
			if det == nil {
				return "—"
			}
			return packageTypeLabel(det.PackageTypeID) + " / " + optStr(det.VersionExtractRegex)
		})
		infoRow("检查器", func() string {
			if det := d.detail.Get(); det != nil {
				return checkerTypeLabel(det.CheckerTypeID)
			}
			return "—"
		})
		b := func(v bool) string {
			if v {
				return "是"
			}
			return "否"
		}
		infoRow("检查选项", func() string {
			det := d.detail.Get()
			if det == nil {
				return "—"
			}
			return fmt.Sprintf("自动检查: %s · 测试版本: %s · 二进制文件: %s · 跳过上游检查: %s",
				b(det.AutoCheckEnabled), b(det.CheckTestVersions), b(det.CheckBinaryFiles), b(det.SkipCheckUpstream))
		})
		infoRow("需更新", func() string {
			if det := d.detail.Get(); det != nil {
				return b(det.IsOutdated)
			}
			return "—"
		})
	})
}

func (d *pkgDetailState) renderVersions() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Text("版本信息").Style(sSubTitle)
		infoRow("AUR 版本", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.AurVersion)
			}
			return "—"
		})
		infoRow("AUR 最后提交", func() string {
			if det := d.detail.Get(); det != nil {
				return formatUnix(det.AurLastUpdated)
			}
			return "—"
		})
		infoRow("上游版本", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.UpstreamVersion)
			}
			return "—"
		})
		infoRow("上游检查时间", func() string {
			if det := d.detail.Get(); det != nil {
				return formatUnix(det.UpstreamLastChecked)
			}
			return "—"
		})
	})
}

func (d *pkgDetailState) renderMeta() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Text("许可证与语言").Style(sSubTitle)
		infoRow("AUR 许可证", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.AurLicenseName)
			}
			return "—"
		})
		infoRow("上游许可证", func() string {
			if det := d.detail.Get(); det != nil {
				return optStr(det.UpstreamLicenseName)
			}
			return "—"
		})
		infoRow("编程语言", func() string { return d.langTxt.Get() })
		infoRow("AUR 同步错误", func() string {
			if e := d.entry.Get(); e != nil {
				return optStr(e.AurSyncError)
			}
			return "—"
		})
		infoRow("上游检查错误", func() string {
			if e := d.entry.Get(); e != nil {
				return optStr(e.UpstreamCheckError)
			}
			return "—"
		})
	})
}
