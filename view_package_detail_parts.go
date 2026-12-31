// view_package_detail_parts.go 实现软件详情页状态保存、许可/语言操作与底部工具栏。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/service"
)

func (d *detailPage) saveStatus() {
	det := d.detail.Peek()
	if det == nil {
		return
	}
	falseVal := false
	in := service.SoftwareFormInput{
		SoftwareID: &det.SoftwareID, Pkgname: det.Pkgname, UpstreamURL: det.UpstreamURL,
		PackageTypeID: int(det.PackageTypeID),
		CheckerTypeID: optionID(checkerOptions, d.checker.Peek(), int(det.CheckerTypeID)),
		IsOutdated:    &falseVal, VersionExtractRegex: det.VersionExtractRegex,
		CheckTestVersions: d.testVersion.Peek(), CheckBinaryFiles: d.binaryFiles.Peek(),
		AutoCheckEnabled: d.autoCheck.Peek(), SkipCheckUpstream: d.skipCheck.Peek(),
		LanguageIDs: det.LanguageIDs,
	}
	// 保留原有 is_outdated（表单输入会把 nil 视为 false）
	keepOutdated := det.IsOutdated
	in.IsOutdated = &keepOutdated
	if err := d.a.sw.UpdateSoftware(in); err != nil {
		d.msg.Set("保存失败: " + err.Error())
		return
	}
	d.msg.Set("状态已保存")
	ui.Current().Toast("状态已保存")
	d.reload(d.current)
}

func (d *detailPage) renderSideCards() {
	det := d.detail.Get()
	if det == nil {
		return
	}
	ui.Row().Style(sCardRow).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.Padding(12), s.Gap(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))).Children(func() {
			ui.Text("版本信息").Style(sSubTitle)
			ui.Text("AUR 版本: " + optStr(det.AurVersion)).Style(sMuted)
			ui.Text("AUR 更新时间: " + formatUnix(det.AurLastUpdated)).Style(sMuted)
			ui.Text("上游版本: " + optStr(det.UpstreamVersion)).Style(sMuted)
			ui.Text("上游检查时间: " + formatUnix(det.UpstreamLastChecked)).Style(sMuted)
			ui.Text("AUR 许可证: " + optStr(det.AurLicenseName)).Style(sMuted)
			ui.Text("上游许可证: " + optStr(det.UpstreamLicenseName)).Style(sMuted)
		})
		ui.Column().Style(s.Of(s.Grow(1), s.Padding(12), s.Gap(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))).Children(func() {
			ui.Text("许可证与语言").Style(sSubTitle)
			ui.Row().Style(sRow).Children(func() {
				btn(d.a, ic.Edit, "设置许可证").OnClick(func() {
					promptVal := optStrEmpty(det.AurLicenseName)
					d.a.prompt("设置许可证", "输入 SPDX 许可证（留空清除）", promptVal, func(v string) {
						v = strings.TrimSpace(v)
						var lic *string
						if v != "" {
							lic = &v
						}
						if err := d.a.sw.SetSoftwareLicense(det.SoftwareID, lic); err != nil {
							ui.Current().Toast("设置许可证失败: " + err.Error())
							return
						}
						d.reload(d.current)
					})
				})
				btn(d.a, ic.Edit, "设置语言").OnClick(func() { d.promptLanguage(det) })
			})
			ui.Text("语言: " + d.languageNames(det.LanguageIDs)).Style(sMuted)
			if entry := d.entry.Get(); entry != nil {
				ui.Text("AUR 同步错误: " + optStr(entry.AurSyncError)).Style(sMuted)
				ui.Text("上游检查错误: " + optStr(entry.UpstreamCheckError)).Style(sMuted)
			}
		})
	})
}

func (d *detailPage) languageNames(ids []int64) string {
	if len(ids) == 0 {
		return "—"
	}
	langs, err := d.a.enums.GetLanguages()
	if err != nil {
		return fmt.Sprintf("%v", ids)
	}
	byID := map[int64]string{}
	for _, l := range langs {
		byID[l.ID] = l.Name
	}
	out := []string{}
	for _, id := range ids {
		if name, ok := byID[id]; ok {
			out = append(out, name)
		} else {
			out = append(out, fmt.Sprintf("#%d", id))
		}
	}
	return strings.Join(out, ", ")
}

func (d *detailPage) promptLanguage(det *model.SoftwareDetail) {
	d.a.prompt("设置语言", "输入编程语言名称（如 Go、Rust；留空清除）", d.languageNames(det.LanguageIDs), func(v string) {
		v = strings.TrimSpace(v)
		var langID *int64
		if v != "" && v != "—" {
			langs, err := d.a.enums.GetLanguages()
			if err != nil {
				ui.Current().Toast("读取语言失败: " + err.Error())
				return
			}
			found := false
			for _, l := range langs {
				if l.Name == v {
					id := l.ID
					langID = &id
					found = true
					break
				}
			}
			if !found {
				id, err := d.a.enums.UpsertLanguage(&model.EnumProgrammingLanguage{Name: v})
				if err != nil {
					ui.Current().Toast("创建语言失败: " + err.Error())
					return
				}
				langID = &id
			}
		}
		if err := d.a.sw.SetSoftwareLanguage(det.SoftwareID, langID); err != nil {
			ui.Current().Toast("设置语言失败: " + err.Error())
			return
		}
		d.reload(d.current)
	})
}

func (d *detailPage) renderToolbar() {
	ui.Row().Style(sRowFill).Children(func() {
		primaryBtn(d.a, ic.Check, "检查上游").Disabled(func() bool {
			name := d.current
			return d.a.taskBusy(rowCheckKey(name)) || d.a.taskBusy(batchCheckUpstreamKey)
		}).OnClick(func() {
			name := d.current
			c := ui.Current()
			runCheckTask(d.a, c, []string{name}, []string{rowCheckKey(name)})
		})
		btn(d.a, ic.Refresh, "更新 AUR 信息").Disabled(func() bool {
			name := d.current
			return d.a.taskBusy(rowSyncKey(name)) || d.a.taskBusy(batchSyncAurKey)
		}).OnClick(func() {
			name := d.current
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
		btn(d.a, ic.Edit, "编辑").OnClick(func() {
			name := d.current
			d.a.pkgForm.openEdit(name, func() { d.reload(name) })
		})
		btn(d.a, ic.Delete, "删除").OnClick(func() {
			name := d.current
			det := d.detail.Peek()
			if det == nil {
				return
			}
			d.a.confirm("删除软件", "确定删除 "+name+" 及其关联数据？", func() {
				if err := d.a.sw.DeleteSoftware(det.SoftwareID); err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				d.a.router.Push("/packages")
			})
		})
		ui.Spacer()
		btn(d.a, ic.ArrowLeft, "上一个").Disabled(func() bool { return d.prev.Get() == nil }).OnClick(func() {
			if p := d.prev.Peek(); p != nil {
				d.a.router.Push("/packages/" + *p)
			}
		})
		btn(d.a, ic.ArrowRight, "下一个").Disabled(func() bool { return d.next.Get() == nil }).OnClick(func() {
			if n := d.next.Peek(); n != nil {
				d.a.router.Push("/packages/" + *n)
			}
		})
	})
}
