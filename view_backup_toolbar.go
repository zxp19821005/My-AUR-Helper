// view_backup_toolbar.go 实现备份管理页工具栏与批量任务处理。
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

func (p *backupPage) renderToolbar() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Row().Style(sRowFill).Children(func() {
			btn(p.a, ic.Scan, "扫描备份目录").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				def := service.ReadBackupDir(p.a.st)
				p.a.prompt("扫描备份目录", "输入要扫描的备份目录（绝对路径，需在 backup_dir 内）", def, func(dir string) {
					dir = strings.TrimSpace(dir)
					if dir == "" {
						return
					}
					c := ui.Current()
					p.a.startTask(c, "扫描备份目录…", func(ctx context.Context, report func(string, float64)) string {
						added, err := service.ScanBackupDirectory(p.a.st, service.ExpandPath(dir))
						if err != nil {
							return "扫描失败: " + err.Error()
						}
						return fmt.Sprintf("扫描完成，新增 %d 条备份记录", added)
					})
				})
			})
			btn(p.a, ic.ClearTable, "清空记录").OnClick(func() {
				p.a.confirm("清空备份记录", "确定清空 backup_software 表全部记录（不删除磁盘文件）？", func() {
					n, err := service.ClearBackupSoftware(p.a.st)
					if err != nil {
						p.errMsg.Set("清空失败: " + err.Error())
						return
					}
					p.chosen.Clear()
					ui.Current().Toast(fmt.Sprintf("已清空 %d 条备份记录", n))
					p.reload()
				})
			})
			btn(p.a, ic.Dedup, "去重").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				p.a.confirm("备份去重", "将删除每个包的旧版本文件（每个包保留最新版本），确定继续？", func() {
					c := ui.Current()
					p.a.startTask(c, "执行备份去重…", func(ctx context.Context, report func(string, float64)) string {
						res, err := service.DeduplicateBackups(p.a.st, func(cur, total int, filename, msg string) {
							frac := 1.0
							if total > 0 {
								frac = float64(cur) / float64(total)
							}
							report(msg, frac)
						})
						if err != nil {
							return "去重失败: " + err.Error()
						}
						msg := fmt.Sprintf("去重完成：删除文件 %d 个，清理记录 %d 条", res.RemovedFiles, res.RemovedRecords)
						if len(res.Errors) > 0 {
							msg += fmt.Sprintf("，失败 %d 项", len(res.Errors))
						}
						return msg
					})
				})
			})
			btn(p.a, ic.Delete, "删除所选").OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) == 0 {
					ui.Current().Toast("没有可删除的备份")
					return
				}
				p.a.confirm("删除备份", fmt.Sprintf("确定删除 %d 条备份（同时删除磁盘文件）？", len(entries)), func() {
					failed := 0
					for _, it := range entries {
						if err := service.DeleteBackup(p.a.st, it.ID); err != nil {
							failed++
						}
						p.chosen.Delete(it.ID)
					}
					if failed > 0 {
						ui.Current().Toast(fmt.Sprintf("删除完成，%d 条失败", failed))
					} else {
						ui.Current().Toast(fmt.Sprintf("已删除 %d 条备份", len(entries)))
					}
					p.reload()
				})
			})
			btn(p.a, ic.Info, "安装信息").OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) != 1 {
					ui.Current().Toast("请选择一条备份查看安装信息")
					return
				}
				info, err := service.PacmanPackageInfo(context.Background(), entries[0].FullPath)
				if err != nil {
					p.a.showText("安装信息", err.Error())
					return
				}
				p.a.showText("安装信息: "+entries[0].Filename, info)
			})
			primaryBtn(p.a, ic.Install, "安装所选").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) == 0 {
					ui.Current().Toast("没有可安装的备份")
					return
				}
				c := ui.Current()
				ctx := context.Background()
				if !service.CheckSudoersConfig(ctx, p.a.st) {
					cmd, err := service.GetSudoersCommand(ctx, p.a.st)
					if err != nil {
						p.errMsg.Set("检查 sudoers 失败: " + err.Error())
						return
					}
					p.a.showText("备份安装免密 sudoers 未配置", cmd)
					return
				}
				p.a.confirm("安装备份包", fmt.Sprintf("将通过 sudo pacman -U 安装 %d 个包，确定继续？", len(entries)), func() {
					paths := make([]string, 0, len(entries))
					for _, it := range entries {
						paths = append(paths, it.FullPath)
					}
					p.a.startTask(c, "安装备份包…", func(taskCtx context.Context, report func(string, float64)) string {
						ok := 0
						for i, path := range paths {
							report(fmt.Sprintf("安装 %d/%d: %s", i+1, len(paths), path), float64(i)/float64(len(paths)))
							if _, err := service.InstallBackupPackage(p.a.st, path); err == nil {
								ok++
							}
						}
						return fmt.Sprintf("安装完成：成功 %d / 共 %d", ok, len(paths))
					})
				})
			})
			btn(p.a, ic.Refresh, "刷新").OnClick(p.reload)
		})
		ui.Row().Style(sRowFill).Children(func() {
			ui.Show(func() bool { return p.errMsg.Get() != "" }, func() {
				ui.Text(p.errMsg).Style(sDanger)
			})
			ui.Select(p.subdirF, p.subdirOptions()).Label("子目录筛选").Style(s.Of(s.Width(160)))
			ui.Select(p.archF, p.archOptions()).Label("架构筛选").Style(s.Of(s.Width(120)))
			ui.Spacer()
			ui.SearchField(p.query).Placeholder("搜索文件名 / 包名").Label("搜索备份").
				Style(s.Of(s.Width(260))).OnChange(func() { p.page.Set(0) })
		})
	})
}

// renderRowActions 渲染备份列表行内操作按钮组（查看信息/安装/删除）。
func (p *backupPage) renderRowActions(it model.BackupSoftwareEntry) {
	ui.Row().Style(sRowActions).Children(func() {
		rowActionBtn(ic.Info, "查看信息", nil, func() {
			info, err := service.PacmanPackageInfo(context.Background(), it.FullPath)
			if err != nil {
				p.a.showText("安装信息", err.Error())
				return
			}
			p.a.showText("安装信息: "+it.Filename, info)
		})
		rowActionBtn(ic.Install, "安装", func() bool { return p.a.running.Get() }, func() {
			c := ui.Current()
			ctx := context.Background()
			if !service.CheckSudoersConfig(ctx, p.a.st) {
				cmd, err := service.GetSudoersCommand(ctx, p.a.st)
				if err != nil {
					ui.Current().Toast("检查 sudoers 失败: " + err.Error())
					return
				}
				p.a.showText("备份安装免密 sudoers 未配置", cmd)
				return
			}
			name, path := it.Filename, it.FullPath
			p.a.confirm("安装备份包", "将通过 sudo pacman -U 安装 "+name+"，确定继续？", func() {
				p.a.startTask(c, "安装备份包…", func(taskCtx context.Context, report func(string, float64)) string {
					if _, err := service.InstallBackupPackage(p.a.st, path); err != nil {
						return "安装失败: " + err.Error()
					}
					return "安装完成: " + name
				})
			})
		})
		rowActionBtn(ic.Delete, "删除", nil, func() {
			id, name := it.ID, it.Filename
			p.a.confirm("删除备份", "确定删除备份文件 "+name+"（同时删除数据库记录）？", func() {
				if err := service.DeleteBackup(p.a.st, id); err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				p.chosen.Delete(id)
				ui.Current().Toast("已删除备份文件 " + name)
				p.reload()
			})
		})
	})
}
