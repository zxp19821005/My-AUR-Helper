// tests_cache_backup_test.go 覆盖 TEST_SEMANTICS T117–T123（cache/backup 表与 GitHub tags 缓存解析）。
package store

import (
	"testing"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

func hasCol(cols []string, name string) bool { return containsString(cols, name) }

func TestT117SchemaConsistencyBetweenCacheAndBackup(t *testing.T) {
	s := setupDB(t)
	cacheCols, err := s.getTableColumns("cache_software")
	if err != nil {
		t.Fatal(err)
	}
	backupCols, err := s.getTableColumns("backup_software")
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"id", "name", "filename", "epoch", "pkgrel", "arch", "full_path"} {
		if !hasCol(cacheCols, col) {
			t.Errorf("cache_software 缺少基础字段 %s", col)
		}
		if !hasCol(backupCols, col) {
			t.Errorf("backup_software 缺少基础字段 %s", col)
		}
	}
	for _, col := range []string{"pkgver", "cache_directory"} {
		if !hasCol(cacheCols, col) {
			t.Errorf("cache_software 缺少特有字段 %s", col)
		}
	}
	for _, col := range []string{"pkgver", "subdirectory"} {
		if !hasCol(backupCols, col) {
			t.Errorf("backup_software 缺少特有字段 %s", col)
		}
	}
}

func TestT118MigrateCacheSoftwareFromOldSchema(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(`CREATE TABLE cache_software (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		software_id     INTEGER NOT NULL DEFAULT 0,
		filename        TEXT NOT NULL,
		name            TEXT NOT NULL DEFAULT '',
		epoch           INTEGER NOT NULL DEFAULT 0,
		version         TEXT NOT NULL DEFAULT '',
		pkgrel          TEXT NOT NULL DEFAULT '1',
		arch            TEXT NOT NULL DEFAULT 'x86_64',
		size            INTEGER NOT NULL DEFAULT 0,
		source_dir      TEXT,
		cache_directory TEXT NOT NULL DEFAULT '',
		created_at      TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at      TEXT NOT NULL DEFAULT (datetime('now'))
	);
	INSERT INTO cache_software (software_id, filename, name, epoch, version, pkgrel, arch, size, source_dir, cache_directory)
	VALUES (0, 'foo-bin-1.0.0-1-x86_64.pkg.tar.zst', 'foo-bin', 0, '1.0.0', '1', 'x86_64', 2048, '系统缓存', '/var/cache/pacman/pkg');`); err != nil {
		t.Fatal(err)
	}
	if err := s.Initialize(); err != nil {
		t.Fatalf("迁移旧表失败: %v", err)
	}
	cols, _ := s.getTableColumns("cache_software")
	for _, col := range []string{"software_id", "size", "source_dir", "created_at", "updated_at", "version"} {
		if hasCol(cols, col) {
			t.Errorf("迁移后仍包含多余字段 %s", col)
		}
	}
	// 旧测试仅断言存在 name/pkgver 字段，未校验列顺序（schema.rs 中 pkgver 位于 filename 之后）
	if !hasCol(cols, "name") || !hasCol(cols, "pkgver") {
		t.Errorf("迁移后缺少 name/pkgver: %v", cols)
	}
	entries, err := s.GetAllCacheSoftware()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("旧数据应保留 1 条，实际 %d", len(entries))
	}
	e := entries[0]
	if e.Name != "foo-bin" || e.Pkgver != "1.0.0" ||
		e.FullPath != "/var/cache/pacman/pkg/foo-bin-1.0.0-1-x86_64.pkg.tar.zst" {
		t.Fatalf("迁移后数据异常: %+v", e)
	}
}

func TestT119MigrateBackupSoftwareFromOldSchema(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(`CREATE TABLE backup_software (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		filename     TEXT NOT NULL,
		epoch        INTEGER NOT NULL DEFAULT 0,
		pkgver       TEXT NOT NULL DEFAULT '',
		pkgrel       TEXT NOT NULL DEFAULT '1',
		arch         TEXT NOT NULL DEFAULT 'x86_64',
		subdirectory TEXT,
		full_path    TEXT NOT NULL DEFAULT '',
		created_at   TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at   TEXT NOT NULL DEFAULT (datetime('now'))
	);
	INSERT INTO backup_software (filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path, created_at, updated_at)
	VALUES ('foo-1.0.0-1-x86_64.pkg.tar.zst', 0, '1.0.0', '1', 'x86_64', 'sub', '/backup/sub/foo-1.0.0-1-x86_64.pkg.tar.zst', datetime('now'), datetime('now'));`); err != nil {
		t.Fatal(err)
	}
	if err := s.Initialize(); err != nil {
		t.Fatalf("迁移旧表失败: %v", err)
	}
	cols, _ := s.getTableColumns("backup_software")
	for _, col := range []string{"created_at", "updated_at"} {
		if hasCol(cols, col) {
			t.Errorf("迁移后仍包含 %s", col)
		}
	}
	if !hasCol(cols, "name") {
		t.Errorf("迁移后缺少 name: %v", cols)
	}
	entries, err := s.GetAllBackupSoftware()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("旧数据应保留 1 条，实际 %d", len(entries))
	}
	e := entries[0]
	if e.Pkgver != "1.0.0" || e.FullPath != "/backup/sub/foo-1.0.0-1-x86_64.pkg.tar.zst" {
		t.Fatalf("迁移后数据异常: %+v", e)
	}
}

func TestT120CacheEntriesPageLoadDataSource(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertCacheSoftware(&model.CacheSoftware{
		Name: "bar", Filename: "bar-2.0.0-1-x86_64.pkg.tar.zst",
		Pkgver: "2.0.0", Pkgrel: "1", Arch: "x86_64",
		CacheDirectory: "/var/cache/pacman/pkg",
		FullPath:       "/var/cache/pacman/pkg/bar-2.0.0-1-x86_64.pkg.tar.zst",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InsertCacheSoftware(&model.CacheSoftware{
		Name: "", Filename: "baz-git-r100.abcdef-1-any.pkg.tar.zst",
		Pkgver: "r100.abcdef", Pkgrel: "1", Arch: "any",
		CacheDirectory: "/var/cache/pacman/pkg",
		FullPath:       "/var/cache/pacman/pkg/baz-git-r100.abcdef-1-any.pkg.tar.zst",
	}); err != nil {
		t.Fatal(err)
	}
	entries, err := s.GetAllCacheEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("应返回 2 条，实际 %d", len(entries))
	}
	var foundBar, foundBaz bool
	for _, e := range entries {
		if e.Pkgname == "bar" {
			foundBar = true
			if e.Pkgver != "2.0.0" || e.FullPath != "/var/cache/pacman/pkg/bar-2.0.0-1-x86_64.pkg.tar.zst" {
				t.Errorf("bar 字段异常: %+v", e)
			}
		}
		if e.Pkgname == "baz-git" {
			foundBaz = true
		}
	}
	if !foundBar || !foundBaz {
		t.Fatalf("包名解析异常: %+v", entries)
	}
}

func TestT121ClearCacheSoftwareThenReloadEmpty(t *testing.T) {
	s := setupDB(t)
	if _, err := s.InsertCacheSoftware(&model.CacheSoftware{
		Name: "qux", Filename: "qux-1.0-1-x86_64.pkg.tar.zst",
		Pkgver: "1.0", Pkgrel: "1", Arch: "x86_64",
		CacheDirectory: "/tmp/cache", FullPath: "/tmp/cache/qux-1.0-1-x86_64.pkg.tar.zst",
	}); err != nil {
		t.Fatal(err)
	}
	entries, _ := s.GetAllCacheEntries()
	if len(entries) != 1 {
		t.Fatalf("初始应有 1 条，实际 %d", len(entries))
	}
	removed, err := s.ClearCacheSoftware()
	if err != nil || removed != 1 {
		t.Fatalf("ClearCacheSoftware = (%d,%v), want (1,nil)", removed, err)
	}
	entries, _ = s.GetAllCacheEntries()
	if len(entries) != 0 {
		t.Fatalf("清空后应为空，实际 %d", len(entries))
	}
}

func TestT112ToT116RecomputeVersionFromTags(t *testing.T) {
	regex := func(s string) *string { return &s }

	// T112 使用捕获组
	tags := []string{"yuanbao2.94.0", "gtbc-1.1.3", "gtbc-1.0.0"}
	if got := RecomputeVersionFromTags(tags, regex(`gtbc-(\d+\.\d+\.\d+)`)); got == nil || *got != "1.1.3" {
		t.Errorf("T112 = %v, want 1.1.3", got)
	}

	// T113 无捕获组取整段匹配
	if got := RecomputeVersionFromTags([]string{"yuanbao2.94.0", "gtbc-1.1.3"}, regex(`gtbc-\d+\.\d+\.\d+`)); got == nil || *got != "gtbc-1.1.3" {
		t.Errorf("T113 = %v, want gtbc-1.1.3", got)
	}

	// T114 无命中/非法正则 -> nil；nil 正则取首 tag；空 tags -> nil
	multi := []string{"workbuddy-5.11.6", "tenvideo-v11.178.5334.0"}
	if got := RecomputeVersionFromTags(multi, regex(`gtbc-(\d+\.\d+\.\d+)`)); got != nil {
		t.Errorf("T114 无命中应返回 nil，实际 %v", *got)
	}
	if got := RecomputeVersionFromTags(multi, regex(`[bad`)); got != nil {
		t.Errorf("T114 非法正则应返回 nil，实际 %v", *got)
	}
	if got := RecomputeVersionFromTags(multi, nil); got == nil || *got != "workbuddy-5.11.6" {
		t.Errorf("T114 无正则应取首 tag，实际 %v", got)
	}
	if got := RecomputeVersionFromTags(nil, regex(`gtbc-\d+`)); got != nil {
		t.Errorf("T114 空 tags 应返回 nil，实际 %v", *got)
	}

	// T115 asset 正则对 tag 名零命中
	assetTags := []string{"v2026.12.7-canary.907", "v0.27.5-beta.5", "v0.27.4"}
	if got := RecomputeVersionFromTags(assetTags, regex(`affine-([^-]+-stable)-linux-x64\.deb`)); got != nil {
		t.Errorf("T115 asset 正则应返回 nil，实际 %v", *got)
	}

	// T116 多应用仓库各自正则
	multiApps := []string{"workbuddy-5.11.6", "tenvideo-v11.178.5334.0", "omofun-2.0.5"}
	if got := RecomputeVersionFromTags(multiApps, regex(`tenvideo-v(\d+(?:\.\d+)+)`)); got == nil || *got != "11.178.5334.0" {
		t.Errorf("T116 tenvideo 正则异常: %v", got)
	}
	if got := RecomputeVersionFromTags(multiApps, regex(`omofun-(\d+\.\d+\.\d+)`)); got == nil || *got != "2.0.5" {
		t.Errorf("T116 omofun 正则异常: %v", got)
	}

	// DecodeTags 兼容两种格式
	if tags := DecodeTags(`{"tags":["v1","v2"],"releases":[]}`); len(tags) != 2 || tags[0] != "v1" {
		t.Errorf("DecodeTags 对象格式异常: %v", tags)
	}
	if tags := DecodeTags(`["v1","v2"]`); len(tags) != 2 || tags[1] != "v2" {
		t.Errorf("DecodeTags 扁平数组格式异常: %v", tags)
	}
}

func TestT122GetCacheReturnsNoneWhenNoRow(t *testing.T) {
	s := setupDB(t)
	got, err := s.GetCache("no-such-owner", "no-such-repo")
	if err != nil {
		t.Fatalf("无缓存记录不得返回数据库错误: %v", err)
	}
	if got != nil {
		t.Fatalf("无记录应返回 nil，实际 %+v", got)
	}
}

func TestT123GetCacheReturnsRowAfterUpsert(t *testing.T) {
	s := setupDB(t)
	if err := s.UpsertCache("some-owner", "some-repo", 3, `{"tags":["v1","v2","v3"]}`, nil); err != nil {
		t.Fatal(err)
	}
	row, err := s.GetCache("some-owner", "some-repo")
	if err != nil || row == nil {
		t.Fatalf("应查到刚写入的缓存: row=%v err=%v", row, err)
	}
	if row.TagCount != 3 {
		t.Errorf("tag_count = %d, want 3", row.TagCount)
	}
	if row.CachedVersion != nil {
		t.Errorf("cached_version 应为 nil，实际 %v", *row.CachedVersion)
	}
}
