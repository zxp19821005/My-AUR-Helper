// store.go 负责打开 SQLite 数据库并完成建表/迁移/默认数据初始化。
package store

import (
	"database/sql"
	"fmt"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	_ "modernc.org/sqlite"
)

// Store 包装数据库连接（单连接池，语义与旧版单连接 Mutex 等价）。
type Store struct {
	db *sql.DB
}

// Open 打开或创建数据库文件并设置 PRAGMA。
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, dbErr(err)
	}
	// 单连接：避免 :memory: 多连接隔离，并保持 SQLite 写串行语义。
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;"); err != nil {
		db.Close()
		return nil, dbErr(err)
	}
	return &Store{db: db}, nil
}

// Initialize 初始化数据库：建表 → 迁移 → 填充默认数据。
func (s *Store) Initialize() error {
	if err := s.createTables(); err != nil {
		return err
	}
	steps := []func() error{
		s.migrateAurInfo,
		s.migrateSoftwareInfo,
		s.migrateUpstreamInfo,
		s.migrateEnumLicenses,
		s.migrateEnumProgrammingLanguages,
		s.migrateBackupSoftware,
		s.migrateCacheSoftware,
		s.migrateProxies,
		s.migrateDropLogsTable,
		s.migrateGithubTagCache,
		s.seedDefaults,
		s.RecomputeAllLanguages,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB 返回底层连接（供测试或需要自定义查询的调用方使用）。
func (s *Store) DB() *sql.DB { return s.db }

// dbErr 将底层数据库错误包装为统一 AppError（DATABASE_ERROR）。
func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := apperr.As(err); ok {
		return err
	}
	return apperr.New(apperr.CodeDatabaseError, err.Error())
}

// getAllowedTables 是列查询白名单（防 SQL 注入）。
var allowedTables = map[string]bool{
	"software_info":              true,
	"aur_info":                   true,
	"upstream_info":              true,
	"proxies_info":               true,
	"backup_software":            true,
	"cache_software":             true,
	"settings":                   true,
	"enum_licenses":              true,
	"enum_programming_languages": true,
	"proxies_test":               true,
}

// getTableColumns 返回指定表的列名列表（仅允许白名单表）。
func (s *Store) getTableColumns(table string) ([]string, error) {
	if !allowedTables[table] {
		return nil, apperr.Newf(apperr.CodeDatabaseError, "不允许查询表 '%s' 的列信息", table)
	}
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, dbErr(err)
		}
		cols = append(cols, name)
	}
	return cols, dbErr(rows.Err())
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

// tableExists 判断表是否存在。
func (s *Store) tableExists(table string) (bool, error) {
	var count int
	err := s.db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table,
	).Scan(&count)
	if err != nil {
		return false, dbErr(err)
	}
	return count > 0, nil
}
