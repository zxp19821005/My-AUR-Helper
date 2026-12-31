// data.go 负责以只读方式打开旧版 SQLite 数据库并加载软件列表。
package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Software 是列表页展示的一条软件记录，字段来自旧库 software_info / aur_info / upstream_info。
type Software struct {
	ID              int64
	Pkgname         string
	UpstreamURL     string
	PackageTypeID   int
	CheckerTypeID   int
	Outdated        bool
	AurVersion      string
	UpstreamVersion string
	Pkgdesc         string
	Regex           string
}

// defaultDBPath 返回旧版应用的数据库路径，可用 MY_AUR_HELPER_DB 覆盖（POC 建议指向副本）。
func defaultDBPath() string {
	if p := os.Getenv("MY_AUR_HELPER_DB"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "com.zxp19821005.aur-helper", "my_aur_helper.db")
}

// openLegacyDB 以只读方式打开旧库，避免与旧版 Tauri 应用同时写入产生锁竞争。
func openLegacyDB(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("数据库不存在: %s", path)
	}
	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=query_only(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// loadSoftware 读取全部软件记录（left join 上游与 AUR 信息），按包名排序。
func loadSoftware(path string) ([]Software, error) {
	db, err := openLegacyDB(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	const q = `
SELECT s.software_id, s.pkgname, COALESCE(s.upstream_url, ''),
       s.package_type_id, s.checker_type_id, s.is_outdated,
       COALESCE(a.aur_version, ''), COALESCE(u.upstream_version, ''),
       COALESCE(a.pkgdesc, ''), COALESCE(s.version_extract_regex, '')
FROM software_info s
LEFT JOIN aur_info a ON a.software_id = s.software_id
LEFT JOIN upstream_info u ON u.software_id = s.software_id
ORDER BY s.pkgname`

	rows, err := db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Software
	for rows.Next() {
		var s Software
		var outdated int
		if err := rows.Scan(&s.ID, &s.Pkgname, &s.UpstreamURL, &s.PackageTypeID,
			&s.CheckerTypeID, &outdated, &s.AurVersion, &s.UpstreamVersion,
			&s.Pkgdesc, &s.Regex); err != nil {
			return nil, err
		}
		s.Outdated = outdated != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// packageTypeName 将 PackageType 枚举映射为显示名（见 MIGRATION_SPEC §3.3）。
func packageTypeName(id int) string {
	switch id {
	case 2:
		return "Binary"
	case 3:
		return "Git"
	case 4:
		return "AppImage"
	default:
		return "Compiled"
	}
}

// checkerTypeName 将 CheckerType 枚举映射为显示名（见 MIGRATION_SPEC §3.3）。
func checkerTypeName(id int) string {
	switch id {
	case 1:
		return "GitHubTags"
	case 2:
		return "GitHubAPI"
	case 3:
		return "Gitee"
	case 4:
		return "GitLab"
	case 5:
		return "Redirect"
	case 6:
		return "Http"
	case 8:
		return "Browser"
	default:
		return "Manual"
	}
}
