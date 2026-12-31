// seed.go 插入默认设置项、编程语言与 License 种子数据（表为空时）。
package store

type defaultSetting struct {
	key, value, description, category string
}

var defaultSettings = []defaultSetting{
	{"aur_username", "zxp19821005", "AUR 维护者用户名", "aur"},
	{"aur_packages_dir", "/run/media/zxp/LocalBak/git/My_AUR_Files", "本地 AUR 包文件目录", "aur"},
	{"aur_batch_size", "50", "AUR 批量查询每批数量上限（最大100）", "aur"},
	{"aur_batch_interval", "5", "AUR 批量查询间隔时间（秒）", "aur"},
	{"aur_use_metadata_archive", "1", "AUR 批量同步优先使用全量元数据归档（0=改用 RPC v5 分批查询）", "aur"},
	{"backup_dir", "/run/media/zxp/Backup/Linux/ZST", "默认备份目录", "backup"},
	{"github_backup_repo", "https://github.com/zxp19821005/My_AUR_Files", "GitHub 备份仓库地址", "backup"},
	{"show_tray_icon", "true", "是否显示系统托盘图标", "general"},
	{"close_action", "minimize_to_tray", "关闭窗口动作 (minimize_to_tray/exit)", "general"},
	{"log_max_size", "10485760", "单个日志文件大小上限（字节），默认 10MB", "log"},
	{"log_max_files", "7", "保留的日志文件最大数量，默认 7", "log"},
	{"log_dir", "", "日志文件存储目录（留空则使用默认配置目录下的 logs 子目录）", "log"},
	{"log_prefix", "applog", "日志文件名前缀（完整文件名为 前缀-YYYY-MM-DD.log）", "log"},
	{"github_token", "", "GitHub Personal Access Token（用于提高 API 速率限制）", "checker"},
	{"gitee_token", "", "Gitee 私人令牌（access_token，用于提高 API 速率限制）", "checker"},
	{"gitlab_token", "", "GitLab Personal Access Token（用于提高 API 速率限制）", "checker"},
	{"http_timeout", "30", "HTTP 请求超时时间（秒）", "checker"},
	{"http_retry_count", "2", "HTTP 请求失败重试次数", "checker"},
	{"github_cache_ttl", "3600", "GitHub tags 缓存有效期（秒），默认 3600", "checker"},
	{"list_page_size_software", "auto", "软件管理列表每页显示行数", "list"},
	{"list_page_size_update", "auto", "软件更新列表每页显示行数", "list"},
	{"list_page_size_backup", "auto", "备份管理列表每页显示行数", "list"},
	{"list_page_size_cache", "auto", "缓存管理列表每页显示行数", "list"},
	{"list_page_size_proxy", "auto", "代理管理列表每页显示行数", "list"},
	{"list_page_size_license", "auto", "License管理列表每页显示行数", "list"},
	{"list_page_size_language", "auto", "编程语言管理列表每页显示行数", "list"},
	{"list_page_size_log", "auto", "日志查看列表每页显示行数", "list"},
	{"cache_dir_system", "/var/cache/pacman/pkg", "系统 pacman 缓存目录", "cache"},
	{"cache_dir_system_enabled", "true", "是否启用系统缓存目录", "cache"},
	{"cache_dir_paru", "", "paru AUR 助手缓存目录（留空则不使用）", "cache"},
	{"cache_dir_paru_enabled", "true", "是否启用 paru 缓存目录", "cache"},
	{"cache_dir_yay", "", "yay AUR 助手缓存目录（留空则不使用）", "cache"},
	{"cache_dir_yay_enabled", "true", "是否启用 yay 缓存目录", "cache"},
	{"cache_dirs_custom", "", "自定义缓存目录配置（JSON 格式）", "cache"},
	{"memory_cache_enabled", "true", "是否启用内存缓存（将常用数据缓存到内存，减少数据库查询）", "memory_cache"},
	{"memory_cache_size", "100", "内存缓存条目上限（超出后按最近最少使用淘汰）", "memory_cache"},
	{"memory_cache_ttl", "300", "内存缓存有效期（秒），0 表示永不过期", "memory_cache"},
	{"memory_cache_write_interval", "60", "内存缓存自动写盘周期（秒），0 表示关闭定时写（仅退出时写）", "memory_cache"},
	{"memory_cache_dir", "", "内存缓存写入目录（留空使用默认配置目录下的 cache 子目录）", "memory_cache"},
}

var seedLanguages = []struct {
	name, short, keywords, exclude string
	fallback                       bool
}{
	{"Rust", "rs", "rust, rustup, cargo, rust-*, cargo-*", "", false},
	{"TypeScript", "ts", "nodejs, nodejs-*, npm, yarn, pnpm, nvm, bun, deno, typescript", "electron*", false},
	{"Python", "py", "python, python-*, python2*, python3*, pypy*", "", false},
	{"Go", "go", "go, golang, golang-*", "", false},
	{"C/C++", "c", "gcc, clang, g++, cmake, meson, ninja, make, autoconf, automake, libtool, pkgconf, qmake, extra-cmake-modules, qt5-*, qt6-*", "", true},
	{"Java", "java", "java-runtime, java-environment, java-*, jdk*, jre*, openjdk*, maven, gradle, ant", "", false},
	{"Kotlin", "kt", "kotlin, kotlin-*", "", false},
	{"C#", "cs", "dotnet*, mono, mono-*", "", false},
	{"Ruby", "rb", "ruby, ruby-*", "", false},
	{"PHP", "php", "php, php-*", "", false},
	{"Electron", "el", "electron*", "", false},
	{"Dart", "da", "dart, dart-*, flutter, flutter-*", "", false},
}

var seedLicenses = []struct{ spdx, full string }{
	{"MIT", "MIT License"},
	{"Apache-2.0", "Apache License 2.0"},
	{"BSD-3-Clause", "BSD 3-Clause License"},
	{"BSD-2-Clause", "BSD 2-Clause License"},
	{"ISC", "ISC License"},
	{"Unlicense", "The Unlicense"},
	{"MPL-2.0", "Mozilla Public License 2.0"},
	{"LGPL-3.0-only", "GNU Lesser General Public License v3.0 only"},
	{"GPL-3.0-only", "GNU General Public License v3.0 only"},
	{"GPL-2.0-only", "GNU General Public License v2.0 only"},
	{"AGPL-3.0-only", "GNU Affero General Public License v3.0 only"},
	{"CC0-1.0", "Creative Commons Zero v1.0 Universal"},
}

func (s *Store) seedDefaults() error {
	for _, d := range defaultSettings {
		if _, err := s.db.Exec(
			"INSERT OR IGNORE INTO settings (key, value, description, category) VALUES (?, ?, ?, ?)",
			d.key, d.value, d.description, d.category,
		); err != nil {
			return dbErr(err)
		}
	}
	for _, l := range seedLanguages {
		if _, err := s.db.Exec(
			"INSERT OR IGNORE INTO enum_programming_languages (name, short_name, depends_keywords, exclude_keywords, is_fallback) VALUES (?, ?, ?, ?, ?)",
			l.name, l.short, l.keywords, l.exclude, boolToInt(l.fallback),
		); err != nil {
			return dbErr(err)
		}
	}
	for _, lic := range seedLicenses {
		if _, err := s.db.Exec(
			"INSERT OR IGNORE INTO enum_licenses (spdx_id, full_name) VALUES (?, ?)",
			lic.spdx, lic.full,
		); err != nil {
			return dbErr(err)
		}
	}
	return nil
}
