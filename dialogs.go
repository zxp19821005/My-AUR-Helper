// dialogs.go 实现全局确认/输入/文本对话框。
package main

import (
	"context"

	"github.com/egoist/mygo/ui"
)

func (a *app) renderDialogs() {
	ui.AlertDialog(a.confirmOpen, a.confirmTitle, a.confirmMsg,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "确定", Destructive: true, OnClick: func() {
			if a.confirmAction != nil {
				a.confirmAction()
			}
		}})
	ui.Dialog(a.promptOpen, func(panel ui.Element) {
		panel.Label(a.promptTitle.Peek())
		ui.Text(a.promptTitle).Style(sTitle)
		ui.Text(a.promptHint).Style(sMuted)
		ui.TextInput(a.promptValue).Label(a.promptTitle.Peek()).Focus()
		ui.Row().Style(sRowEnd).Children(func() {
			btn(a, ic.Clear, "取消").OnClick(func() { a.promptOpen.Set(false) })
			primaryBtn(a, ic.Check, "确定").OnClick(func() {
				v := a.promptValue.Peek()
				a.promptOpen.Set(false)
				if a.promptAction != nil {
					a.promptAction(v)
				}
			})
		})
	})
	ui.Dialog(a.textOpen, func(panel ui.Element) {
		panel.Label(a.textTitle.Peek())
		panel.Style(sTextPanel)
		ui.Text(a.textTitle).Style(sTitle)
		ui.ScrollView().Style(sTextScroll).Scrollbars(false).Children(func() {
			ui.Text(a.textContent).Style(sMono)
		})
		ui.Row().Style(sRowEnd).Children(func() {
			primaryBtn(a, ic.Clear, "关闭").OnClick(func() { a.textOpen.Set(false) })
		})
	})
}

func (a *app) confirm(title, message string, action func()) {
	a.confirmTitle.Set(title)
	a.confirmMsg.Set(message)
	a.confirmAction = action
	a.confirmOpen.Set(true)
}

func (a *app) prompt(title, hint, value string, action func(string)) {
	a.promptTitle.Set(title)
	a.promptHint.Set(hint)
	a.promptValue.Set(value)
	a.promptAction = action
	a.promptOpen.Set(true)
}

func (a *app) showText(title, content string) {
	a.textTitle.Set(title)
	a.textContent.Set(content)
	a.textOpen.Set(true)
}

// runAsyncText 在后台执行可能阻塞的任务，完成后用文本对话框展示结果。
func (a *app) runAsyncText(c *ui.Context, title string, work func(ctx context.Context) (string, error)) {
	if a.running.Peek() {
		c.Toast("已有任务在运行，请等待完成或取消")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelMu.Lock()
	a.cancelFn = cancel
	a.cancelMu.Unlock()
	a.running.Set(true)
	a.progress.Set(0)
	a.taskText.Set(title)
	go func() {
		defer cancel()
		body, err := work(ctx)
		c.Post(func() {
			a.running.Set(false)
			a.progress.Set(1)
			a.taskText.Set("就绪")
			a.cancelMu.Lock()
			a.cancelFn = nil
			a.cancelMu.Unlock()
			if err != nil {
				a.showText(title+" 失败", err.Error())
				return
			}
			a.showText(title, body)
		})
	}()
}
