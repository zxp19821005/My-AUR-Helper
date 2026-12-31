// view_pkg_form.go 实现软件包新增/编辑对话框（字段与旧版 SoftwareFormInput 对齐）。
package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/zxp19821005/My-AUR-Helper/internal/service"
)

var pkgTypeOptions = []struct {
	id    int
	label string
}{
	{1, "Compiled"}, {2, "Binary"}, {3, "Git"}, {4, "AppImage"},
}

var checkerOptions = []struct {
	id    int
	label string
}{
	{1, "GitHubTags"}, {2, "GitHubAPI"}, {3, "Gitee"}, {4, "GitLab"},
	{5, "Redirect"}, {6, "Http"}, {7, "Manual"}, {8, "Browser"},
}

// pkgFormState 持有新增/编辑对话框的草稿信号。
type pkgFormState struct {
	a *app

	open        *ui.Signal[bool]
	editingID   *ui.Signal[int64]
	editing     *ui.Signal[bool]
	pkgname     *ui.Signal[string]
	upstreamURL *ui.Signal[string]
	regex       *ui.Signal[string]
	pkgType     *ui.Signal[string]
	checker     *ui.Signal[string]
	outdated    *ui.Signal[bool]
	autoCheck   *ui.Signal[bool]
	testVersion *ui.Signal[bool]
	binaryFiles *ui.Signal[bool]
	skipCheck   *ui.Signal[bool]
	errMsg      *ui.Signal[string]
	after       func()
}

func newPkgForm(a *app) *pkgFormState {
	return &pkgFormState{
		a: a, open: ui.NewSignal(false), editingID: ui.NewSignal(int64(0)),
		editing: ui.NewSignal(false), pkgname: ui.NewSignal(""), upstreamURL: ui.NewSignal(""),
		regex: ui.NewSignal(""), pkgType: ui.NewSignal("Compiled"), checker: ui.NewSignal("GitHubTags"),
		outdated: ui.NewSignal(false), autoCheck: ui.NewSignal(true), testVersion: ui.NewSignal(false),
		binaryFiles: ui.NewSignal(false), skipCheck: ui.NewSignal(false), errMsg: ui.NewSignal(""),
	}
}

// openAdd 打开空白新增表单。
func (f *pkgFormState) openAdd(after func()) {
	f.editingID.Set(0)
	f.editing.Set(false)
	f.pkgname.Set("")
	f.upstreamURL.Set("")
	f.regex.Set("")
	f.pkgType.Set("Compiled")
	f.checker.Set("GitHubTags")
	f.outdated.Set(false)
	f.autoCheck.Set(true)
	f.testVersion.Set(false)
	f.binaryFiles.Set(false)
	f.skipCheck.Set(false)
	f.errMsg.Set("")
	f.after = after
	f.open.Set(true)
}

// openEdit 按包名载入已有软件进入编辑表单。
func (f *pkgFormState) openEdit(pkgname string, after func()) {
	sw, err := f.a.sw.GetSoftware(pkgname)
	if err != nil || sw == nil {
		ui.Current().Toast("读取软件失败: " + pkgname)
		return
	}
	f.editingID.Set(sw.SoftwareID)
	f.editing.Set(true)
	f.pkgname.Set(sw.Pkgname)
	f.upstreamURL.Set(optStrEmpty(sw.UpstreamURL))
	f.regex.Set(optStrEmpty(sw.VersionExtractRegex))
	f.pkgType.Set(packageTypeLabel(sw.PackageTypeID))
	f.checker.Set(checkerTypeLabel(sw.CheckerTypeID))
	f.outdated.Set(sw.IsOutdated)
	f.autoCheck.Set(sw.AutoCheckEnabled)
	f.testVersion.Set(sw.CheckTestVersions)
	f.binaryFiles.Set(sw.CheckBinaryFiles)
	f.skipCheck.Set(sw.SkipCheckUpstream)
	f.errMsg.Set("")
	f.after = after
	f.open.Set(true)
}

func optStrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func optionID[T any](opts []struct {
	id    T
	label string
}, label string, fallback T) T {
	for _, o := range opts {
		if o.label == label {
			return o.id
		}
	}
	return fallback
}

func pkgTypeLabels() []string {
	out := make([]string, len(pkgTypeOptions))
	for i, o := range pkgTypeOptions {
		out[i] = o.label
	}
	return out
}

func checkerLabels() []string {
	out := make([]string, len(checkerOptions))
	for i, o := range checkerOptions {
		out[i] = o.label
	}
	return out
}

func (f *pkgFormState) render() {
	ui.Dialog(f.open, func(panel ui.Element) {
		panel.Label("软件包")
		panel.Style(s.Of(s.Width(520)))
		ui.Text(func() string {
			if f.editing.Get() {
				return "编辑软件包"
			}
			return "新增软件包"
		}).Style(sTitle)
		ui.Form(func() {
			ui.Field("包名", func() {
				ui.TextInput(f.pkgname).Disabled(func() bool { return f.editing.Get() })
			}).Description("AUR 包名，例如 electron-bin")
			ui.Field("上游地址", func() { ui.TextInput(f.upstreamURL) }).Description("GitHub / Gitee / GitLab 等仓库或发布页 URL")
			ui.Field("包类型", func() { ui.Select(f.pkgType, pkgTypeLabels()) })
			ui.Field("检查器", func() { ui.Select(f.checker, checkerLabels()) })
			ui.Field("版本提取正则", func() { ui.TextInput(f.regex) }).Description("可选：tag 正则或 release 资产文件名正则")
			ui.Fieldset("检查选项", func() {
				ui.Field("需更新", func() { ui.Switch(f.outdated, "") })
				ui.Field("自动检查", func() { ui.Switch(f.autoCheck, "") })
				ui.Field("测试版本", func() { ui.Switch(f.testVersion, "") })
				ui.Field("二进制文件", func() { ui.Switch(f.binaryFiles, "") })
				ui.Field("跳过上游检查", func() { ui.Switch(f.skipCheck, "") })
			})
		})
		ui.Show(func() bool { return f.errMsg.Get() != "" }, func() {
			ui.Text(f.errMsg).Style(sDanger)
		})
		ui.Row().Style(sRowEnd).Children(func() {
			btn(f.a, ic.Clear, "取消").OnClick(func() { f.open.Set(false) })
			primaryBtn(f.a, ic.Save, "保存").OnClick(func() {
				f.save()
			})
		})
	})
}

func (f *pkgFormState) save() {
	pkgname := strings.TrimSpace(f.pkgname.Peek())
	if pkgname == "" {
		f.errMsg.Set("包名不能为空")
		return
	}
	in := service.SoftwareFormInput{
		Pkgname:             pkgname,
		PackageTypeID:       optionID(pkgTypeOptions, f.pkgType.Peek(), 1),
		CheckerTypeID:       optionID(checkerOptions, f.checker.Peek(), 1),
		CheckTestVersions:   f.testVersion.Peek(),
		CheckBinaryFiles:    f.binaryFiles.Peek(),
		AutoCheckEnabled:    f.autoCheck.Peek(),
		SkipCheckUpstream:   f.skipCheck.Peek(),
		VersionExtractRegex: optionalString(f.regex.Peek()),
		UpstreamURL:         optionalString(f.upstreamURL.Peek()),
	}
	outdated := f.outdated.Peek()
	in.IsOutdated = &outdated
	var err error
	if f.editing.Peek() {
		id := f.editingID.Peek()
		in.SoftwareID = &id
		err = f.a.sw.UpdateSoftware(in)
	} else {
		_, err = f.a.sw.AddSoftware(in)
	}
	if err != nil {
		f.errMsg.Set("保存失败: " + err.Error())
		return
	}
	f.open.Set(false)
	ui.Current().Toast(fmt.Sprintf("已保存软件 %s", pkgname))
	if f.after != nil {
		f.after()
	}
}

func optionalString(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}
