// check_write.go 实现检查结果写库：is_outdated 判定、语言解析、单事务更新。
package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// langResolver 将编程语言名称映射到枚举 ID。
type langResolver struct {
	byKey map[string]int64
}

// loadLangResolver 从 enum_programming_languages 构建名称解析表。
func loadLangResolver(db *sql.DB) *langResolver {
	r := &langResolver{byKey: map[string]int64{}}
	rows, err := db.Query("SELECT id, name, COALESCE(short_name, '') FROM enum_programming_languages")
	if err != nil {
		return r
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name, short string
		if err := rows.Scan(&id, &name, &short); err != nil {
			continue
		}
		r.byKey[strings.ToLower(name)] = id
		if short != "" {
			r.byKey[strings.ToLower(short)] = id
		}
	}
	return r
}

// resolve 将语言名列表转换为去重后的 ID 列表（保持顺序）。
func (r *langResolver) resolve(names []string) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	for _, n := range names {
		id, ok := r.byKey[strings.ToLower(strings.TrimSpace(n))]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// writeResults 在单事务内写入 is_outdated、语言与 upstream_info。
func (s *CheckService) writeResults(ctx context.Context, tasks []checkTask, outcomes map[string]*checkOutcome) error {
	db := s.Store.DB()
	resolver := loadLangResolver(db)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	for _, t := range tasks {
		oc := outcomes[t.sw.Pkgname]
		if oc == nil || oc.Manual {
			continue
		}
		if oc.Err != nil {
			if _, err := tx.Exec(
				`INSERT INTO upstream_info (software_id, last_check_error) VALUES (?1, ?2)
				 ON CONFLICT(software_id) DO UPDATE SET last_check_error=excluded.last_check_error`,
				t.sw.SoftwareID, oc.Err.Error(),
			); err != nil {
				return err
			}
			continue
		}
		var versionArg any
		trimmed := ""
		if oc.Version != nil && strings.TrimSpace(*oc.Version) != "" {
			trimmed = strings.TrimPrefix(strings.TrimSpace(*oc.Version), "v")
			versionArg = trimmed
		}
		outdated := false
		if versionArg != nil {
			// 写入时重新读取最新 AUR 版本，避免并行 AUR 同步/更新后仍按旧快照判定。
			var aurVer sql.NullString
			var aurFlag sql.NullInt64
			err := tx.QueryRow(
				"SELECT aur_version, out_of_date FROM aur_info WHERE software_id=?1", t.sw.SoftwareID,
			).Scan(&aurVer, &aurFlag)
			if err == nil && aurVer.Valid && strings.TrimSpace(aurVer.String) != "" {
				outdated = version.IsOutdatedWithAurSignal(aurVer.String, trimmed, aurFlag.Valid && aurFlag.Int64 == 1, t.sw.Pkgname)
			} else {
				// 无 AUR 版本时一律标记为需要关注。
				outdated = true
			}
		}
		if _, err := tx.Exec("UPDATE software_info SET is_outdated=?1 WHERE software_id=?2", boolToInt(outdated), t.sw.SoftwareID); err != nil {
			return err
		}
		// 仅当用户未手动设置语言列表（原为空）时才写入推断语言。
		if len(t.sw.LanguageIDs) == 0 && len(oc.LanguageNames) > 0 {
			ids := resolver.resolve(oc.LanguageNames)
			if len(ids) > 0 {
				b, _ := json.Marshal(ids)
				if _, err := tx.Exec("UPDATE software_info SET language_id=?1 WHERE software_id=?2", string(b), t.sw.SoftwareID); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(
			`INSERT INTO upstream_info (software_id, upstream_version, upstream_license_id, last_checked, upstream_url_status, last_check_error)
			 VALUES (?1, ?2, ?3, ?4, NULL, NULL)
			 ON CONFLICT(software_id) DO UPDATE SET
				upstream_version=excluded.upstream_version,
				upstream_license_id=excluded.upstream_license_id,
				last_checked=excluded.last_checked,
				upstream_url_status=NULL,
				last_check_error=NULL`,
			t.sw.SoftwareID, versionArg, oc.License, now,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
