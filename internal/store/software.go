// software.go 实现 software_info 表的基础 CRUD 查询。
package store

import (
	"database/sql"
	"encoding/json"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

const swInfoCols = "software_id, pkgname, upstream_url, package_type_id, checker_type_id, is_outdated, check_test_versions, check_binary_files, auto_check_enabled, skip_check_upstream, language_id, version_extract_regex"

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func marshalLanguageIDs(ids []int64) string {
	if ids == nil {
		ids = []int64{}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func parseLanguageIDs(raw string) []int64 {
	var ids []int64
	if raw == "" {
		return []int64{}
	}
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return []int64{}
	}
	if ids == nil {
		return []int64{}
	}
	return ids
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSoftwareInfo(row rowScanner) (model.SoftwareInfo, error) {
	var sw model.SoftwareInfo
	var upstreamURL, langJSON, regex sql.NullString
	var pkgType, checkerType, outdated, testVer, binary, autoCheck, skip int
	if err := row.Scan(
		&sw.SoftwareID, &sw.Pkgname, &upstreamURL, &pkgType, &checkerType,
		&outdated, &testVer, &binary, &autoCheck, &skip, &langJSON, &regex,
	); err != nil {
		return sw, err
	}
	if upstreamURL.Valid {
		sw.UpstreamURL = &upstreamURL.String
	}
	if regex.Valid {
		sw.VersionExtractRegex = &regex.String
	}
	sw.PackageTypeID = model.PackageTypeFromID(pkgType)
	sw.CheckerTypeID = model.CheckerTypeFromID(checkerType)
	sw.IsOutdated = outdated != 0
	sw.CheckTestVersions = testVer != 0
	sw.CheckBinaryFiles = binary != 0
	sw.AutoCheckEnabled = autoCheck != 0
	sw.SkipCheckUpstream = skip != 0
	sw.LanguageIDs = parseLanguageIDs(langJSON.String)
	return sw, nil
}

// InsertSoftware 插入软件记录并返回新 ID。
func (s *Store) InsertSoftware(sw *model.SoftwareInfo) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO software_info (pkgname, upstream_url, package_type_id, checker_type_id, is_outdated,
			check_test_versions, check_binary_files, auto_check_enabled, skip_check_upstream, language_id, version_extract_regex)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11)`,
		sw.Pkgname, sw.UpstreamURL, int(sw.PackageTypeID), int(sw.CheckerTypeID), boolToInt(sw.IsOutdated),
		boolToInt(sw.CheckTestVersions), boolToInt(sw.CheckBinaryFiles), boolToInt(sw.AutoCheckEnabled),
		boolToInt(sw.SkipCheckUpstream), marshalLanguageIDs(sw.LanguageIDs), sw.VersionExtractRegex,
	)
	if err != nil {
		return 0, dbErr(err)
	}
	id, err := res.LastInsertId()
	return id, dbErr(err)
}

// UpsertSoftware 按 pkgname 冲突更新全部字段。
func (s *Store) UpsertSoftware(sw *model.SoftwareInfo) error {
	_, err := s.db.Exec(
		`INSERT INTO software_info (pkgname, upstream_url, package_type_id, checker_type_id, is_outdated,
			check_test_versions, check_binary_files, auto_check_enabled, skip_check_upstream, language_id, version_extract_regex)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11)
		 ON CONFLICT(pkgname) DO UPDATE SET
			upstream_url=excluded.upstream_url, package_type_id=excluded.package_type_id,
			checker_type_id=excluded.checker_type_id, is_outdated=excluded.is_outdated,
			check_test_versions=excluded.check_test_versions, check_binary_files=excluded.check_binary_files,
			auto_check_enabled=excluded.auto_check_enabled, skip_check_upstream=excluded.skip_check_upstream,
			language_id=excluded.language_id, version_extract_regex=excluded.version_extract_regex`,
		sw.Pkgname, sw.UpstreamURL, int(sw.PackageTypeID), int(sw.CheckerTypeID), boolToInt(sw.IsOutdated),
		boolToInt(sw.CheckTestVersions), boolToInt(sw.CheckBinaryFiles), boolToInt(sw.AutoCheckEnabled),
		boolToInt(sw.SkipCheckUpstream), marshalLanguageIDs(sw.LanguageIDs), sw.VersionExtractRegex,
	)
	return dbErr(err)
}

// UpdateSoftwareOutdated 更新 is_outdated 标记。
func (s *Store) UpdateSoftwareOutdated(softwareID int64, outdated bool) error {
	_, err := s.db.Exec("UPDATE software_info SET is_outdated=?1 WHERE software_id=?2", boolToInt(outdated), softwareID)
	return dbErr(err)
}

// UpdateSoftwareLanguages 更新软件的语言 ID 列表。
func (s *Store) UpdateSoftwareLanguages(softwareID int64, languageIDs []int64) error {
	_, err := s.db.Exec("UPDATE software_info SET language_id = ?1 WHERE software_id = ?2",
		marshalLanguageIDs(languageIDs), softwareID)
	return dbErr(err)
}

// GetAllSoftware 获取全部软件记录（按 pkgname 排序）。
func (s *Store) GetAllSoftware() ([]model.SoftwareInfo, error) {
	rows, err := s.db.Query("SELECT " + swInfoCols + " FROM software_info ORDER BY pkgname")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var items []model.SoftwareInfo
	for rows.Next() {
		sw, err := scanSoftwareInfo(rows)
		if err != nil {
			return nil, dbErr(err)
		}
		items = append(items, sw)
	}
	return items, dbErr(rows.Err())
}

// GetSoftwareByName 按包名查询单条软件记录；不存在返回 (nil, nil)。
func (s *Store) GetSoftwareByName(pkgname string) (*model.SoftwareInfo, error) {
	row := s.db.QueryRow("SELECT "+swInfoCols+" FROM software_info WHERE pkgname=?1", pkgname)
	sw, err := scanSoftwareInfo(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &sw, nil
}

// DeleteSoftware 删除软件记录。
func (s *Store) DeleteSoftware(softwareID int64) error {
	_, err := s.db.Exec("DELETE FROM software_info WHERE software_id=?1", softwareID)
	return dbErr(err)
}

// SearchSoftware 按包名或上游地址模糊搜索（转义 LIKE 通配符）。
func (s *Store) SearchSoftware(keyword string) ([]model.SoftwareInfo, error) {
	escaped := ""
	for _, r := range keyword {
		if r == '%' || r == '_' {
			escaped += "\\"
		}
		escaped += string(r)
	}
	pattern := "%" + escaped + "%"
	rows, err := s.db.Query(
		"SELECT "+swInfoCols+" FROM software_info WHERE pkgname LIKE ?1 ESCAPE '\\' OR upstream_url LIKE ?1 ESCAPE '\\' ORDER BY pkgname",
		pattern,
	)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var items []model.SoftwareInfo
	for rows.Next() {
		sw, err := scanSoftwareInfo(rows)
		if err != nil {
			return nil, dbErr(err)
		}
		items = append(items, sw)
	}
	return items, dbErr(rows.Err())
}

// UpdateSoftwareLanguage 兼容旧接口：写入单个语言 ID（统一存为 JSON 数组，nil 清空）。
func (s *Store) UpdateSoftwareLanguage(softwareID int64, languageID *int64) error {
	ids := []int64{}
	if languageID != nil {
		ids = []int64{*languageID}
	}
	_, err := s.db.Exec("UPDATE software_info SET language_id=?1 WHERE software_id=?2", marshalLanguageIDs(ids), softwareID)
	return dbErr(err)
}
