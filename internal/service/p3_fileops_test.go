// p3_fileops_test.go 覆盖 P3 文件操作与系统规则：文件名解析、路径校验、去重、缓存备份与 sudoers。
package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func TestParsePkgFilenameAndExtract(t *testing.T) {
	name, epoch, ver, rel, arch, ok := ParsePkgFilename("electron10-bin-10.4.7-2-x86_64.pkg.tar.zst")
	if !ok || name != "electron10-bin" || epoch != 0 || ver != "10.4.7" || rel != "2" || arch != "x86_64" {
		t.Fatalf("解析不符: %s %d %s %s %s %v", name, epoch, ver, rel, arch, ok)
	}
	name, epoch, ver, rel, arch, ok = ParsePkgFilename("foo-2:1.0.0-1-any.pkg.tar.zst")
	if !ok || name != "foo" || epoch != 2 || ver != "1.0.0" || rel != "1" || arch != "any" {
		t.Fatalf("带 epoch 解析不符: %s %d %s %s %s %v", name, epoch, ver, rel, arch, ok)
	}
	if _, _, _, _, _, ok := ParsePkgFilename("not-a-package.txt"); ok {
		t.Fatal("非 zst 应返回 false")
	}
	if n, ok := ExtractPkgnameFromCache("linux-6.1.1-1-x86_64.pkg.tar.zst"); !ok || n != "linux" {
		t.Fatalf("提取包名不符: %s %v", n, ok)
	}
}

func TestValidateBackupAndPackagePaths(t *testing.T) {
	root := t.TempDir()
	if _, err := ValidateBackupPath("relative/path", "", root); err == nil {
		t.Fatal("相对路径应拒绝")
	}
	if _, err := ValidateBackupPath(root, "../escape", root); err == nil {
		t.Fatal("子目录穿越应拒绝")
	}
	outside := t.TempDir()
	if _, err := ValidateBackupPath(outside, "", root); err == nil {
		t.Fatal("不在允许根目录内应拒绝")
	}
	got, err := ValidateBackupPath(root, "sub/dir", root)
	if err != nil || got != filepath.Join(root, "sub/dir") {
		t.Fatalf("合法路径应通过: %q err=%v", got, err)
	}
	// 包文件路径校验
	pkgFile := filepath.Join(root, "foo-1.0-1-x86_64.pkg.tar.zst")
	if err := os.WriteFile(pkgFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidatePackagePath(pkgFile, []string{root}); err != nil {
		t.Fatalf("合法包文件应通过: %v", err)
	}
	if _, err := ValidatePackagePath(pkgFile, []string{outside}); err == nil {
		t.Fatal("根目录外应拒绝")
	}
	txt := filepath.Join(root, "script.sh")
	_ = os.WriteFile(txt, []byte("x"), 0o644)
	if _, err := ValidatePackagePath(txt, []string{root}); err == nil {
		t.Fatal("非白名单扩展名应拒绝")
	}
	if _, err := ValidatePackagePath("foo-1.0-1-x86_64.pkg.tar.zst", []string{root}); err == nil {
		t.Fatal("相对路径应拒绝")
	}
}

func TestScanPkgFilesCmdRestrictsDirectory(t *testing.T) {
	st := newTestStore(t)
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache")
	subDir := filepath.Join(cacheDir, "pkg")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filename := "foo-1.0-1-x86_64.pkg.tar.zst"
	if err := os.WriteFile(filepath.Join(cacheDir, filename), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	custom := `[{"name":"测试","path":"` + cacheDir + `","enabled":true}]`
	if err := st.SetSetting("cache_dirs_custom", custom); err != nil {
		t.Fatal(err)
	}
	files, err := ScanPkgFilesCmd(st, cacheDir)
	if err != nil || len(files) != 1 || files[0].Name != "foo" {
		t.Fatalf("直接目录扫描失败: %+v err=%v", files, err)
	}
	if _, err := ScanPkgFilesCmd(st, subDir); err != nil {
		t.Fatalf("直接子目录应允许: %v", err)
	}
	if _, err := ScanPkgFilesCmd(st, filepath.Dir(root)); err == nil {
		t.Fatal("非缓存目录应拒绝")
	}
}

func TestPlanDedupAndExecute(t *testing.T) {
	plan := PlanDedup(PkgBackupMap{
		"foo": {
			{ID: 1, Filename: "foo-1.0-1-x86_64.pkg.tar.zst", Version: "1.0-1", FullPath: "/b/foo-1.0-1-x86_64.pkg.tar.zst"},
			{ID: 2, Filename: "foo-2.0-1-x86_64.pkg.tar.zst", Version: "2.0-1", FullPath: "/b/foo-2.0-1-x86_64.pkg.tar.zst"},
		},
		"bar": {
			{ID: 3, Filename: "bar-1.0-1-x86_64.pkg.tar.zst", Version: "1.0-1", FullPath: "/b/bar-1.0-1-x86_64.pkg.tar.zst"},
			{ID: 4, Filename: "bar-0.9-1-x86_64.pkg.tar.zst", Version: "0.9-1", FullPath: "/b/bar-1.0-1-x86_64.pkg.tar.zst"},
		},
	})
	if len(plan.Files) != 1 || plan.Files[0].ID != 1 {
		t.Fatalf("应只删 foo 旧版文件: %+v", plan.Files)
	}
	if len(plan.DuplicateRecords) != 1 || plan.DuplicateRecords[0].ID != 4 {
		t.Fatalf("受保护路径的条目应仅删记录: %+v", plan.DuplicateRecords)
	}

	// 执行去重：真实文件 + DB 记录
	st := newTestStore(t)
	dir := t.TempDir()
	oldFile := filepath.Join(dir, "foo-1.0-1-x86_64.pkg.tar.zst")
	newFile := filepath.Join(dir, "foo-2.0-1-x86_64.pkg.tar.zst")
	dangling := filepath.Join(dir, "foo-0.5-1-x86_64.pkg.tar.zst")
	for _, f := range []string{oldFile, newFile} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	records := []model.BackupSoftware{
		{Name: "foo", Filename: filepath.Base(oldFile), Pkgver: "1.0", Pkgrel: "1", Arch: "x86_64", FullPath: oldFile},
		{Name: "foo", Filename: filepath.Base(newFile), Pkgver: "2.0", Pkgrel: "1", Arch: "x86_64", FullPath: newFile},
		{Name: "foo", Filename: filepath.Base(dangling), Pkgver: "0.5", Pkgrel: "1", Arch: "x86_64", FullPath: dangling},
	}
	for i := range records {
		if _, err := st.InsertBackupSoftware(&records[i]); err != nil {
			t.Fatal(err)
		}
	}
	var messages []string
	res, err := DeduplicateBackups(st, func(_, _ int, _, msg string) { messages = append(messages, msg) })
	if err != nil {
		t.Fatalf("去重失败: %v", err)
	}
	if res.RemovedFiles != 1 || res.RemovedRecords != 2 || len(res.Errors) != 0 {
		t.Fatalf("去重结果不符: %+v", res)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatal("旧版文件应被删除")
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Fatal("最新版文件不应被删")
	}
	left, _ := st.GetAllBackupSoftware()
	if len(left) != 1 || left[0].Filename != filepath.Base(newFile) {
		t.Fatalf("应只剩最新版记录: %+v", left)
	}
	joined := strings.Join(messages, "\n")
	if len(messages) != 2 || !strings.Contains(joined, "删除: ") || !strings.Contains(joined, "清理悬空记录: ") {
		t.Fatalf("进度回调不符: %v", messages)
	}
}

func TestBackupCacheToSubdirectoryAndExisting(t *testing.T) {
	st := newTestStore(t)
	root := t.TempDir()
	backupRoot := filepath.Join(root, "backup")
	if err := os.MkdirAll(backupRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("backup_dir", backupRoot); err != nil {
		t.Fatal(err)
	}
	custom := `[{"name":"测试","path":"` + cacheDir + `","enabled":true}]`
	if err := st.SetSetting("cache_dirs_custom", custom); err != nil {
		t.Fatal(err)
	}
	newName := "foo-2.0-1-x86_64.pkg.tar.zst"
	if err := os.WriteFile(filepath.Join(cacheDir, newName), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 子目录备份
	n, errs := BackupCacheToSubdirectory(st, []string{newName, "missing.pkg.tar.zst"}, backupRoot, "snap")
	if n != 1 || len(errs) != 1 {
		t.Fatalf("子目录备份结果不符: n=%d errs=%v", n, errs)
	}
	if _, err := os.Stat(filepath.Join(backupRoot, "snap", newName)); err != nil {
		t.Fatalf("目标文件不存在: %v", err)
	}
	rec, _ := st.GetBackupSoftwareByFilename(newName)
	if rec == nil || rec.Pkgver != "2.0" || rec.Subdirectory == nil || *rec.Subdirectory != "snap" {
		t.Fatalf("备份记录不符: %+v", rec)
	}
	// 再次备份同名文件应刷新而非重复插入
	n, errs = BackupCacheToSubdirectory(st, []string{newName}, backupRoot, "snap")
	if n != 1 || len(errs) != 0 {
		t.Fatalf("重复备份失败: n=%d errs=%v", n, errs)
	}
	all, _ := st.GetAllBackupSoftware()
	if len(all) != 1 {
		t.Fatalf("同名文件不应重复插入: %d", len(all))
	}
	// 缓存中有更新版本 3.0，备份到已有位置应复制到最新记录所在子目录
	newer := "foo-3.0-1-x86_64.pkg.tar.zst"
	if err := os.WriteFile(filepath.Join(cacheDir, newer), []byte("newer"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, errs = BackupCacheToExisting(st, backupRoot)
	if n != 1 || len(errs) != 0 {
		t.Fatalf("备份到已有位置失败: n=%d errs=%v", n, errs)
	}
	if _, err := os.Stat(filepath.Join(backupRoot, "snap", newer)); err != nil {
		t.Fatalf("应复制到最新备份所在子目录: %v", err)
	}
	// 再执行一次无更新，不应复制
	n, _ = BackupCacheToExisting(st, backupRoot)
	if n != 0 {
		t.Fatalf("无更新版本不应复制: n=%d", n)
	}
}

func TestSudoersHelpers(t *testing.T) {
	rule := "/usr/bin/pacman -U /var/cache/pacman/pkg/*"
	line := "zxp ALL=(ALL) NOPASSWD: " + rule
	cmd := BuildSudoersAppendCommand(rule, line)
	want := `sudo sh -c 'grep -qF "/usr/bin/pacman -U /var/cache/pacman/pkg/*" /etc/sudoers.d/aur-helper-backup || printf "%s\n" "zxp ALL=(ALL) NOPASSWD: /usr/bin/pacman -U /var/cache/pacman/pkg/*" >> /etc/sudoers.d/aur-helper-backup; chmod 440 /etc/sudoers.d/aur-helper-backup'`
	if cmd != want {
		t.Fatalf("sudoers 命令模板不符:\n%s\nwant:\n%s", cmd, want)
	}
	if !strings.Contains(CacheCleanupRule, "/usr/bin/find /var/cache/pacman/pkg/ -mindepth 1 -delete") {
		t.Fatalf("缓存清理规则不符: %s", CacheCleanupRule)
	}
	if len(CacheCleanupArgs) != 6 || CacheCleanupArgs[1] != "/usr/bin/find" {
		t.Fatalf("缓存清理参数不符: %v", CacheCleanupArgs)
	}
	text := "User zxp may run the following commands:\n    (ALL) NOPASSWD: /usr/bin/find /var/cache/pacman/pkg/ -mindepth 1 -delete\n"
	if !HasNopasswdRule(text, CacheCleanupRule) {
		t.Fatal("应识别到 NOPASSWD 规则")
	}
	if HasNopasswdRule("    (ALL) /usr/bin/find /var/cache/pacman/pkg/ -mindepth 1 -delete\n", CacheCleanupRule) {
		t.Fatal("无 NOPASSWD 不应识别")
	}
	rules := BuildPacmanInstallRules("/tmp/backup")
	if !strings.Contains(rules, "/tmp/backup/*") || strings.Count(rules, "*") < 3 {
		t.Fatalf("应生成三层 * 规则: %s", rules)
	}
}
