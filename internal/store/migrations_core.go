// migrations_core.go 负责 software_info / aur_info / upstream_info 表的历史结构迁移。
package store

import "database/sql"

const softwareNewSchema = `
CREATE TABLE software_info_new (
    software_id             INTEGER PRIMARY KEY AUTOINCREMENT,
    pkgname                 TEXT NOT NULL UNIQUE,
    upstream_url            TEXT,
    package_type_id         INTEGER NOT NULL DEFAULT 1,
    checker_type_id         INTEGER NOT NULL DEFAULT 7,
    is_outdated             INTEGER NOT NULL DEFAULT 0,
    check_test_versions     INTEGER NOT NULL DEFAULT 0,
    check_binary_files      INTEGER NOT NULL DEFAULT 0,
    auto_check_enabled      INTEGER NOT NULL DEFAULT 1,
    skip_check_upstream     INTEGER NOT NULL DEFAULT 0,
    language_id             TEXT DEFAULT '[]',
    version_extract_regex   TEXT
);`

const softwareInsertSQL = `
INSERT INTO software_info_new
SELECT software_id, pkgname, upstream_url, package_type_id, checker_type_id,
       is_outdated, check_test_versions, check_binary_files, auto_check_enabled,
       0,
       CASE WHEN language_id IS NULL THEN '[]'
            ELSE '[' || CAST(language_id AS TEXT) || ']'
       END,
       version_extract_regex
FROM software_info;`

const softwareIndexSQL = `
CREATE INDEX IF NOT EXISTS idx_software_pkgname ON software_info(pkgname);
CREATE INDEX IF NOT EXISTS idx_software_outdated ON software_info(is_outdated);`

func (s *Store) migrateSoftwareInfo() error {
	cols, err := s.getTableColumns("software_info")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	if has("package_type") && !has("package_type_id") {
		if _, err := s.db.Exec("ALTER TABLE software_info RENAME COLUMN package_type TO package_type_id;"); err != nil {
			return dbErr(err)
		}
	}
	if has("checker_type") && !has("checker_type_id") {
		if _, err := s.db.Exec("ALTER TABLE software_info RENAME COLUMN checker_type TO checker_type_id;"); err != nil {
			return dbErr(err)
		}
	}
	if has("created_at") {
		if _, err := s.db.Exec("ALTER TABLE software_info DROP COLUMN created_at;"); err != nil {
			return dbErr(err)
		}
	}
	if !has("version_extract_regex") {
		if _, err := s.db.Exec("ALTER TABLE software_info ADD COLUMN version_extract_regex TEXT;"); err != nil {
			return dbErr(err)
		}
	}
	if !has("skip_check_upstream") {
		if _, err := s.db.Exec("ALTER TABLE software_info ADD COLUMN skip_check_upstream INTEGER NOT NULL DEFAULT 0;"); err != nil {
			return dbErr(err)
		}
	}
	if has("license_id") {
		var fkCount int
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM pragma_foreign_key_list('software_info') WHERE "from" = 'license_id'`,
		).Scan(&fkCount); err != nil {
			return dbErr(err)
		}
		if fkCount > 0 {
			if err := s.rebuildTable("software_info", softwareNewSchema, softwareInsertSQL, softwareIndexSQL); err != nil {
				return err
			}
		} else if _, err := s.db.Exec("ALTER TABLE software_info DROP COLUMN license_id;"); err != nil {
			return dbErr(err)
		}
	}

	var colType sql.NullString
	_ = s.db.QueryRow("SELECT type FROM pragma_table_info('software_info') WHERE name='language_id'").Scan(&colType)
	if colType.Valid && colType.String != "TEXT" {
		return s.rebuildTable("software_info", softwareNewSchema, softwareInsertSQL, softwareIndexSQL)
	}
	return nil
}

func (s *Store) rebuildTable(table, createSQL, insertSQL, indexSQL string) error {
	newTable := table + "_new"
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		"DROP TABLE IF EXISTS " + newTable + ";",
		createSQL,
		insertSQL,
		"DROP TABLE " + table + ";",
		"ALTER TABLE " + newTable + " RENAME TO " + table + ";",
		indexSQL,
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if stmt == "" {
			continue
		}
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateAurInfo() error {
	cols, err := s.getTableColumns("aur_info")
	if err != nil {
		return err
	}
	for _, col := range []string{"provides", "conflicts", "replaces", "votes", "popularity", "submitted_by", "maintainers"} {
		if containsString(cols, col) {
			if _, err := s.db.Exec("ALTER TABLE aur_info DROP COLUMN " + col + ";"); err != nil {
				return dbErr(err)
			}
		}
	}
	if containsString(cols, "last_updated") {
		if _, err := s.db.Exec(`UPDATE aur_info SET last_updated = CAST(last_updated AS INTEGER)
			WHERE typeof(last_updated) = 'text' AND last_updated IS NOT NULL AND last_updated NOT LIKE '%-%';`); err != nil {
			return dbErr(err)
		}
		if _, err := s.db.Exec(`UPDATE aur_info SET last_updated = CAST(strftime('%s', last_updated) AS INTEGER)
			WHERE typeof(last_updated) = 'text' AND last_updated IS NOT NULL AND last_updated LIKE '%-%';`); err != nil {
			return dbErr(err)
		}
	}

	var licenseType string
	_ = s.db.QueryRow("SELECT COALESCE((SELECT typeof(license_id) FROM aur_info LIMIT 1), 'null')").Scan(&licenseType)
	if licenseType == "integer" || licenseType == "null" {
		stmts := []string{
			"PRAGMA foreign_keys=OFF;",
			"DROP TABLE IF EXISTS aur_info_new;",
			`CREATE TABLE aur_info_new (
				software_id     INTEGER PRIMARY KEY,
				pkgdesc         TEXT,
				aur_version     TEXT,
				license_id      TEXT,
				last_updated    INTEGER,
				depends         TEXT,
				makedepends     TEXT,
				optdepends      TEXT,
				out_of_date     INTEGER,
				FOREIGN KEY (software_id) REFERENCES software_info(software_id) ON DELETE CASCADE
			);`,
			`INSERT INTO aur_info_new (software_id, pkgdesc, aur_version, license_id, last_updated, depends, makedepends, optdepends, out_of_date)
			 SELECT software_id, pkgdesc, aur_version,
			        CASE WHEN license_id IS NOT NULL THEN
			            (SELECT '[' || json_quote(spdx_id) || ']' FROM enum_licenses WHERE id = aur_info.license_id)
			        ELSE NULL END,
			        last_updated, depends, makedepends, optdepends, out_of_date
			 FROM aur_info;`,
			"DROP TABLE aur_info;",
			"ALTER TABLE aur_info_new RENAME TO aur_info;",
			"PRAGMA foreign_keys=ON;",
		}
		for _, stmt := range stmts {
			if _, err := s.db.Exec(stmt); err != nil {
				return dbErr(err)
			}
		}
	}

	cols, err = s.getTableColumns("aur_info")
	if err != nil {
		return err
	}
	if !containsString(cols, "last_sync_error") {
		if _, err := s.db.Exec("ALTER TABLE aur_info ADD COLUMN last_sync_error TEXT DEFAULT NULL;"); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateUpstreamInfo() error {
	cols, err := s.getTableColumns("upstream_info")
	if err != nil {
		return err
	}
	has := func(c string) bool { return containsString(cols, c) }
	hasURL := has("upstream_url")
	hasLicense := has("upstream_license")
	hasLicenseID := has("upstream_license_id")
	hasLastChecked := has("last_checked")
	hasStatus := has("upstream_url_status")

	var licenseType string
	_ = s.db.QueryRow("SELECT COALESCE((SELECT typeof(upstream_license_id) FROM upstream_info LIMIT 1), 'null')").Scan(&licenseType)
	needsLicenseMigration := licenseType == "integer" || licenseType == "null"
	needsMigration := hasURL || hasLicense || !hasLicenseID || !hasStatus || needsLicenseMigration

	if needsMigration {
		var lastCheckedType string
		_ = s.db.QueryRow(`SELECT COALESCE((SELECT typeof("last_checked") FROM upstream_info LIMIT 1), 'null')`).Scan(&lastCheckedType)

		licenseSQL := "upstream_license_id"
		if needsLicenseMigration {
			licenseSQL = `CASE WHEN upstream_license_id IS NOT NULL THEN
				(SELECT '[' || json_quote(spdx_id) || ']' FROM enum_licenses WHERE id = upstream_license_id)
			 ELSE NULL END`
		} else if hasLicense || !hasLicenseID {
			licenseSQL = "CASE WHEN typeof(upstream_license) = 'integer' THEN CAST(upstream_license AS INTEGER) ELSE NULL END"
		}
		timeSQL := "NULL"
		if lastCheckedType == "text" {
			timeSQL = "CAST(strftime('%s', last_checked) AS INTEGER)"
		} else if hasLastChecked {
			timeSQL = "last_checked"
		}
		stmts := []string{
			"PRAGMA foreign_keys=OFF;",
			"DROP TABLE IF EXISTS upstream_info_new;",
			`CREATE TABLE upstream_info_new (
				software_id        INTEGER PRIMARY KEY,
				upstream_version   TEXT,
				upstream_license_id TEXT,
				last_checked       INTEGER,
				upstream_url_status TEXT DEFAULT NULL,
				FOREIGN KEY (software_id) REFERENCES software_info(software_id) ON DELETE CASCADE
			);`,
			"INSERT INTO upstream_info_new (software_id, upstream_version, upstream_license_id, last_checked) " +
				"SELECT software_id, upstream_version, " + licenseSQL + ", " + timeSQL + " FROM upstream_info;",
			"DROP TABLE upstream_info;",
			"ALTER TABLE upstream_info_new RENAME TO upstream_info;",
			"PRAGMA foreign_keys=ON;",
		}
		for _, stmt := range stmts {
			if _, err := s.db.Exec(stmt); err != nil {
				return dbErr(err)
			}
		}
	}

	cols, err = s.getTableColumns("upstream_info")
	if err != nil {
		return err
	}
	if !containsString(cols, "last_check_error") {
		if _, err := s.db.Exec("ALTER TABLE upstream_info ADD COLUMN last_check_error TEXT DEFAULT NULL;"); err != nil {
			return dbErr(err)
		}
	}
	return nil
}
