// language_infer.go 实现依据 AUR 依赖（depends/makedepends/optdepends）推断软件语言，
// 并写入 software_info.language_id（用于详情展示与软件管理页的语言筛选）。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/langinfer"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// inferredLanguageIDs 根据三类依赖推断语言名称并解析为枚举 ID（缺失项自动创建）。
func (s *Store) inferredLanguageIDs(depends, makeDeps, optDeps *string) []int64 {
	names := langinfer.Infer(depends, makeDeps, optDeps)
	if len(names) == 0 {
		return []int64{}
	}
	ids, err := s.ResolveLanguageIDs(names)
	if err != nil {
		return []int64{}
	}
	return ids
}

// applyInferredLanguage 按给定依赖重算并覆盖指定软件的语言列表。
func (s *Store) applyInferredLanguage(info *model.AurInfo) error {
	ids := s.inferredLanguageIDs(info.Depends, info.MakeDepends, info.OptDepends)
	return s.UpdateSoftwareLanguages(info.SoftwareID, ids)
}

// RecomputeAllLanguages 按当前 AUR 依赖重算全部软件的语言并覆盖写回。
func (s *Store) RecomputeAllLanguages() error {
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

	// 先确保全部推断类别在枚举表中存在（事务外执行，避免单连接事务死锁）。
	idsByName := make(map[string]int64, len(langinfer.Categories))
	for _, name := range langinfer.Categories {
		id, err := s.GetOrCreateLanguageID(name)
		if err != nil {
			return err
		}
		idsByName[name] = id
	}
	tx, err := s.db.Begin()
	if err != nil {
		return dbErr(err)
	}
	defer tx.Rollback()
	for _, r := range list {
		names := langinfer.Infer(r.depends, r.make_, r.opt)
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
