// legacy_compat_test.go 用 legacy-db 旧库快照验证 P1 迁移与查询兼容性（只读副本）。
package store

import (
	"compress/gzip"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// copyLegacySnapshot 解压旧库快照到临时目录；快照不存在时跳过测试。
func copyLegacySnapshot(t *testing.T) string {
	t.Helper()
	gzPath := filepath.Join("..", "..", "legacy-db", "my_aur_helper.db.gz")
	f, err := os.Open(gzPath)
	if os.IsNotExist(err) {
		t.Skip("未找到 legacy-db/my_aur_helper.db.gz，跳过旧库兼容验证")
	}
	if err != nil {
		t.Fatalf("打开旧库快照失败: %v", err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("读取 gzip 失败: %v", err)
	}
	defer zr.Close()
	dst := filepath.Join(t.TempDir(), "my_aur_helper.db")
	out, err := os.Create(dst)
	if err != nil {
		t.Fatalf("创建临时数据库失败: %v", err)
	}
	if _, err := io.Copy(out, zr); err != nil {
		out.Close()
		t.Fatalf("解压旧库失败: %v", err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("关闭临时数据库失败: %v", err)
	}
	return dst
}

func queryInt(t *testing.T, db *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatalf("查询失败 %q: %v", q, err)
	}
	return n
}

func TestLegacyDatabaseCompatibility(t *testing.T) {
	dbPath := copyLegacySnapshot(t)
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("打开旧库失败: %v", err)
	}
	defer s.Close()

	// 迁移前：记录关键表基数与 is_outdated 分布
	beforeSW := queryInt(t, s.db, "SELECT COUNT(*) FROM software_info")
	beforeAur := queryInt(t, s.db, "SELECT COUNT(*) FROM aur_info")
	beforeUp := queryInt(t, s.db, "SELECT COUNT(*) FROM upstream_info")
	beforeOutdated := queryInt(t, s.db, "SELECT COUNT(*) FROM software_info WHERE is_outdated=1")

	if err := s.Initialize(); err != nil {
		t.Fatalf("旧库 Initialize 迁移失败: %v", err)
	}

	// 迁移后：行数不得丢失
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM software_info"); got != beforeSW {
		t.Errorf("software_info 行数变化: %d -> %d", beforeSW, got)
	}
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM aur_info"); got != beforeAur {
		t.Errorf("aur_info 行数变化: %d -> %d", beforeAur, got)
	}
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM upstream_info"); got != beforeUp {
		t.Errorf("upstream_info 行数变化: %d -> %d", beforeUp, got)
	}
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM software_info WHERE is_outdated=1"); got != beforeOutdated {
		t.Errorf("is_outdated=1 数量变化: %d -> %d", beforeOutdated, got)
	}
	// 旧库快照基线（P0 已验证 2030 条）
	if beforeSW != 2030 {
		t.Errorf("旧库快照 software_info 应为 2030 条，实际 %d", beforeSW)
	}

	// 列表视图：条目数、字段可完整扫描
	entries, err := s.GetSoftwareListEntries()
	if err != nil {
		t.Fatalf("GetSoftwareListEntries 失败: %v", err)
	}
	if len(entries) != beforeSW {
		t.Fatalf("列表条目数 = %d, want %d", len(entries), beforeSW)
	}
	outdated := 0
	for _, e := range entries {
		if e.Pkgname == "" {
			t.Fatal("列表条目 pkgname 为空")
		}
		if e.IsOutdated {
			outdated++
		}
	}
	if outdated != beforeOutdated {
		t.Errorf("列表 is_outdated 数量 = %d, want %d", outdated, beforeOutdated)
	}

	// 全量软件记录：language_id JSON 解析不报错
	all, err := s.GetAllSoftware()
	if err != nil {
		t.Fatalf("GetAllSoftware 失败: %v", err)
	}
	if len(all) != beforeSW {
		t.Errorf("GetAllSoftware 条目数 = %d, want %d", len(all), beforeSW)
	}

	// 抽样核对字段与 raw SQL 一致
	var rawPkgname string
	if err := s.db.QueryRow(
		"SELECT s.pkgname FROM software_info s JOIN aur_info a USING(software_id) " +
			"JOIN upstream_info u USING(software_id) WHERE s.is_outdated=1 ORDER BY s.pkgname LIMIT 1",
	).Scan(&rawPkgname); err != nil {
		t.Fatalf("查询抽样记录失败: %v", err)
	}
	entry, err := s.GetSoftwareListEntry(rawPkgname)
	if err != nil || entry == nil {
		t.Fatalf("GetSoftwareListEntry(%s) = (%v,%v)", rawPkgname, entry, err)
	}
	if entry.AurVersion == nil || entry.UpstreamVersion == nil || !entry.IsOutdated {
		t.Errorf("抽样条目字段不完整: %+v", entry)
	}

	// 其余表读取
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM backup_software"); got != 514 {
		t.Errorf("backup_software 行数 = %d, want 514", got)
	}
	backups, err := s.GetAllBackupEntries()
	if err != nil || len(backups) != 514 {
		t.Errorf("GetAllBackupEntries = (%d,%v), want 514", len(backups), err)
	}
	caches, err := s.GetAllCacheEntries()
	if err != nil || len(caches) != 1 {
		t.Errorf("GetAllCacheEntries = (%d,%v), want 1", len(caches), err)
	}
	if got := queryInt(t, s.db, "SELECT COUNT(*) FROM github_tag_cache"); got != 1213 {
		t.Errorf("github_tag_cache 行数 = %d, want 1213", got)
	}
	tagCaches, err := s.ListAllCaches()
	if err != nil || len(tagCaches) != 1213 {
		t.Errorf("ListAllCaches = (%d,%v), want 1213", len(tagCaches), err)
	}
	settings, err := s.GetAllSettings()
	if err != nil || len(settings) < 43 {
		t.Errorf("GetAllSettings = (%d,%v), want >=43", len(settings), err)
	}
}
