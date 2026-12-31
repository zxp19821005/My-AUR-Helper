// enums.go 实现 License 与编程语言枚举表的查询与增删改。
package store

import (
	"database/sql"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// UpsertLicense 按 spdx_id 冲突插入或更新 License，返回其 ID。
func (s *Store) UpsertLicense(lic *model.EnumLicense) (int64, error) {
	_, err := s.db.Exec(
		`INSERT INTO enum_licenses (spdx_id, full_name) VALUES (?1, ?2)
		 ON CONFLICT(spdx_id) DO UPDATE SET full_name=excluded.full_name`,
		lic.SPDXID, lic.FullName,
	)
	if err != nil {
		return 0, dbErr(err)
	}
	// 不依赖 LastInsertId：冲突更新时它不会被更新。
	var id int64
	if err := s.db.QueryRow("SELECT id FROM enum_licenses WHERE spdx_id=?1", lic.SPDXID).Scan(&id); err != nil {
		return 0, dbErr(err)
	}
	return id, nil
}

// GetAllLicenses 返回全部 License（按 spdx_id 排序）。
func (s *Store) GetAllLicenses() ([]model.EnumLicense, error) {
	rows, err := s.db.Query("SELECT id, spdx_id, full_name FROM enum_licenses ORDER BY spdx_id")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.EnumLicense
	for rows.Next() {
		var l model.EnumLicense
		if err := rows.Scan(&l.ID, &l.SPDXID, &l.FullName); err != nil {
			return nil, dbErr(err)
		}
		out = append(out, l)
	}
	return out, dbErr(rows.Err())
}

// GetLicenseByID 按 ID 查询 License；不存在返回 (nil, nil)。
func (s *Store) GetLicenseByID(id int64) (*model.EnumLicense, error) {
	var l model.EnumLicense
	err := s.db.QueryRow("SELECT id, spdx_id, full_name FROM enum_licenses WHERE id=?1", id).
		Scan(&l.ID, &l.SPDXID, &l.FullName)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &l, nil
}

// UpdateLicense 按 ID 更新 License 的 spdx_id 与 full_name。
func (s *Store) UpdateLicense(lic *model.EnumLicense) error {
	_, err := s.db.Exec("UPDATE enum_licenses SET spdx_id=?1, full_name=?2 WHERE id=?3",
		lic.SPDXID, lic.FullName, lic.ID)
	return dbErr(err)
}

// DeleteLicenseByID 删除指定 ID 的 License。
func (s *Store) DeleteLicenseByID(id int64) error {
	_, err := s.db.Exec("DELETE FROM enum_licenses WHERE id=?1", id)
	return dbErr(err)
}

// GetOrCreateLicenseID 按 SPDX ID 查询，不存在则自动创建（全名取 SPDX ID）。
func (s *Store) GetOrCreateLicenseID(spdxID *string) (*int64, error) {
	if spdxID == nil || strings.TrimSpace(*spdxID) == "" {
		return nil, nil
	}
	var id int64
	err := s.db.QueryRow("SELECT id FROM enum_licenses WHERE spdx_id=?1", *spdxID).Scan(&id)
	if err == nil {
		return &id, nil
	}
	if err != sql.ErrNoRows {
		return nil, dbErr(err)
	}
	newID, err := s.UpsertLicense(&model.EnumLicense{SPDXID: *spdxID, FullName: *spdxID})
	if err != nil {
		return nil, err
	}
	return &newID, nil
}

// GetAllLanguages 返回全部编程语言（按名称排序）。
func (s *Store) GetAllLanguages() ([]model.EnumProgrammingLanguage, error) {
	rows, err := s.db.Query(
		"SELECT id, name, short_name, COALESCE(depends_keywords,''), COALESCE(exclude_keywords,''), COALESCE(is_fallback,0) FROM enum_programming_languages ORDER BY name")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.EnumProgrammingLanguage
	for rows.Next() {
		var l model.EnumProgrammingLanguage
		var short sql.NullString
		var fallback int
		if err := rows.Scan(&l.ID, &l.Name, &short, &l.DependsKeywords, &l.ExcludeKeywords, &fallback); err != nil {
			return nil, dbErr(err)
		}
		if short.Valid {
			l.ShortName = &short.String
		}
		l.IsFallback = fallback != 0
		out = append(out, l)
	}
	return out, dbErr(rows.Err())
}

// UpsertLanguage 按 name 冲突插入或更新编程语言（含判定关键词规则），返回其 ID。
func (s *Store) UpsertLanguage(lang *model.EnumProgrammingLanguage) (int64, error) {
	_, err := s.db.Exec(
		`INSERT INTO enum_programming_languages (name, short_name, depends_keywords, exclude_keywords, is_fallback)
		 VALUES (?1, ?2, ?3, ?4, ?5)
		 ON CONFLICT(name) DO UPDATE SET
			short_name=excluded.short_name,
			depends_keywords=excluded.depends_keywords,
			exclude_keywords=excluded.exclude_keywords,
			is_fallback=excluded.is_fallback`,
		lang.Name, lang.ShortName, lang.DependsKeywords, lang.ExcludeKeywords, boolToInt(lang.IsFallback),
	)
	if err != nil {
		return 0, dbErr(err)
	}
	var id int64
	if err := s.db.QueryRow("SELECT id FROM enum_programming_languages WHERE name=?1", lang.Name).Scan(&id); err != nil {
		return 0, dbErr(err)
	}
	return id, nil
}

// DeleteLanguage 按名称删除编程语言。
func (s *Store) DeleteLanguage(name string) error {
	_, err := s.db.Exec("DELETE FROM enum_programming_languages WHERE name=?1", name)
	return dbErr(err)
}

// GetOrCreateLanguageID 按名称查询语言 ID，不存在则创建（简称取前两个字符）。
func (s *Store) GetOrCreateLanguageID(name string) (int64, error) {
	var id int64
	err := s.db.QueryRow("SELECT id FROM enum_programming_languages WHERE name=?1", name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, dbErr(err)
	}
	runes := []rune(name)
	if len(runes) > 2 {
		runes = runes[:2]
	}
	short := string(runes)
	res, err := s.db.Exec("INSERT INTO enum_programming_languages (name, short_name) VALUES (?1, ?2)", name, short)
	if err != nil {
		return 0, dbErr(err)
	}
	return res.LastInsertId()
}

// ResolveLanguageIDs 批量解析语言名称并自动创建缺失项（失败仅跳过该项）。
func (s *Store) ResolveLanguageIDs(names []string) ([]int64, error) {
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		id, err := s.GetOrCreateLanguageID(name)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}
