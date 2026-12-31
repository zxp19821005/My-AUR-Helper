// view_cache_toolbar.go 实现缓存管理页工具栏与批量任务处理。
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

func (p *cachePage) renderToolbar() {
	ui.Column().Style(s.Of(s.Gap(6), s.Width(s.Fill))).Children(func() {
		ui.Row().Style(sRowFill).Children(func() {
			btn(p.a, ic.Scan, "扫描所有缓存目录").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				c := ui.Current()
				p.a.startTask(c, "扫描所有缓存目录…", func(ctx context.Context, report func(string, float64)) string {
					files, err := service.ScanAllCacheDirs(p.a.st)
					if err != nil {
						return "扫描失败: " + err.Error()
					}
					return fmt.Sprintf("扫描完成，共发现 %d 个缓存包", len(files))
				})
			})
			btn(p.a, ic.Scan, "扫描指定目录").OnClick(func() {
				p.a.prompt("扫描指定缓存目录", "输入缓存目录或其直接子目录（绝对路径）", "", func(dir string) {
					dir = strings.TrimSpace(dir)
					if dir == "" {
						return
					}
					files, err := service.ScanPkgFilesCmd(p.a.st, dir)
					if err != nil {
						p.a.showText("扫描失败", err.Error())
						return
					}
					lines := make([]string, 0, len(files))
					for _, f := range files {
						lines = append(lines, f.Filename)
					}
					p.a.showText(fmt.Sprintf("扫描结果（%d 个包文件）", len(files)), strings.Join(lines, "\n"))
				})
			})
			btn(p.a, ic.ClearTable, "清空记录").OnClick(func() {
				p.a.confirm("清空缓存记录", "确定清空 cache_software 表全部记录（不删除磁盘文件）？", func() {
					n, err := p.a.st.ClearCacheSoftware()
					if err != nil {
						p.errMsg.Set("清空失败: " + err.Error())
						return
					}
					p.chosen.Clear()
					ui.Current().Toast(fmt.Sprintf("已清空 %d 条缓存记录", n))
					p.reload()
				})
			})
			btn(p.a, ic.Delete, "删除所选").OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) == 0 {
					ui.Current().Toast("没有可删除的缓存记录")
					return
				}
				ids := make([]int64, 0, len(entries))
				for _, it := range entries {
					ids = append(ids, it.ID)
					p.chosen.Delete(it.ID)
				}
				p.a.confirm("删除缓存记录", fmt.Sprintf("确定删除 %d 条缓存记录（不删除磁盘文件）？", len(ids)), func() {
					n, err := p.a.st.DeleteCacheSoftwareBatch(ids)
					if err != nil {
						p.errMsg.Set("删除失败: " + err.Error())
						return
					}
					ui.Current().Toast(fmt.Sprintf("已删除 %d 条缓存记录", n))
					p.reload()
				})
			})
			btn(p.a, ic.Copy, "备份新版到已有位置").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				backupDir := service.ReadBackupDir(p.a.st)
				c := ui.Current()
				p.a.startTask(c, "备份缓存新版到已有位置…", func(ctx context.Context, report func(string, float64)) string {
					n, errs := service.BackupCacheToExisting(p.a.st, backupDir)
					msg := fmt.Sprintf("已备份 %d 个新版本包", n)
					if len(errs) > 0 {
						msg += fmt.Sprintf("，%d 项失败", len(errs))
					}
					return msg
				})
			})
			btn(p.a, ic.BackupTo, "备份所选到子目录").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) == 0 {
					ui.Current().Toast("没有可备份的缓存包")
					return
				}
				filenames := make([]string, 0, len(entries))
				for _, it := range entries {
					filenames = append(filenames, it.Filename)
				}
				backupDir := service.ReadBackupDir(p.a.st)
				p.a.prompt("备份到子目录", "输入备份目录下的子目录名（可留空表示根目录）", "", func(subdir string) {
					subdir = strings.TrimSpace(subdir)
					c := ui.Current()
					p.a.startTask(c, "备份缓存包到子目录…", func(ctx context.Context, report func(string, float64)) string {
						n, errs := service.BackupCacheToSubdirectory(p.a.st, filenames, backupDir, subdir)
						msg := fmt.Sprintf("已备份 %d 个缓存包", n)
						if len(errs) > 0 {
							msg += fmt.Sprintf("，%d 项失败", len(errs))
						}
						return msg
					})
				})
			})
			btn(p.a, ic.Info, "缓存包信息").OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) != 1 {
					ui.Current().Toast("请选择一条缓存查看包信息")
					return
				}
				info, err := service.GetCachePackageInfo(p.a.st, entries[0].FullPath)
				if err != nil {
					p.a.showText("缓存包信息", err.Error())
					return
				}
				p.a.showText("缓存包信息: "+entries[0].Filename, info)
			})
			primaryBtn(p.a, ic.Install, "安装所选").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				entries := p.selectedEntries()
				if len(entries) == 0 {
					ui.Current().Toast("没有可安装的缓存包")
					return
				}
				c := ui.Current()
				ctx := context.Background()
				if !service.CheckCacheInstallSudoers(ctx, p.a.st) {
					cmd, err := service.GetCacheInstallSudoersCommand(ctx, p.a.st)
					if err != nil {
						p.errMsg.Set("检查 sudoers 失败: " + err.Error())
						return
					}
					p.a.showText("缓存安装免密 sudoers 未配置", cmd)
					return
				}
				p.a.confirm("安装缓存包", fmt.Sprintf("将安装 %d 个缓存包，确定继续？", len(entries)), func() {
					paths := make([]string, 0, len(entries))
					for _, it := range entries {
						paths = append(paths, it.FullPath)
					}
					p.a.startTask(c, "安装缓存包…", func(taskCtx context.Context, report func(string, float64)) string {
						ok := 0
						for i, path := range paths {
							report(fmt.Sprintf("安装 %d/%d: %s", i+1, len(paths), path), float64(i)/float64(len(paths)))
							if _, err := service.InstallCachePackage(p.a.st, path); err == nil {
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
			ui.Select(p.archF, p.archOptions()).Label("架构筛选").Style(s.Of(s.Width(120)))
			btn(p.a, ic.Info, "清理免密命令").OnClick(func() {
				ctx := context.Background()
				sysCmd, err := service.GetCacheCleanupSudoersCommand(ctx)
				if err != nil {
					p.errMsg.Set("生成命令失败: " + err.Error())
					return
				}
				text := "系统缓存清理命令:\n" + sysCmd + "\n\n系统清理免密状态: "
				if service.CheckCacheCleanupSudoers(ctx) {
					text += "已生效"
				} else {
					text += "未生效"
				}
				dirs := service.GetCacheDirs(p.a.st)
				text += "\n\n启用的缓存目录:\n"
				for _, d := range dirs {
					text += fmt.Sprintf("- %s: %s\n", d.Name, d.Path)
				}
				p.a.showText("缓存清理与免密命令", text)
			})
			btn(p.a, ic.FullCleanup, "清理系统缓存").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				p.a.confirm("清理系统缓存", "将执行 sudo find /var/cache/pacman/pkg/ -mindepth 1 -delete，删除全部系统缓存包文件，确定继续？", func() {
					c := ui.Current()
					p.a.startTask(c, "清理系统缓存…", func(ctx context.Context, report func(string, float64)) string {
						msg, err := service.CleanSystemCache(ctx)
						if err != nil {
							return "清理系统缓存失败: " + err.Error()
						}
						return msg
					})
				})
			})
			btn(p.a, ic.FullCleanup, "清理自定义缓存").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
				p.a.confirm("清理自定义缓存", "将删除已启用自定义缓存目录中的包文件（跳过系统缓存目录），确定继续？", func() {
					msg := service.CleanCustomCacheDirs(p.a.st)
					ui.Current().Toast(msg)
					p.reload()
				})
			})
			ui.Spacer()
			ui.SearchField(p.query).Placeholder("搜索文件名 / 包名").Label("搜索缓存").
				Style(s.Of(s.Width(240))).OnChange(func() { p.page.Set(0) })
		})
	})
}

// renderRowActions 渲染缓存列表行内操作按钮组（包信息/安装/删除）。
func (p *cachePage) renderRowActions(it model.CacheSoftwareEntry) {
	ui.Row().Style(sRowActions).Children(func() {
		rowActionBtn(ic.Info, "查看信息", nil, func() {
			info, err := service.GetCachePackageInfo(p.a.st, it.FullPath)
			if err != nil {
				p.a.showText("缓存包信息", err.Error())
				return
			}
			p.a.showText("缓存包信息: "+it.Filename, info)
		})
		rowActionBtn(ic.Install, "安装", func() bool { return p.a.running.Get() }, func() {
			c := ui.Current()
			ctx := context.Background()
			if !service.CheckCacheInstallSudoers(ctx, p.a.st) {
				cmd, err := service.GetCacheInstallSudoersCommand(ctx, p.a.st)
				if err != nil {
					ui.Current().Toast("检查 sudoers 失败: " + err.Error())
					return
				}
				p.a.showText("缓存安装免密 sudoers 未配置", cmd)
				return
			}
			name, path := it.Filename, it.FullPath
			p.a.confirm("安装缓存包", "将安装缓存包 "+name+"，确定继续？", func() {
				p.a.startTask(c, "安装缓存包…", func(taskCtx context.Context, report func(string, float64)) string {
					if _, err := service.InstallCachePackage(p.a.st, path); err != nil {
						return "安装失败: " + err.Error()
					}
					return "安装完成: " + name
				})
			})
		})
		rowActionBtn(ic.Delete, "删除", nil, func() {
			id, name := it.ID, it.Filename
			p.a.confirm("删除缓存记录", "确定删除缓存记录 "+name+"（不删除磁盘文件）？", func() {
				n, err := p.a.st.DeleteCacheSoftwareBatch([]int64{id})
				if err != nil {
					ui.Current().Toast("删除失败: " + err.Error())
					return
				}
				p.chosen.Delete(id)
				ui.Current().Toast(fmt.Sprintf("已删除 %d 条缓存记录", n))
				p.reload()
			})
		})
	})
}
