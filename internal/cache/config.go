// config.go 定义内存缓存配置与默认目录。
package cache

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 配置项在 settings 表中的键名（与旧版 seed.rs 默认值一致）。
const (
	KeyEnabled       = "memory_cache_enabled"
	KeySize          = "memory_cache_size"
	KeyTTL           = "memory_cache_ttl"
	KeyWriteInterval = "memory_cache_write_interval"
	KeyDir           = "memory_cache_dir"
)

// Config 是内存缓存配置。
type Config struct {
	Enabled           bool
	MaxEntries        int
	TTLSecs           int64
	WriteIntervalSecs uint64
	Dir               string
}

// DefaultConfig 返回默认配置。
func DefaultConfig() Config {
	return Config{
		Enabled:           true,
		MaxEntries:        100,
		TTLSecs:           300,
		WriteIntervalSecs: 60,
		Dir:               DefaultCacheDir(),
	}
}

// DefaultCacheDir 返回默认缓存写入目录：~/.config/com.zxp19821005.aur-helper/cache。
func DefaultCacheDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	return filepath.Join(base, "com.zxp19821005.aur-helper", "cache")
}

// ConfigFromLookup 从键值查询函数读取配置；缺失/非法项回退默认值。
func ConfigFromLookup(get func(key string) (string, bool)) Config {
	read := func(key, def string) string {
		if v, ok := get(key); ok && v != "" {
			return v
		}
		return def
	}
	cfg := Config{}
	cfg.Enabled = read(KeyEnabled, "true") == "true"
	maxEntries, err := strconv.Atoi(read(KeySize, "100"))
	if err != nil {
		maxEntries = 100
	}
	if maxEntries < 1 {
		maxEntries = 1
	}
	cfg.MaxEntries = maxEntries
	ttl, err := strconv.ParseInt(read(KeyTTL, "300"), 10, 64)
	if err != nil {
		ttl = 300
	}
	if ttl < 0 {
		ttl = 0
	}
	cfg.TTLSecs = ttl
	interval, err := strconv.ParseUint(read(KeyWriteInterval, "60"), 10, 64)
	if err != nil {
		interval = 60
	}
	cfg.WriteIntervalSecs = interval
	cfg.Dir = expandDir(read(KeyDir, ""))
	return cfg
}

func expandDir(raw string) string {
	if raw == "" {
		return DefaultCacheDir()
	}
	if raw == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return DefaultCacheDir()
	}
	if strings.HasPrefix(raw, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, raw[2:])
		}
	}
	return raw
}
