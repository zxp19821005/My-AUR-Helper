// upstream_info.go 实现 upstream_info 表的读写。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// UpsertUpstreamInfo 插入或更新上游版本信息（按 software_id 去重）。
func (s *Store) UpsertUpstreamInfo(info *model.UpstreamInfo) error {
	var status any
	if info.UpstreamURLStatus != nil {
		status = string(*info.UpstreamURLStatus)
	}
	_, err := s.db.Exec(
		`INSERT INTO upstream_info (software_id, upstream_version, upstream_license_id, last_checked, upstream_url_status, last_check_error)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6)
		 ON CONFLICT(software_id) DO UPDATE SET
			upstream_version=excluded.upstream_version,
			upstream_license_id=excluded.upstream_license_id,
			last_checked=excluded.last_checked,
			upstream_url_status=excluded.upstream_url_status,
			last_check_error=excluded.last_check_error`,
		info.SoftwareID, info.UpstreamVersion, info.UpstreamLicenseID, info.LastChecked, status, info.LastCheckError,
	)
	return dbErr(err)
}

// MarkUpstreamCheckError 仅记录上游检查失败原因（保留原有版本等字段）。
func (s *Store) MarkUpstreamCheckError(softwareID int64, reason string) error {
	_, err := s.db.Exec(
		`INSERT INTO upstream_info (software_id, last_check_error) VALUES (?1, ?2)
		 ON CONFLICT(software_id) DO UPDATE SET last_check_error=excluded.last_check_error`,
		softwareID, reason,
	)
	return dbErr(err)
}

// GetUpstreamInfo 获取指定软件包的上游信息；不存在返回 (nil, nil)。
func (s *Store) GetUpstreamInfo(softwareID int64) (*model.UpstreamInfo, error) {
	var info model.UpstreamInfo
	var ver, license, status, errStr sql.NullString
	var checked sql.NullInt64
	err := s.db.QueryRow(
		`SELECT software_id, upstream_version, upstream_license_id, last_checked, upstream_url_status, last_check_error
		 FROM upstream_info WHERE software_id=?1`, softwareID,
	).Scan(&info.SoftwareID, &ver, &license, &checked, &status, &errStr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if ver.Valid {
		info.UpstreamVersion = &ver.String
	}
	if license.Valid {
		info.UpstreamLicenseID = &license.String
	}
	if checked.Valid {
		info.LastChecked = &checked.Int64
	}
	if status.Valid {
		st := model.ParseUpstreamURLStatus(status.String)
		info.UpstreamURLStatus = &st
	}
	if errStr.Valid {
		info.LastCheckError = &errStr.String
	}
	return &info, nil
}

// UpdateUpstreamURLStatus 更新上游 URL 验证状态。
func (s *Store) UpdateUpstreamURLStatus(softwareID int64, status model.UpstreamUrlStatus) error {
	_, err := s.db.Exec(
		`INSERT INTO upstream_info (software_id, upstream_url_status) VALUES (?1, ?2)
		 ON CONFLICT(software_id) DO UPDATE SET upstream_url_status=excluded.upstream_url_status`,
		softwareID, string(status),
	)
	return dbErr(err)
}

// DeleteUpstreamInfo 删除指定软件包的上游信息。
func (s *Store) DeleteUpstreamInfo(softwareID int64) error {
	_, err := s.db.Exec("DELETE FROM upstream_info WHERE software_id=?1", softwareID)
	return dbErr(err)
}
