// migrations_enum.go 负责 enum_programming_languages 与 enum_licenses 表的迁移。
package store

func (s *Store) migrateEnumProgrammingLanguages() error {
	cols, err := s.getTableColumns("enum_programming_languages")
	if err != nil {
		return err
	}
	needs := containsString(cols, "description") || containsString(cols, "file_extensions") ||
		containsString(cols, "build_system") || containsString(cols, "build_command")
	if !needs {
		if !containsString(cols, "short_name") {
			if _, err := s.db.Exec("ALTER TABLE enum_programming_languages ADD COLUMN short_name TEXT;"); err != nil {
				return dbErr(err)
			}
		}
		return nil
	}
	if _, err := s.db.Exec("PRAGMA foreign_keys=OFF;"); err != nil {
		return dbErr(err)
	}
	stmts := []string{`CREATE TABLE enum_programming_languages_new (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		name        TEXT NOT NULL UNIQUE,
		short_name  TEXT
	);`}
	if containsString(cols, "short_name") {
		stmts = append(stmts, `INSERT INTO enum_programming_languages_new (id, name, short_name)
			SELECT id, name, short_name FROM enum_programming_languages;`)
	} else {
		stmts = append(stmts, `INSERT INTO enum_programming_languages_new (id, name, short_name)
			SELECT id, name, SUBSTR(name, 1, 2) FROM enum_programming_languages;`)
	}
	stmts = append(stmts,
		"DROP TABLE enum_programming_languages;",
		"ALTER TABLE enum_programming_languages_new RENAME TO enum_programming_languages;",
		"PRAGMA foreign_keys=ON;",
	)
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}

func (s *Store) migrateEnumLicenses() error {
	cols, err := s.getTableColumns("enum_licenses")
	if err != nil {
		return err
	}
	if len(cols) <= 3 {
		return nil
	}
	stmts := []string{
		"PRAGMA foreign_keys=OFF;",
		`CREATE TABLE enum_licenses_new (
			id        INTEGER PRIMARY KEY AUTOINCREMENT,
			spdx_id   TEXT NOT NULL UNIQUE,
			full_name TEXT NOT NULL
		);`,
		"INSERT INTO enum_licenses_new (id, spdx_id, full_name) SELECT id, spdx_id, full_name FROM enum_licenses;",
		"DROP TABLE enum_licenses;",
		"ALTER TABLE enum_licenses_new RENAME TO enum_licenses;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return dbErr(err)
		}
	}
	return nil
}
