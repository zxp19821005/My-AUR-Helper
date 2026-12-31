// task.go 实现长任务进度与取消的 POC：后台 goroutine 通过 ui.Context.Post 更新主线程信号。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// startCheck 模拟批量上游检查：逐项推进进度，可在中途取消。
// POC 仅演示异步边界与进度反馈；P2 会替换为真实 checker 调用。
func (a *app) startCheck(c *ui.Context, targets []string) {
	if a.running.Peek() || len(targets) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	total := len(targets)
	a.running.Set(true)
	a.progress.Set(0)
	a.taskText.Set(fmt.Sprintf("准备检查 %d 个包…", total))

	go func() {
		defer cancel()
		for i, name := range targets {
			select {
			case <-ctx.Done():
				c.Post(func() {
					a.running.Set(false)
					a.cancel = nil
					a.taskText.Set(fmt.Sprintf("已取消（完成 %d/%d）", i, total))
				})
				return
			default:
			}
			// 模拟单项网络检查耗时。
			time.Sleep(8 * time.Millisecond)
			idx := i
			pkg := name
			c.Post(func() {
				a.progress.Set(float64(idx+1) / float64(total))
				a.taskText.Set(fmt.Sprintf("检查 %d/%d: %s", idx+1, total, pkg))
			})
		}
		c.Post(func() {
			a.running.Set(false)
			a.cancel = nil
			a.progress.Set(1)
			a.taskText.Set(fmt.Sprintf("检查完成：%d 个包", total))
		})
	}()
}

// stopCheck 请求取消正在运行的长任务（由主线程按钮 handler 调用）。
func (a *app) stopCheck() {
	if a.cancel != nil {
		a.cancel()
	}
}
