// migrations_other.go 负责备份/缓存与代理表的迁移。
package store

func (s *Store) migrateBackupSoftware() error {
	exists, err := s.tableExists("backup_software")
	if err != nil || !exists {
		return err
	}
	cols, err := s.getTableColumns("backup_software")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	if !has("software_id") && has("name") && has("pkgver") && has("full_path") && !has("created_at") && !has("updated_at") {
		return nil
	}
	subdirExpr := "''"
	if has("subdirectory") {
		subdirExpr = "subdirectory"
	}
	fullPathExpr := "full_path"
	if !has("full_path") {
		fullPathExpr = "CASE WHEN " + subdirExpr + " IS NOT NULL AND " + subdirExpr + " != '' THEN " + subdirExpr + " || '/' || filename ELSE filename END"
	}
	pkgverExpr := "''"
	if has("pkgver") {
		pkgverExpr = "pkgver"
	}
	nameExpr := "''"
	if has("name") {
		nameExpr = "name"
	}
	insertSQL := "INSERT INTO backup_software_new (id, name, filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path) " +
		"SELECT id, " + nameExpr + ", filename, epoch, " + pkgverExpr + ", pkgrel, arch, " + subdirExpr + ", " + fullPathExpr + " FROM backup_software;"
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		"DROP TABLE IF EXISTS backup_software_new;",
		`CREATE TABLE backup_software_new (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			name         TEXT NOT NULL DEFAULT '',
			filename     TEXT NOT NULL,
			epoch        INTEGER NOT NULL DEFAULT 0,
			pkgver       TEXT NOT NULL DEFAULT '',
			pkgrel       TEXT NOT NULL DEFAULT '1',
			arch         TEXT NOT NULL DEFAULT 'x86_64',
			subdirectory TEXT,
			full_path    TEXT NOT NULL DEFAULT ''
		);`,
		insertSQL,
		"DROP TABLE backup_software;",
		"ALTER TABLE backup_software_new RENAME TO backup_software;",
		"CREATE INDEX IF NOT EXISTS idx_backup_software_filename ON backup_software(filename);",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateCacheSoftware() error {
	exists, err := s.tableExists("cache_software")
	if err != nil || !exists {
		return err
	}
	cols, err := s.getTableColumns("cache_software")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	allOK := has("name") && has("pkgver") && has("full_path") &&
		!has("software_id") && !has("size") && !has("source_dir") &&
		!has("created_at") && !has("updated_at") && !has("version")
	var fkCount int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('cache_software')").Scan(&fkCount)
	if allOK && fkCount == 0 {
		return nil
	}
	nameExpr := "''"
	if has("name") {
		nameExpr = "name"
	}
	pkgverExpr := "''"
	if has("pkgver") {
		pkgverExpr = "pkgver"
	} else if has("version") {
		pkgverExpr = "version"
	}
	fullPathExpr := "full_path"
	if !has("full_path") {
		fullPathExpr = "CASE WHEN cache_directory != '' THEN cache_directory || '/' || filename ELSE filename END"
	}
	insertSQL := "INSERT INTO cache_software_new (id, name, filename, epoch, pkgver, pkgrel, arch, cache_directory, full_path) " +
		"SELECT id, " + nameExpr + ", filename, epoch, " + pkgverExpr + ", pkgrel, arch, cache_directory, " + fullPathExpr + " FROM cache_software;"
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		"DROP TABLE IF EXISTS cache_software_new;",
		`CREATE TABLE cache_software_new (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			name            TEXT NOT NULL DEFAULT '',
			filename        TEXT NOT NULL,
			epoch           INTEGER NOT NULL DEFAULT 0,
			pkgver          TEXT NOT NULL DEFAULT '',
			pkgrel          TEXT NOT NULL DEFAULT '1',
			arch            TEXT NOT NULL DEFAULT 'x86_64',
			cache_directory TEXT NOT NULL DEFAULT '',
			full_path       TEXT NOT NULL DEFAULT ''
		);`,
		insertSQL,
		"DROP TABLE cache_software;",
		"ALTER TABLE cache_software_new RENAME TO cache_software;",
		"CREATE INDEX IF NOT EXISTS idx_cache_software_name ON cache_software(name);",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateProxies() error {
	if err := s.migrateProxiesInfo(); err != nil {
		return err
	}
	return s.migrateProxiesTest()
}

func (s *Store) migrateProxiesInfo() error {
	exists, err := s.tableExists("proxies_info")
	if err != nil || !exists {
		return err
	}
	cols, err := s.getTableColumns("proxies_info")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	if has("proxy_name") && has("proxy_type") && has("url") && has("is_active") && has("strip_target_protocol") {
		return nil
	}
	expr := func(cond bool, col, fallback string) string {
		if cond {
			return col
		}
		return fallback
	}
	insertSQL := "INSERT INTO proxies_info_new (proxy_id, proxy_name, proxy_type, url, is_active, strip_target_protocol) SELECT proxy_id, " +
		expr(has("proxy_name"), "proxy_name", "''") + ", " +
		expr(has("proxy_type"), "proxy_type", "'download'") + ", " +
		expr(has("url"), "url", "''") + ", " +
		expr(has("is_active"), "is_active", "1") + ", " +
		expr(has("strip_target_protocol"), "strip_target_protocol", "0") + " FROM proxies_info;"
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		"DROP TABLE IF EXISTS proxies_info_new;",
		`CREATE TABLE proxies_info_new (
			proxy_id    INTEGER PRIMARY KEY AUTOINCREMENT,
			proxy_name  TEXT NOT NULL,
			proxy_type  TEXT NOT NULL DEFAULT 'download',
			url         TEXT NOT NULL UNIQUE,
			is_active   INTEGER NOT NULL DEFAULT 1,
			strip_target_protocol INTEGER NOT NULL DEFAULT 0
		);`,
		insertSQL,
		"DROP TABLE proxies_info;",
		"ALTER TABLE proxies_info_new RENAME TO proxies_info;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateProxiesTest() error {
	exists, err := s.tableExists("proxies_test")
	if err != nil || !exists {
		return err
	}
	cols, err := s.getTableColumns("proxies_test")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	if has("proxy_id") && has("test_time") && has("avg_latency") && has("success_count") &&
		has("fail_count") && has("last_test_status") {
		return nil
	}
	expr := func(cond bool, col, fallback string) string {
		if cond {
			return col
		}
		return fallback
	}
	insertSQL := "INSERT INTO proxies_test_new (id, proxy_id, test_time, avg_latency, success_count, fail_count, last_test_status) SELECT id, " +
		expr(has("proxy_id"), "proxy_id", "0") + ", " +
		expr(has("test_time"), "test_time", "datetime('now')") + ", " +
		expr(has("avg_latency"), "avg_latency", "NULL") + ", " +
		expr(has("success_count"), "success_count", "0") + ", " +
		expr(has("fail_count"), "fail_count", "0") + ", " +
		expr(has("last_test_status"), "last_test_status", "CASE WHEN avg_latency IS NOT NULL THEN 'success' ELSE 'fail' END") +
		" FROM proxies_test;"
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		"DROP TABLE IF EXISTS proxies_test_new;",
		`CREATE TABLE proxies_test_new (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			proxy_id      INTEGER NOT NULL,
			test_time     TEXT,
			avg_latency   INTEGER,
			success_count INTEGER NOT NULL DEFAULT 0,
			fail_count    INTEGER NOT NULL DEFAULT 0,
			last_test_status TEXT,
			FOREIGN KEY (proxy_id) REFERENCES proxies_info(proxy_id) ON DELETE CASCADE
		);`,
		insertSQL,
		"DROP TABLE proxies_test;",
		"ALTER TABLE proxies_test_new RENAME TO proxies_test;",
		"CREATE INDEX IF NOT EXISTS idx_proxies_test_proxy ON proxies_test(proxy_id);",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}
