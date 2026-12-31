// language_infer.go 实现依据 AUR 依赖（depends/makedepends/optdepends）与用户自定义的
// 语言规则推断软件语言，并写入 software_info.language_id（用于详情展示与筛选）。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/langinfer"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// languageRules 从 enum_programming_languages 读取全部语言规则（按 id 顺序）。
func (s *Store) languageRules() ([]langinfer.Rule, map[string]int64, error) {
	rows, err := s.db.Query(
		`SELECT id, name, COALESCE(depends_keywords,''), COALESCE(exclude_keywords,''), COALESCE(is_fallback,0)
		 FROM enum_programming_languages ORDER BY id`)
	if err != nil {
		return nil, nil, dbErr(err)
	}
	defer rows.Close()
	var rules []langinfer.Rule
	ids := map[string]int64{}
	for rows.Next() {
		var id int64
		var name, keywords, exclude string
		var fallback int
		if err := rows.Scan(&id, &name, &keywords, &exclude, &fallback); err != nil {
			return nil, nil, dbErr(err)
		}
		ids[name] = id
		rules = append(rules, langinfer.Rule{
			Name:            name,
			Keywords:        keywords,
			ExcludeKeywords: exclude,
			Fallback:        fallback != 0,
		})
	}
	return rules, ids, dbErr(rows.Err())
}

// inferredLanguageIDs 根据三类依赖和当前规则推断语言并解析为枚举 ID。
func (s *Store) inferredLanguageIDs(depends, makeDeps, optDeps *string) []int64 {
	rules, idsByName, err := s.languageRules()
	if err != nil {
		return []int64{}
	}
	names := langinfer.InferWithRules(depends, makeDeps, optDeps, rules)
	if len(names) == 0 {
		return []int64{}
	}
	ids := make([]int64, 0, len(names))
	for _, n := range names {
		if id, ok := idsByName[n]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// applyInferredLanguage 按给定依赖重算并覆盖指定软件的语言列表。
func (s *Store) applyInferredLanguage(info *model.AurInfo) error {
	ids := s.inferredLanguageIDs(info.Depends, info.MakeDepends, info.OptDepends)
	return s.UpdateSoftwareLanguages(info.SoftwareID, ids)
}

// RecomputeAllLanguages 按当前 AUR 依赖与自定义语言规则重算全部软件的语言并覆盖写回。
func (s *Store) RecomputeAllLanguages() error {
	rules, idsByName, err := s.languageRules()
	if err != nil {
		return err
	}
	rows, err := s.db.Query(
		`SELECT s.software_id, a.depends, a.makedepends, a.optdepends
		 FROM software_info s LEFT JOIN aur_info a ON a.software_id = s.software_id`)
	if err != nil {
		return dbErr(err)
	}
	type depsRow struct {
		id                  int64
		depends, make_, opt *string
	}
	var list []depsRow
	for rows.Next() {
		var r depsRow
		var d, m, o sql.NullString
		if err := rows.Scan(&r.id, &d, &m, &o); err != nil {
			rows.Close()
			return dbErr(err)
		}
		if d.Valid {
			r.depends = &d.String
		}
		if m.Valid {
			r.make_ = &m.String
		}
		if o.Valid {
			r.opt = &o.String
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return dbErr(err)
	}
	rows.Close()

	tx, err := s.db.Begin()
	if err != nil {
		return dbErr(err)
	}
	defer tx.Rollback()
	for _, r := range list {
		names := langinfer.InferWithRules(r.depends, r.make_, r.opt, rules)
		ids := make([]int64, 0, len(names))
		for _, n := range names {
			if id, ok := idsByName[n]; ok {
				ids = append(ids, id)
			}
		}
		if _, err := tx.Exec("UPDATE software_info SET language_id=?1 WHERE software_id=?2",
			marshalLanguageIDs(ids), r.id); err != nil {
			return dbErr(err)
		}
	}
	return dbErr(tx.Commit())
}
