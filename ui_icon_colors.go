// ui_icon_colors.go 定义全应用统一的按钮图标语义着色规则：
// 新增/修改类蓝色、更新类绿色、删除类红色、其他类黄色。
// btn、primaryBtn 与 rowActionBtn 均通过本文件统一着色。
package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// buttonIconTone 是按钮图标的语义色调分类。
type buttonIconTone int

const (
	buttonToneAdd    buttonIconTone = iota // 新增/修改类：蓝色
	buttonToneUpdate                       // 更新类：绿色
	buttonToneDelete                       // 删除类：红色
	buttonToneOther                        // 其他类：黄色
)

// buttonIconBlue 是新增/修改类图标的蓝色（主题无独立 info 色，取固定亮蓝以兼容明暗主题）。
var buttonIconBlue = style.Hex("#3b82f6")

// stringValueText 读取按钮标签文本用于语义分类（支持字符串与动态函数）。
func stringValueText[V ui.StringValue](v V) string {
	switch x := any(v).(type) {
	case string:
		return x
	case func() string:
		return x()
	case *ui.Signal[string]:
		return x.Peek()
	}
	return ""
}

// containsAny 报告文本是否包含任一关键字。
func containsAny(text string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(text, k) {
			return true
		}
	}
	return false
}

// buttonIconToneFor 根据按钮图标与文案判定语义色调。
func buttonIconToneFor[I ui.SVGValue](icon I, label string) buttonIconTone {
	ptr, _ := any(icon).(*ui.SVG)
	// 信息类按钮始终视为“其他”，避免“安装信息/清理免密命令”被误判。
	if ptr == ic.Info {
		return buttonToneOther
	}
	switch {
	case containsAny(label, "删除", "清空", "清除", "清理", "移除"):
		return buttonToneDelete
	case containsAny(label, "新增", "添加", "编辑", "修改", "保存", "设置", "安装", "立即写盘"):
		return buttonToneAdd
	case containsAny(label, "更新", "同步", "刷新", "写回", "升级", "检查上游"):
		return buttonToneUpdate
	case containsAny(label, "查询", "预览", "检查", "校验", "扫描", "筛选", "搜索", "测试",
		"解析", "抓取", "下载", "备份", "去重", "统计", "关闭", "取消", "返回", "重置",
		"折叠", "展开", "首页", "上一页", "下一页", "尾页", "确定"):
		return buttonToneOther
	}
	switch ptr {
	case ic.Add, ic.Edit, ic.Save, ic.Install:
		return buttonToneAdd
	case ic.Refresh, ic.RefreshCcw, ic.Updates, ic.SyncPkgbuild, ic.UpdateApply, ic.UpdatePreview:
		return buttonToneUpdate
	case ic.Delete, ic.ClearTable, ic.FullCleanup:
		return buttonToneDelete
	}
	return buttonToneOther
}

// buttonIconColor 返回语义色调对应的图标颜色。
func buttonIconColor(tone buttonIconTone) style.Color {
	switch tone {
	case buttonToneAdd:
		return buttonIconBlue
	case buttonToneUpdate:
		return style.Palette.Success
	case buttonToneDelete:
		return style.Palette.Danger
	default:
		return style.Palette.Warning
	}
}
