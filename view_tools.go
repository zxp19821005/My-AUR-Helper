// view_tools.go 实现“工具与管理”下的维护工具页：上游 URL 校验、AUR 搜索、
// GitHub tags 缓存维护与系统包查询（对应旧版 sysops / software_sync 命令）。
package main

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/httpclient"
	"github.com/zxp19821005/My-AUR-Helper/internal/service"
)

// toolsPage 持有维护工具页状态（无本地数据，仅按钮操作）。
type toolsPage struct {
	a *app
}

func newToolsPage(a *app) *toolsPage {
	return &toolsPage{a: a}
}

// render 渲染维护工具页：标题 + 三个分组卡片，内容超出时内部滚动且隐藏滚动条。
func (p *toolsPage) render() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10))).Children(func() {
		pageHeader(ic.Wrench, "维护工具", "上游 URL 校验、AUR 搜索、GitHub tags 缓存与系统包查询", nil)
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0))).Scrollbars(false).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
				p.renderUpstreamGroup()
				p.renderTagCacheGroup()
				p.renderSystemGroup()
			})
		})
	})
}

// groupCard 渲染一个带标题与按钮行的分组卡片。
func toolGroup(title string, build func()) {
	ui.Column().Style(sCard).Children(func() {
		ui.Text(title).Style(sDashTitle)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(build)
	})
}

func (p *toolsPage) renderUpstreamGroup() {
	toolGroup("上游与仓库", func() {
		btn(p.a, ic.Check, "校验上游 URL").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			c := ui.Current()
			p.a.startTask(c, "校验上游 URL 可用性…", func(ctx context.Context, report func(string, float64)) string {
				res, err := service.ValidateUpstreamURLs(ctx, p.a.st)
				if err != nil {
					return "校验失败: " + err.Error()
				}
				return fmt.Sprintf("上游 URL 校验完成：共 %d，更新 %d", res.Total, res.Updated)
			})
		})
		btn(p.a, ic.Search, "搜索 AUR 包").OnClick(func() {
			p.a.prompt("搜索 AUR 包", "输入关键词", "", func(keyword string) {
				keyword = strings.TrimSpace(keyword)
				if keyword == "" {
					return
				}
				p.a.runAsyncText(ui.Current(), "AUR 搜索结果: "+keyword, func(ctx context.Context) (string, error) {
					rows, err := p.a.syncSvc.SearchAurPackages(ctx, keyword)
					if err != nil {
						return "", err
					}
					if len(rows) == 0 {
						return "没有匹配的 AUR 包", nil
					}
					var b strings.Builder
					for _, r := range rows {
						fmt.Fprintf(&b, "%v  %v  %v\n", r["Name"], r["Version"], r["Description"])
					}
					return b.String(), nil
				})
			})
		})
	})
}

func (p *toolsPage) renderTagCacheGroup() {
	toolGroup("GitHub Tags 缓存", func() {
		btn(p.a, ic.Info, "Tags 缓存统计").OnClick(func() {
			stats, err := service.GetGitHubTagCacheStats(p.a.st)
			if err != nil {
				p.a.showText("获取缓存统计失败", err.Error())
				return
			}
			p.a.showText("GitHub tags 缓存统计", fmt.Sprintf("缓存仓库数: %d\nTTL: %d 秒", stats.Count, stats.TTLSeconds))
		})
		btn(p.a, ic.ClearTable, "清理过期 Tags 缓存").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			c := ui.Current()
			p.a.startTask(c, "清理过期 GitHub tags 缓存…", func(ctx context.Context, report func(string, float64)) string {
				n, err := service.ClearExpiredGitHubTagCache(p.a.st)
				if err != nil {
					return "清理失败: " + err.Error()
				}
				return fmt.Sprintf("已清理 %d 条过期 tags 缓存", n)
			})
		})
		btn(p.a, ic.ClearTable, "清空 Tags 缓存").OnClick(func() {
			p.a.confirm("清空 Tags 缓存", "确定清空 github_tag_cache 表全部记录？", func() {
				n, err := service.ClearGitHubTagCache(p.a.st)
				if err != nil {
					ui.Current().Toast("清空失败: " + err.Error())
					return
				}
				ui.Current().Toast(fmt.Sprintf("已清空 %d 条 tags 缓存", n))
			})
		})
		btn(p.a, ic.PreloadTag, "预加载 Tags 缓存").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			p.a.prompt("预加载 GitHub tags 缓存", "输入 owner/repo（如 electron/electron）", "", func(repo string) {
				parts := strings.SplitN(strings.TrimSpace(repo), "/", 2)
				if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
					ui.Current().Toast("格式应为 owner/repo")
					return
				}
				owner, name := parts[0], parts[1]
				token, _ := p.a.st.GetSettingValue("github_token")
				c := ui.Current()
				p.a.startTask(c, "预加载 "+owner+"/"+name+" 的 tags 缓存…", func(ctx context.Context, report func(string, float64)) string {
					n, err := service.PreloadGitHubTagCache(ctx, p.a.st, httpclient.Shared(), owner, name, token)
					if err != nil {
						return "预加载失败: " + err.Error()
					}
					return fmt.Sprintf("预加载完成，写入 %d 个 tag", n)
				})
			})
		})
	})
}

func (p *toolsPage) renderSystemGroup() {
	toolGroup("系统软件包", func() {
		btn(p.a, ic.Packages, "查询已安装包").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			c := ui.Current()
			p.a.runAsyncText(c, "已安装的 Arch 软件包", func(ctx context.Context) (string, error) {
				pkgs, err := service.ListInstalledPackages(ctx)
				if err != nil {
					return "", err
				}
				limit := len(pkgs)
				suffix := ""
				if limit > 500 {
					limit = 500
					suffix = fmt.Sprintf("\n…（共 %d 个，仅显示前 500 个）", len(pkgs))
				}
				return fmt.Sprintf("共 %d 个已安装包\n%s", len(pkgs), strings.Join(pkgs[:limit], "\n")+suffix), nil
			})
		})
		btn(p.a, ic.UpdateApply, "查询包版本").Disabled(func() bool { return p.a.running.Get() }).OnClick(func() {
			p.a.prompt("查询已安装包版本", "输入包名（pacman -Qi）", "", func(pkgname string) {
				pkgname = strings.TrimSpace(pkgname)
				if pkgname == "" {
					return
				}
				c := ui.Current()
				p.a.runAsyncText(c, "包版本: "+pkgname, func(ctx context.Context) (string, error) {
					return service.GetPackageVersion(ctx, pkgname)
				})
			})
		})
	})
}
