// software_sync.go 实现按 AUR 同步语义写入 software_info 及重算 is_outdated。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
	"github.com/zxp19821005/My-AUR-Helper/internal/model"
	"github.com/zxp19821005/My-AUR-Helper/internal/version"
)

// UpsertSoftwareFromAur 按 AUR 同步语义写入软件包记录（不改上游地址）。
//
//   - 已存在：仅更新 package_type_id / checker_type_id / check_test_versions / check_binary_files；
//     若用户已配置 upstream_url（非空），checker_type_id 保留原值。
//   - 新建：upstream_url 强制留空。
func (s *Store) UpsertSoftwareFromAur(sw *model.SoftwareInfo) (int64, bool, error) {
	existing, err := s.GetSoftwareByName(sw.Pkgname)
	if err != nil {
		return 0, false, err
	}
	if existing != nil {
		sid := existing.SoftwareID
		checkerType := sw.CheckerTypeID
		if existing.UpstreamURL != nil && trimmedNonEmpty(*existing.UpstreamURL) {
			checkerType = existing.CheckerTypeID
		}
		if _, err := s.db.Exec(
			`UPDATE software_info SET package_type_id=?1, checker_type_id=?2,
				check_test_versions=?3, check_binary_files=?4 WHERE software_id=?5`,
			int(sw.PackageTypeID), int(checkerType), boolToInt(sw.CheckTestVersions), boolToInt(sw.CheckBinaryFiles), sid,
		); err != nil {
			return 0, false, dbErr(err)
		}
		return sid, false, nil
	}
	res, err := s.db.Exec(
		`INSERT INTO software_info (pkgname, upstream_url, package_type_id, checker_type_id,
			is_outdated, check_test_versions, check_binary_files,
			auto_check_enabled, skip_check_upstream, language_id, version_extract_regex)
		 VALUES (?1, NULL, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)`,
		sw.Pkgname, int(sw.PackageTypeID), int(sw.CheckerTypeID), boolToInt(sw.IsOutdated),
		boolToInt(sw.CheckTestVersions), boolToInt(sw.CheckBinaryFiles), boolToInt(sw.AutoCheckEnabled),
		boolToInt(sw.SkipCheckUpstream), marshalLanguageIDs(sw.LanguageIDs), sw.VersionExtractRegex,
	)
	if err != nil {
		return 0, false, dbErr(err)
	}
	id, err := res.LastInsertId()
	return id, true, dbErr(err)
}

// RecomputeOutdatedFromAur 依据同步到的 AUR 版本重算 software_info.is_outdated。
// 无上游版本（空/不存在）时跳过，不翻转已有标记。
func (s *Store) RecomputeOutdatedFromAur(softwareID int64, aurVersion *string, aurFlagged bool, pkgname string) error {
	info, err := s.GetUpstreamInfo(softwareID)
	if err != nil {
		return err
	}
	if info == nil || info.UpstreamVersion == nil || *info.UpstreamVersion == "" {
		return nil
	}
	if aurVersion == nil {
		return nil
	}
	outdated := version.IsOutdatedWithAurSignal(*aurVersion, *info.UpstreamVersion, aurFlagged, pkgname)
	return s.UpdateSoftwareOutdated(softwareID, outdated)
}

func trimmedNonEmpty(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			return true
		}
	}
	return false
}

// ErrSoftwareConfig 在存在但缺 software_id 时返回配置错误（保持旧版错误分类）。
func softwareConfigError(pkgname string) error {
	return apperr.Newf(apperr.CodeConfigError, "软件包 '%s' 存在但缺少 software_id", pkgname)
}

var _ = sql.ErrNoRows
