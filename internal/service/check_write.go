// check_write.go 实现检查结果写库：is_outdated 判定与单事务更新。
package service

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// writeResults 在单事务内写入 is_outdated 与 upstream_info。
// 语言标签由 AUR 依赖推断维护（见 store.RecomputeAllLanguages），检查不再写入。
func (s *CheckService) writeResults(ctx context.Context, tasks []checkTask, outcomes map[string]*checkOutcome) error {
	db := s.Store.DB()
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
