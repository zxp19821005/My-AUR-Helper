// migrations_github.go 负责移除旧 logs 表与补齐 github_tag_cache 表结构。
package store

func (s *Store) migrateDropLogsTable() error {
	exists, err := s.tableExists("logs")
	if err != nil || !exists {
		return err
	}
	_, err = s.db.Exec("DROP TABLE IF EXISTS logs")
	return dbErr(err)
}

func (s *Store) migrateGithubTagCache() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS github_tag_cache (
		owner            TEXT NOT NULL,
		repo             TEXT NOT NULL,
		last_synced_at   INTEGER NOT NULL,
		tag_count        INTEGER NOT NULL DEFAULT 0,
		data_json        TEXT NOT NULL DEFAULT '',
		cached_version   TEXT DEFAULT NULL,
		PRIMARY KEY (owner, repo)
	);`); err != nil {
		return dbErr(err)
	}
	// 兼容旧表：补加 cached_version 列（失败忽略）
	_, _ = s.db.Exec("ALTER TABLE github_tag_cache ADD COLUMN cached_version TEXT DEFAULT NULL;")
	return nil
}
