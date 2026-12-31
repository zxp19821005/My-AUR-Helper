// settings.go 实现 settings 表的查询与写入。
package store

import (
	"database/sql"

	"github.com/zxp19821005/My-AUR-Helper/internal/model"
)

// GetAllSettings 获取所有设置项（按分类和键名排序）。
func (s *Store) GetAllSettings() ([]model.Setting, error) {
	rows, err := s.db.Query("SELECT id, key, value, description, category, created_at FROM settings ORDER BY category, key")
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []model.Setting
	for rows.Next() {
		var st model.Setting
		var desc, created sql.NullString
		if err := rows.Scan(&st.ID, &st.Key, &st.Value, &desc, &st.Category, &created); err != nil {
			return nil, dbErr(err)
		}
		if desc.Valid {
			st.Description = &desc.String
		}
		if created.Valid {
			st.CreatedAt = &created.String
		}
		out = append(out, st)
	}
	return out, dbErr(rows.Err())
}

// GetSetting 根据键名获取单个设置；不存在返回 (nil, nil)。
func (s *Store) GetSetting(key string) (*model.Setting, error) {
	var st model.Setting
	var desc, created sql.NullString
	err := s.db.QueryRow(
		"SELECT id, key, value, description, category, created_at FROM settings WHERE key=?1", key,
	).Scan(&st.ID, &st.Key, &st.Value, &desc, &st.Category, &created)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	if desc.Valid {
		st.Description = &desc.String
	}
	if created.Valid {
		st.CreatedAt = &created.String
	}
	return &st, nil
}

// GetSettingValue 获取设置值；不存在或为空时返回 ("" , false)。
func (s *Store) GetSettingValue(key string) (string, bool) {
	st, err := s.GetSetting(key)
	if err != nil || st == nil || st.Value == "" {
		return "", false
	}
	return st.Value, true
}

// SetSetting 设置配置值（不存在则创建，存在则更新）。
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		"INSERT INTO settings (key, value) VALUES (?1, ?2) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		key, value,
	)
	return dbErr(err)
}

// SetSettingWithMeta 设置配置值；键不存在时以给定描述与分类新建，已存在时仅更新 value。
func (s *Store) SetSettingWithMeta(key, value, description, category string) error {
	_, err := s.db.Exec(
		"INSERT INTO settings (key, value, description, category) VALUES (?1, ?2, ?3, ?4) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		key, value, description, category,
	)
	return dbErr(err)
}
