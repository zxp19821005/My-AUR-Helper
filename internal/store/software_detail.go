// software_detail.go 实现软件详情、相邻包与软件更新候选的只读查询。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// GetSoftwareDetailByName 查询软件完整详情（含 AUR 与上游信息）；不存在返回 (nil, nil)。
func (s *Store) GetSoftwareDetailByName(pkgname string) (*model.SoftwareDetail, error) {
	const q = `SELECT s.software_id, s.pkgname, s.upstream_url, s.package_type_id, s.checker_type_id,
		s.is_outdated, s.check_test_versions, s.check_binary_files, s.auto_check_enabled,
		s.skip_check_upstream, s.language_id, s.version_extract_regex,
		a.aur_version, a.last_updated, a.pkgdesc, a.depends, a.makedepends, a.optdepends, a.license_id,
		u.upstream_version, u.last_checked, u.upstream_license_id
		FROM software_info s
		LEFT JOIN aur_info a ON s.software_id = a.software_id
		LEFT JOIN upstream_info u ON s.software_id = u.software_id
		WHERE s.pkgname = ?1`
	row := s.db.QueryRow(q, pkgname)
	var d model.SoftwareDetail
	var upstreamURL, langJSON, regex sql.NullString
	var pkgType, checkerType, outdated, testVer, binary, autoCheck, skip int
	var aurVer, aurPkgdesc, depends, makeDeps, optDeps, aurLicense sql.NullString
	var upstreamVer, upstreamLicense sql.NullString
	var aurLast, upLast sql.NullInt64
	err := row.Scan(
		&d.SoftwareID, &d.Pkgname, &upstreamURL, &pkgType, &checkerType,
		&outdated, &testVer, &binary, &autoCheck, &skip, &langJSON, &regex,
		&aurVer, &aurLast, &aurPkgdesc, &depends, &makeDeps, &optDeps, &aurLicense,
		&upstreamVer, &upLast, &upstreamLicense,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if upstreamURL.Valid {
		d.UpstreamURL = &upstreamURL.String
	}
	if regex.Valid {
		d.VersionExtractRegex = &regex.String
	}
	d.PackageTypeID = model.PackageTypeFromID(pkgType)
	d.CheckerTypeID = model.CheckerTypeFromID(checkerType)
	d.IsOutdated = outdated != 0
	d.CheckTestVersions = testVer != 0
	d.CheckBinaryFiles = binary != 0
	d.AutoCheckEnabled = autoCheck != 0
	d.SkipCheckUpstream = skip != 0
	d.LanguageIDs = parseLanguageIDs(langJSON.String)
	d.AurVersion = nullStr(aurVer)
	d.AurPkgdesc = nullStr(aurPkgdesc)
	d.Depends = nullStr(depends)
	d.MakeDepends = nullStr(makeDeps)
	d.OptDepends = nullStr(optDeps)
	d.AurLicenseName = nullStr(aurLicense)
	d.UpstreamVersion = nullStr(upstreamVer)
	d.UpstreamLicenseName = nullStr(upstreamLicense)
	if aurLast.Valid {
		v := aurLast.Int64
		d.AurLastUpdated = &v
	}
	if upLast.Valid {
		v := upLast.Int64
		d.UpstreamLastChecked = &v
	}
	return &d, nil
}

// GetPrevNextSoftware 返回按包名排序的前一个与后一个包名。
func (s *Store) GetPrevNextSoftware(pkgname string) (prev, next *string, err error) {
	var p, n sql.NullString
	err = s.db.QueryRow(
		"SELECT pkgname FROM software_info WHERE pkgname < ?1 ORDER BY pkgname DESC LIMIT 1", pkgname).Scan(&p)
	if err != nil && err != sql.ErrNoRows {
		return nil, nil, dbErr(err)
	}
	err = s.db.QueryRow(
		"SELECT pkgname FROM software_info WHERE pkgname > ?1 ORDER BY pkgname ASC LIMIT 1", pkgname).Scan(&n)
	if err != nil && err != sql.ErrNoRows {
		return nil, nil, dbErr(err)
	}
	return nullStr(p), nullStr(n), nil
}

// ListUpdateCandidates 仅查询 is_outdated=1 的软件包（按包名升序）。
func (s *Store) ListUpdateCandidates() ([]model.UpdateCandidateRow, error) {
	const q = `SELECT s.software_id, s.pkgname, a.aur_version, a.out_of_date,
		u.upstream_version, u.last_checked
		FROM software_info s
		LEFT JOIN aur_info a ON a.software_id = s.software_id
		LEFT JOIN upstream_info u ON u.software_id = s.software_id
		WHERE s.is_outdated = 1
		ORDER BY s.pkgname`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.UpdateCandidateRow
	for rows.Next() {
		var r model.UpdateCandidateRow
		var aurVer, upVer sql.NullString
		var outOfDate sql.NullInt64
		var lastChecked sql.NullInt64
		if err := rows.Scan(&r.SoftwareID, &r.Pkgname, &aurVer, &outOfDate, &upVer, &lastChecked); err != nil {
			return nil, dbErr(err)
		}
		r.AurVersion = nullStr(aurVer)
		r.UpstreamVersion = nullStr(upVer)
		r.OutOfDate = outOfDate.Valid && outOfDate.Int64 == 1
		if lastChecked.Valid {
			v := lastChecked.Int64
			r.LastChecked = &v
		}
		out = append(out, r)
	}
	return out, dbErr(rows.Err())
}

// GetUpstreamVersionFor 按包名读取 upstream_version；无记录或无版本返回 (nil, nil)。
func (s *Store) GetUpstreamVersionFor(pkgname string) (*string, error) {
	var v sql.NullString
	err := s.db.QueryRow(
		`SELECT u.upstream_version FROM upstream_info u
		 JOIN software_info s ON s.software_id = u.software_id
		 WHERE s.pkgname = ?1`, pkgname).Scan(&v)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return nullStr(v), nil
}

func nullStr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
