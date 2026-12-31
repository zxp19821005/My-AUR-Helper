// github_tag_cache.go 实现 github_tag_cache 表读写与 TTL 管理。
package store

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// DefaultCacheTTLSeconds 默认缓存失效时间（秒，24h）。
const DefaultCacheTTLSeconds int64 = 86400

// GetCacheTTLSeconds 读取 settings.github_cache_ttl，缺失或非法回落 86400。
func (s *Store) GetCacheTTLSeconds() (int64, error) {
	var raw string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = 'github_cache_ttl'").Scan(&raw)
	if err != nil {
		return DefaultCacheTTLSeconds, nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return v, nil
	}
	return DefaultCacheTTLSeconds, nil
}

// GetCache 查询单条缓存（不检查 TTL）；无记录返回 (nil, nil)。
func (s *Store) GetCache(owner, repo string) (*model.GitHubTagCache, error) {
	var row model.GitHubTagCache
	var cached sql.NullString
	err := s.db.QueryRow(
		`SELECT owner, repo, last_synced_at, tag_count, data_json, cached_version
		 FROM github_tag_cache WHERE owner = ?1 AND repo = ?2`, owner, repo,
	).Scan(&row.Owner, &row.Repo, &row.LastSyncedAt, &row.TagCount, &row.DataJSON, &cached)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if cached.Valid {
		row.CachedVersion = &cached.String
	}
	return &row, nil
}

// ListAllCaches 批量查询所有缓存（按 last_synced_at 降序）。
func (s *Store) ListAllCaches() ([]model.GitHubTagCache, error) {
	rows, err := s.db.Query(
		`SELECT owner, repo, last_synced_at, tag_count, data_json, cached_version
		 FROM github_tag_cache ORDER BY last_synced_at DESC`)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.GitHubTagCache
	for rows.Next() {
		var row model.GitHubTagCache
		var cached sql.NullString
		if err := rows.Scan(&row.Owner, &row.Repo, &row.LastSyncedAt, &row.TagCount, &row.DataJSON, &cached); err != nil {
			return nil, dbErr(err)
		}
		if cached.Valid {
			row.CachedVersion = &cached.String
		}
		out = append(out, row)
	}
	return out, dbErr(rows.Err())
}

// UpsertCache 写入或更新缓存（last_synced_at 使用当前 Unix 秒）。
func (s *Store) UpsertCache(owner, repo string, tagCount int, dataJSON string, cachedVersion *string) error {
	_, err := s.db.Exec(
		`INSERT INTO github_tag_cache (owner, repo, last_synced_at, tag_count, data_json, cached_version)
		 VALUES (?1, ?2, unixepoch(), ?3, ?4, ?5)
		 ON CONFLICT(owner, repo) DO UPDATE SET
			last_synced_at = excluded.last_synced_at,
			tag_count = excluded.tag_count,
			data_json = excluded.data_json,
			cached_version = excluded.cached_version`,
		owner, repo, tagCount, dataJSON, cachedVersion,
	)
	return dbErr(err)
}

// DeleteCache 删除单条缓存。
func (s *Store) DeleteCache(owner, repo string) error {
	_, err := s.db.Exec("DELETE FROM github_tag_cache WHERE owner = ?1 AND repo = ?2", owner, repo)
	return dbErr(err)
}

// ClearExpiredCaches 清除所有过期缓存（last_synced_at < now - ttl），返回删除条数。
func (s *Store) ClearExpiredCaches() (int64, error) {
	ttl, err := s.GetCacheTTLSeconds()
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Unix() - ttl
	res, err := s.db.Exec("DELETE FROM github_tag_cache WHERE last_synced_at < ?1", cutoff)
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// ClearAllCaches 清除全部缓存，返回删除条数。
func (s *Store) ClearAllCaches() (int64, error) {
	res, err := s.db.Exec("DELETE FROM github_tag_cache")
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// CacheCount 统计缓存条目总数。
func (s *Store) CacheCount() (int64, error) {
	var count int64
	err := s.db.QueryRow("SELECT COUNT(*) FROM github_tag_cache").Scan(&count)
	return count, dbErr(err)
}
