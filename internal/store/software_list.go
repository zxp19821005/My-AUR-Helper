// software_list.go 实现软件列表视图 JOIN 查询（software_info + aur_info + upstream_info）。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

const swListCols = "s.software_id, s.pkgname, s.package_type_id, s.checker_type_id, s.is_outdated, " +
	"a.aur_version, a.last_updated, u.upstream_version, u.last_checked, s.upstream_url, " +
	"u.upstream_url_status, u.upstream_license_id, a.last_sync_error, u.last_check_error, s.language_id"

func scanListEntry(row rowScanner) (model.SoftwareListEntry, error) {
	var e model.SoftwareListEntry
	var pkgType, checkerType, outdated int
	var aurVersion, upstreamVersion, upstreamURL, status, license, aurErr, upErr, langJSON sql.NullString
	var aurLast, upLast sql.NullInt64
	if err := row.Scan(
		&e.SoftwareID, &e.Pkgname, &pkgType, &checkerType, &outdated,
		&aurVersion, &aurLast, &upstreamVersion, &upLast, &upstreamURL,
		&status, &license, &aurErr, &upErr, &langJSON,
	); err != nil {
		return e, err
	}
	e.PackageTypeID = model.PackageTypeFromID(pkgType)
	e.CheckerTypeID = model.CheckerTypeFromID(checkerType)
	e.IsOutdated = outdated != 0
	if aurVersion.Valid {
		e.AurVersion = &aurVersion.String
	}
	if aurLast.Valid {
		e.AurLastUpdated = &aurLast.Int64
	}
	if upstreamVersion.Valid {
		e.UpstreamVersion = &upstreamVersion.String
	}
	if upLast.Valid {
		e.UpstreamLastChecked = &upLast.Int64
	}
	if upstreamURL.Valid {
		e.UpstreamURL = &upstreamURL.String
	}
	if status.Valid {
		st := model.ParseUpstreamURLStatus(status.String)
		e.UpstreamURLStatus = &st
	}
	if license.Valid {
		e.UpstreamLicenseID = &license.String
	}
	if aurErr.Valid {
		e.AurSyncError = &aurErr.String
	}
	if upErr.Valid {
		e.UpstreamCheckError = &upErr.String
	}
	if langJSON.Valid {
		e.LanguageIDs = parseLanguageIDs(langJSON.String)
	}
	return e, nil
}

// GetSoftwareListEntries 获取全部软件列表视图条目（按 pkgname 排序）。
func (s *Store) GetSoftwareListEntries() ([]model.SoftwareListEntry, error) {
	rows, err := s.db.Query("SELECT " + swListCols +
		" FROM software_info s LEFT JOIN aur_info a ON s.software_id = a.software_id" +
		" LEFT JOIN upstream_info u ON s.software_id = u.software_id ORDER BY s.pkgname")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.SoftwareListEntry
	for rows.Next() {
		e, err := scanListEntry(rows)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, e)
	}
	return out, dbErr(rows.Err())
}

// GetSoftwareListEntry 按包名获取单条列表条目；不存在返回 (nil, nil)。
func (s *Store) GetSoftwareListEntry(pkgname string) (*model.SoftwareListEntry, error) {
	row := s.db.QueryRow("SELECT "+swListCols+
		" FROM software_info s LEFT JOIN aur_info a ON s.software_id = a.software_id"+
		" LEFT JOIN upstream_info u ON s.software_id = u.software_id WHERE s.pkgname = ?1", pkgname)
	e, err := scanListEntry(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &e, nil
}
