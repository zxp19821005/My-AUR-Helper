// aur_info.go 实现 aur_info 表的读写。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// UpsertAurInfo 插入或更新 AUR 包信息（按 software_id 去重）。
func (s *Store) UpsertAurInfo(info *model.AurInfo) error {
	var outOfDate any
	if info.OutOfDate != nil {
		outOfDate = boolToInt(*info.OutOfDate)
	}
	_, err := s.db.Exec(
		`INSERT INTO aur_info (software_id, pkgdesc, aur_version, license_id, last_updated,
			depends, makedepends, optdepends, out_of_date, last_sync_error)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)
		 ON CONFLICT(software_id) DO UPDATE SET
			pkgdesc=excluded.pkgdesc, aur_version=excluded.aur_version,
			license_id=excluded.license_id, last_updated=excluded.last_updated,
			depends=excluded.depends, makedepends=excluded.makedepends,
			optdepends=excluded.optdepends, out_of_date=excluded.out_of_date,
			last_sync_error=excluded.last_sync_error`,
		info.SoftwareID, info.Pkgdesc, info.AurVersion, info.LicenseID, info.LastUpdated,
		info.Depends, info.MakeDepends, info.OptDepends, outOfDate, info.LastSyncError,
	)
	if err != nil {
		return dbErr(err)
	}
	// 依赖更新后同步重算该软件的语言标签（推断失败不影响 AUR 写入结果）。
	_ = s.applyInferredLanguage(info)
	return nil
}

// MarkAurSyncError 仅记录 AUR 同步失败原因（保留原有版本等字段）。
func (s *Store) MarkAurSyncError(softwareID int64, reason string) error {
	_, err := s.db.Exec(
		`INSERT INTO aur_info (software_id, last_sync_error) VALUES (?1, ?2)
		 ON CONFLICT(software_id) DO UPDATE SET last_sync_error=excluded.last_sync_error`,
		softwareID, reason,
	)
	return dbErr(err)
}

// GetAurInfo 获取指定软件包的 AUR 信息；不存在返回 (nil, nil)。
func (s *Store) GetAurInfo(softwareID int64) (*model.AurInfo, error) {
	var info model.AurInfo
	var pkgdesc, aurVer, license, depends, makeDeps, optDeps, syncErr sql.NullString
	var lastUpdated, outOfDate sql.NullInt64
	err := s.db.QueryRow(
		`SELECT software_id, pkgdesc, aur_version, license_id, CAST(last_updated AS INTEGER),
			depends, makedepends, optdepends, out_of_date, last_sync_error
		 FROM aur_info WHERE software_id=?1`, softwareID,
	).Scan(&info.SoftwareID, &pkgdesc, &aurVer, &license, &lastUpdated,
		&depends, &makeDeps, &optDeps, &outOfDate, &syncErr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if pkgdesc.Valid {
		info.Pkgdesc = &pkgdesc.String
	}
	if aurVer.Valid {
		info.AurVersion = &aurVer.String
	}
	if license.Valid {
		info.LicenseID = &license.String
	}
	if lastUpdated.Valid {
		info.LastUpdated = &lastUpdated.Int64
	}
	if depends.Valid {
		info.Depends = &depends.String
	}
	if makeDeps.Valid {
		info.MakeDepends = &makeDeps.String
	}
	if optDeps.Valid {
		info.OptDepends = &optDeps.String
	}
	if outOfDate.Valid {
		b := outOfDate.Int64 != 0
		info.OutOfDate = &b
	}
	if syncErr.Valid {
		info.LastSyncError = &syncErr.String
	}
	return &info, nil
}

// SetAurLicense 设置或更新 AUR 信息的 License。
func (s *Store) SetAurLicense(softwareID int64, licenseID *string) error {
	_, err := s.db.Exec(
		`INSERT INTO aur_info (software_id, license_id) VALUES (?1, ?2)
		 ON CONFLICT(software_id) DO UPDATE SET license_id=excluded.license_id`,
		softwareID, licenseID,
	)
	return dbErr(err)
}

// DeleteAurInfo 删除指定软件包的 AUR 信息。
func (s *Store) DeleteAurInfo(softwareID int64) error {
	_, err := s.db.Exec("DELETE FROM aur_info WHERE software_id=?1", softwareID)
	return dbErr(err)
}

// GetAurVersionsMap 批量读取所有非空 AUR 版本，返回 software_id -> aur_version。
func (s *Store) GetAurVersionsMap() (map[int64]string, error) {
	rows, err := s.db.Query("SELECT software_id, aur_version FROM aur_info WHERE aur_version IS NOT NULL AND aur_version != ''")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var id int64
		var ver string
		if err := rows.Scan(&id, &ver); err != nil {
			return nil, dbErr(err)
		}
		out[id] = ver
	}
	return out, dbErr(rows.Err())
}

// GetAurOutOfDateIDs 返回被 AUR 标记为 out-of-date 的 software_id 集合。
func (s *Store) GetAurOutOfDateIDs() (map[int64]struct{}, error) {
	rows, err := s.db.Query("SELECT software_id FROM aur_info WHERE out_of_date = 1")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	out := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, dbErr(err)
		}
		out[id] = struct{}{}
	}
	return out, dbErr(rows.Err())
}
