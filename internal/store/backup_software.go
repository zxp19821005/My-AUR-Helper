// backup_software.go 实现 backup_software 表的读写与列表条目解析。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// InsertBackupSoftware 插入备份记录并返回新 ID。
func (s *Store) InsertBackupSoftware(bs *model.BackupSoftware) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO backup_software (name, filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)`,
		bs.Name, bs.Filename, bs.Epoch, bs.Pkgver, bs.Pkgrel, bs.Arch, bs.Subdirectory, bs.FullPath,
	)
	if err != nil {
		return 0, dbErr(err)
	}
	id, err := res.LastInsertId()
	return id, dbErr(err)
}

// GetAllBackupSoftware 获取所有备份记录（按 filename 排序）。
func (s *Store) GetAllBackupSoftware() ([]model.BackupSoftware, error) {
	rows, err := s.db.Query(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path
		 FROM backup_software ORDER BY filename`)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var items []model.BackupSoftware
	for rows.Next() {
		var bs model.BackupSoftware
		var subdir sql.NullString
		if err := rows.Scan(&bs.ID, &bs.Name, &bs.Filename, &bs.Epoch, &bs.Pkgver,
			&bs.Pkgrel, &bs.Arch, &subdir, &bs.FullPath); err != nil {
			return nil, dbErr(err)
		}
		if subdir.Valid {
			bs.Subdirectory = &subdir.String
		}
		items = append(items, bs)
	}
	return items, dbErr(rows.Err())
}

// GetAllBackupEntries 获取所有备份条目（含从文件名解析的 pkgname）。
func (s *Store) GetAllBackupEntries() ([]model.BackupSoftwareEntry, error) {
	items, err := s.GetAllBackupSoftware()
	if err != nil {
		return nil, err
	}
	out := make([]model.BackupSoftwareEntry, 0, len(items))
	for _, e := range items {
		out = append(out, model.BackupSoftwareEntry{
			ID: e.ID, Pkgname: extractPkgname(e.Filename), Name: e.Name,
			Filename: e.Filename, Epoch: e.Epoch, Pkgver: e.Pkgver, Pkgrel: e.Pkgrel,
			Arch: e.Arch, Subdirectory: e.Subdirectory, FullPath: e.FullPath,
		})
	}
	return out, nil
}

// RefreshBackupSoftwareParsed 刷新备份记录中从文件名解析的字段。
func (s *Store) RefreshBackupSoftwareParsed(id int64, bs *model.BackupSoftware) error {
	_, err := s.db.Exec(
		`UPDATE backup_software SET name=?1, epoch=?2, pkgver=?3, pkgrel=?4, arch=?5,
			subdirectory=?6, full_path=?7 WHERE id=?8`,
		bs.Name, bs.Epoch, bs.Pkgver, bs.Pkgrel, bs.Arch, bs.Subdirectory, bs.FullPath, id,
	)
	return dbErr(err)
}

// ClearBackupSoftware 清空备份表并重置自增 ID，返回删除记录数。
func (s *Store) ClearBackupSoftware() (int, error) {
	res, err := s.db.Exec("DELETE FROM backup_software")
	if err != nil {
		return 0, dbErr(err)
	}
	n, _ := res.RowsAffected()
	_, _ = s.db.Exec("DELETE FROM sqlite_sequence WHERE name='backup_software'")
	return int(n), nil
}

// DeleteBackupSoftware 删除单条备份记录。
func (s *Store) DeleteBackupSoftware(id int64) error {
	_, err := s.db.Exec("DELETE FROM backup_software WHERE id=?1", id)
	return dbErr(err)
}

// DeleteBackupSoftwareBatch 批量删除备份记录，返回删除条数。
func (s *Store) DeleteBackupSoftwareBatch(ids []int64) (int, error) {
	count := 0
	for _, id := range ids {
		if _, err := s.db.Exec("DELETE FROM backup_software WHERE id=?1", id); err != nil {
			return count, dbErr(err)
		}
		count++
	}
	return count, nil
}

// GetBackupSoftwareByFilename 按文件名查找备份记录；不存在返回 (nil, nil)。
func (s *Store) GetBackupSoftwareByFilename(filename string) (*model.BackupSoftware, error) {
	var bs model.BackupSoftware
	var subdir sql.NullString
	err := s.db.QueryRow(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path
		 FROM backup_software WHERE filename=?1`, filename,
	).Scan(&bs.ID, &bs.Name, &bs.Filename, &bs.Epoch, &bs.Pkgver, &bs.Pkgrel, &bs.Arch, &subdir, &bs.FullPath)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if subdir.Valid {
		bs.Subdirectory = &subdir.String
	}
	return &bs, nil
}

// GetBackupSubdirectories 获取所有非空且不重复的备份子目录。
func (s *Store) GetBackupSubdirectories() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT subdirectory FROM backup_software
		 WHERE subdirectory IS NOT NULL AND subdirectory != '' ORDER BY subdirectory`)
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

// GetBackupEntriesByPkgname 按包名查询备份记录（filename 前缀模糊匹配）。
func (s *Store) GetBackupEntriesByPkgname(pkgname string) ([]model.BackupSoftwareEntry, error) {
	rows, err := s.db.Query(
		`SELECT id, name, filename, epoch, pkgver, pkgrel, arch, subdirectory, full_path
		 FROM backup_software WHERE filename LIKE ?1 ORDER BY filename`, pkgname+"%-")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.BackupSoftwareEntry
	for rows.Next() {
		var e model.BackupSoftwareEntry
		var subdir sql.NullString
		if err := rows.Scan(&e.ID, &e.Name, &e.Filename, &e.Epoch, &e.Pkgver,
			&e.Pkgrel, &e.Arch, &subdir, &e.FullPath); err != nil {
			return nil, dbErr(err)
		}
		if subdir.Valid {
			e.Subdirectory = &subdir.String
		}
		e.Pkgname = extractPkgname(e.Filename)
		out = append(out, e)
	}
	return out, dbErr(rows.Err())
}
