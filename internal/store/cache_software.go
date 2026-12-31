// cache_software.go 实现 cache_software 表的读写与列表条目解析。
package store

import (
	"database/sql"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// extractPkgname 从文件名解析包名（去掉版本号、pkgrel、arch 后缀）。
func extractPkgname(filename string) string {
	base := strings.TrimSuffix(filename, ".pkg.tar.zst")
	last := strings.LastIndex(base, "-")
	if last < 0 {
		return base
	}
	rest := base[:last]
	second := strings.LastIndex(rest, "-")
	if second < 0 {
		return base
	}
	nameVer := rest[:second]
	if pos := strings.LastIndex(nameVer, "-"); pos >= 0 {
		return nameVer[:pos]
	}
	return nameVer
}

// InsertCacheSoftware 插入缓存记录并返回新 ID。
func (s *Store) InsertCacheSoftware(cs *model.CacheSoftware) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO cache_software (name, filename, epoch, pkgver, pkgrel, arch, cache_directory, full_path)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)`,
		cs.Name, cs.Filename, cs.Epoch, cs.Pkgver, cs.Pkgrel, cs.Arch, cs.CacheDirectory, cs.FullPath,
	)
	if err != nil {
		return 0, dbErr(err)
	}
	id, err := res.LastInsertId()
	return id, dbErr(err)
}

// GetAllCacheSoftware 获取所有缓存记录（原始，按 name, pkgver 排序）。
func (s *Store) GetAllCacheSoftware() ([]model.CacheSoftware, error) {
	rows, err := s.db.Query(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, cache_directory, full_path
		 FROM cache_software ORDER BY name, pkgver`)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var items []model.CacheSoftware
	for rows.Next() {
		var cs model.CacheSoftware
		if err := rows.Scan(&cs.ID, &cs.Name, &cs.Filename, &cs.Epoch, &cs.Pkgver,
			&cs.Pkgrel, &cs.Arch, &cs.CacheDirectory, &cs.FullPath); err != nil {
			return nil, dbErr(err)
		}
		items = append(items, cs)
	}
	return items, dbErr(rows.Err())
}

// GetAllCacheEntries 获取所有缓存列表条目；name 为空时从文件名解析 pkgname。
func (s *Store) GetAllCacheEntries() ([]model.CacheSoftwareEntry, error) {
	items, err := s.GetAllCacheSoftware()
	if err != nil {
		return nil, err
	}
	out := make([]model.CacheSoftwareEntry, 0, len(items))
	for _, e := range items {
		pkgname := e.Name
		if pkgname == "" {
			pkgname = extractPkgname(e.Filename)
		}
		out = append(out, model.CacheSoftwareEntry{
			ID: e.ID, Pkgname: pkgname, Filename: e.Filename, Epoch: e.Epoch,
			Pkgver: e.Pkgver, Pkgrel: e.Pkgrel, Arch: e.Arch,
			CacheDirectory: e.CacheDirectory, FullPath: e.FullPath,
		})
	}
	return out, nil
}

// ClearCacheSoftware 清空缓存表并重置自增 ID，返回删除的记录数。
func (s *Store) ClearCacheSoftware() (int, error) {
	res, err := s.db.Exec("DELETE FROM cache_software")
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := res.RowsAffected()
	_, _ = s.db.Exec("DELETE FROM sqlite_sequence WHERE name='cache_software'")
	return int(n), nil
}

// DeleteCacheSoftware 删除单条缓存记录。
func (s *Store) DeleteCacheSoftware(id int64) error {
	_, err := s.db.Exec("DELETE FROM cache_software WHERE id=?1", id)
	return dbErr(err)
}

// DeleteCacheSoftwareBatch 批量删除缓存记录，返回删除条数。
func (s *Store) DeleteCacheSoftwareBatch(ids []int64) (int, error) {
	count := 0
	for _, id := range ids {
		if _, err := s.db.Exec("DELETE FROM cache_software WHERE id=?1", id); err != nil {
			return count, dbErr(err)
		}
		count++
	}
	return count, nil
}

// GetCacheSoftwareByFilename 按文件名查找缓存记录；不存在返回 (nil, nil)。
func (s *Store) GetCacheSoftwareByFilename(filename string) (*model.CacheSoftware, error) {
	var cs model.CacheSoftware
	err := s.db.QueryRow(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, cache_directory, full_path
		 FROM cache_software WHERE filename=?1`, filename,
	).Scan(&cs.ID, &cs.Name, &cs.Filename, &cs.Epoch, &cs.Pkgver, &cs.Pkgrel, &cs.Arch, &cs.CacheDirectory, &cs.FullPath)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &cs, nil
}

// GetCacheDirectories 获取所有不重复的缓存目录。
func (s *Store) GetCacheDirectories() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT cache_directory FROM cache_software
		 WHERE cache_directory IS NOT NULL AND cache_directory != '' ORDER BY cache_directory`)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var dir string
		if err := rows.Scan(&dir); err != nil {
			return nil, dbErr(err)
		}
		out = append(out, dir)
	}
	return out, dbErr(rows.Err())
}

// GetCacheEntriesByPkgname 按包名查询缓存记录（name 精确或 filename 前缀匹配）。
func (s *Store) GetCacheEntriesByPkgname(pkgname string) ([]model.CacheSoftwareEntry, error) {
	rows, err := s.db.Query(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, cache_directory, full_path
		 FROM cache_software WHERE name = ?1 OR filename LIKE ?2 ORDER BY filename`,
		pkgname, pkgname+"%-",
	)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.CacheSoftwareEntry
	for rows.Next() {
		var e model.CacheSoftwareEntry
		var name string
		if err := rows.Scan(&e.ID, &name, &e.Filename, &e.Epoch, &e.Pkgver, &e.Pkgrel,
			&e.Arch, &e.CacheDirectory, &e.FullPath); err != nil {
			return nil, dbErr(err)
		}
		if name == "" {
			e.Pkgname = extractPkgname(e.Filename)
		} else {
			e.Pkgname = name
		}
		out = append(out, e)
	}
	return out, dbErr(rows.Err())
}
