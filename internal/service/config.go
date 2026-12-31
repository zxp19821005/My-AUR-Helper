// config.go 提供从 settings 表读取检查/同步参数的辅助函数。
package service

import (
	"strconv"
	"strings"

	"github.com/zxp19821005/My-AUR-Helper/internal/store"
)

// settingInt 读取整型设置，缺失或非法时返回默认值。
func settingInt(st *store.Store, key string, def int) int {
	raw, ok := st.GetSettingValue(key)
	if !ok {
		return def
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return def
	}
	return v
}

// settingBool 读取布尔设置，缺失时返回默认值。
func settingBool(st *store.Store, key string, def bool) bool {
	raw, ok := st.GetSettingValue(key)
	if !ok {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off", "":
		return false
	case "1", "true", "yes", "on":
		return true
	default:
		return def
	}
}

// aurBatchSize 读取 aur_batch_size（默认 50，上限 100）。
func aurBatchSize(st *store.Store) int {
	n := settingInt(st, "aur_batch_size", 50)
	if n < 1 {
		n = 50
	}
	if n > 100 {
		n = 100
	}
	return n
}

// aurBatchInterval 读取 aur_batch_interval（默认 5 秒，最小 0）。
func aurBatchInterval(st *store.Store) int {
	n := settingInt(st, "aur_batch_interval", 5)
	if n < 0 {
		n = 0
	}
	return n
}

// aurUseArchive 读取 aur_use_metadata_archive（默认 true）。
func aurUseArchive(st *store.Store) bool {
	return settingBool(st, "aur_use_metadata_archive", true)
}

// settingString 读取字符串设置项，缺失或为空时返回默认值。
func settingString(st *store.Store, key, def string) string {
	if v, ok := st.GetSettingValue(key); ok && v != "" {
		return v
	}
	return def
}
