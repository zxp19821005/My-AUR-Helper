# P3 移植报告：MyGo 页面替换与数据兼容

日期：2026-12-31
依据：`docs/MIGRATION_SPEC.md` §14（页面与交互契约）、§15（88 个命令等价服务）、§17 P3

## 交付模块

| 领域 | 新增文件 | 说明 |
|---|---|---|
| 模型 | `internal/model/types_extra.go` | `DashboardStats`、`EnumLicense`、`EnumProgrammingLanguage`、`ProxyTest`、`SoftwareDetail`、`SoftwareUpdate*` |
| store | `stats.go` `enums.go` `proxies.go` `software_detail.go` | 仪表盘单 SQL 聚合、License/语言 CRUD 与冲突 upsert、代理与测试统计关联、详情/相邻包/更新候选/上游版本查询 |
| 日志 | `internal/logging/logger.go` `reader.go` | 文件日志初始化、按天文件、超限轮转（`{prefix}-{date}.{n}.log`）、保留数量清理、行解析、增量读取、清空当天日志 |
| 服务 | `internal/service/software.go` `dashboard.go` `settings.go` `enums.go` `memcache.go` `logs.go` `proxy.go` | 软件 CRUD/批量删除、仪表盘、设置缓存失效、枚举与 SPDX 同步、内存缓存、日志服务（含 `FrontendLog`）、代理抓取/下载解析/增删改查/单测与批量测试 |
| 服务 | `fileops_scan.go` `fileops_paths.go` `fileops_backup.go` `fileops_dedup.go` `fileops_cachebackup.go` | 包文件名解析（epoch）、缓存目录与安全扫描（仅启用目录及其直接子目录）、备份路径/包路径校验、备份列表/扫描/删除、去重计划与执行、缓存备份到已有位置/子目录 |
| 服务 | `pkgbuild_io.go` `software_update.go` | 包名校验、PKGBUILD 读取、只改 `pkgver=`/`pkgrel=` 的改写与 diff、`PKGBUILD.bak` 备份写回、更新状态推导/预览/应用 |
| 服务 | `sysops_sudoers.go` `sysops_packages.go` `sysops_cache.go` | sudoers 模板与 NOPASSWD 探测、pacman 安装（持锁）、sudoers 检查/命令生成、缓存清理、GitHub tags 缓存清理与统计、`pacman -Qi/-Qq` 查询 |
| 界面 | `main.go` `app.go` `ui_common.go` `dialogs.go` | 启动（DB→日志→缓存→窗口→托盘）、路由与侧栏双向同步、全局确认/输入/文本对话框、全局任务进度与取消 |
| 界面 | `view_dashboard.go` `view_dashboard_tools.go` | 仪表盘统计卡片、更新占比进度条、模块入口、维护工具（URL 校验/AUR 搜索/tags 缓存维护/已安装包与版本查询） |
| 界面 | `view_settings.go` | 分类标签页、本地草稿 + 保存/重置、令牌仅显示已配置/未配置且留空保留、内存缓存状态/flush/clear、日志设置即时生效 |
| 界面 | `view_proxy.go` `view_proxy_parts.go` | 代理列表/类型筛选/搜索/分页/多选、抓取/下载解析/本地解析/清空、批量测试、编辑/启用/单测/删除 |
| 界面 | `view_packages.go` `view_packages_actions.go` `view_pkg_form.go` | 软件表格（版本按 `version.CompareVercmp` 排序）、搜索/状态/类型/检查器筛选、分页读 `list_page_size_software`、多选按 `pkgname` 同步、检查/同步/维护者同步/PKGBUILD 同步/导入/新增/批量删除、新增/编辑表单 |
| 界面 | `view_package_detail.go` `view_package_detail_parts.go` | 区块顺序：描述→上游地址→依赖→语言 → 自动检查/测试版本/二进制/检查器/跳过检查 → 分隔线 → 侧卡片（版本/许可证/语言/错误）→ 工具栏（检查/AUR/编辑/删除/上一个/下一个） |
| 界面 | `view_backup.go` `view_backup_toolbar.go` | 备份列表/子目录与架构筛选/分页/多选、扫描/清空/去重/删除/安装信息/批量安装（sudoers 检测） |
| 界面 | `view_cache.go` `view_cache_toolbar.go` | 缓存列表/架构筛选/分页/多选、扫描所有/指定目录、清空/删除、备份新版到已有位置/备份到子目录、清理系统/自定义缓存、免密命令、信息/安装 |
| 界面 | `view_updates.go` | `is_outdated` 列表/状态筛选/分页/多选、dry-run diff 预览对话框、应用写回（结果 toast + 刷新） |
| 界面 | `view_license.go` `view_language.go` `view_logs.go` | 许可证 CRUD + SPDX 同步；语言 CRUD；日志级别筛选/搜索/分页（`list_page_size_log` 默认 12）/清空当天 |

## §14 页面契约对照

| 旧视图 | 新路由 | 说明 |
|---|---|---|
| Dashboard | `/` | 一次聚合 `DashboardStats`，全部模块计数 + 需更新占比 + 入口 + 维护工具 |
| PackageList | `/packages` | 虚拟表格 + 筛选 + 分页 + 多选（pkgname 键） + 批量任务 |
| PackageDetail | `/packages/{pkgname}` | 按硬约定区块顺序；状态行保存保留 `is_outdated` 与语言 |
| SoftwareUpdate | `/updates` | 状态筛选 + 预览 diff + 写回（不改 DB） |
| BackupManager | `/backup` | 扫描/清空/去重/删除/安装（sudoers 模板与旧版逐字一致） |
| CacheManager | `/cache` | 扫描/备份/清理/安装（免密检测与命令文本展示） |
| ProxySettings | `/proxy` | 抓取/解析/清空/测试/启用/编辑 |
| Settings | `/settings` | 原弹出窗口改为主窗口内路由页面，多分类标签页；草稿+保存/重置；令牌脱敏 |
| LicenseManager / LanguageManager / LogViewer | `/licenses` `/languages` `/logs` | 同上，以路由页面实现 |
| PageToolbar 三段式 | 各列表页工具栏 | 操作按钮组与筛选/搜索分区排列；搜索框恒渲染 |

说明：旧版 `Settings` 等为独立弹出窗口，新应用统一为主窗口内路由页面（无多窗口开销），交互语义（分类、草稿、保存/重置、令牌不落日志）保持一致。

## §15 命令覆盖对照（88 个）

| 领域 | 命令 | Go 服务方法 | 界面入口 |
|---|---|---|---|
| 软件 CRUD | `list_software` `list_software_view` `get_software_list_entry` `get_software` `get_software_detail` `get_prev_next_software` `search_software` `add_software` `update_software` `set_software_license` `set_software_language` `delete_software` `batch_delete_software` | `SoftwareService.*` / `store.*` | 软件管理、软件详情、新增/编辑表单 |
| 同步/导入 | `sync_from_aur` `update_aur_info` `sync_from_pkgbuild` `sync_packages_by_maintainer` `search_aur_packages` `import_aur_package` `preload_github_tag_cache` | `SyncService.*`、`service.SyncFromPkgbuild`、`service.PreloadGitHubTagCache` | 软件管理工具栏、仪表盘维护工具、详情页 |
| 上游检查 | `check_all_upstream` `check_selected_upstream` `check_upstream_version` `validate_upstream_urls` | `CheckService.*`、`service.ValidateUpstreamURLs` | 软件管理/详情检查按钮、仪表盘维护工具 |
| 软件更新 | `list_software_updates` `preview_software_updates` `apply_software_updates` | `SoftwareUpdateService.*` | 软件更新页 |
| 仪表盘/日志/设置/枚举 | `get_dashboard_stats` `get_logs` `get_new_logs` `clear_logs` `apply_log_settings` `get_settings` `get_setting` `set_setting` `get_licenses` `get_license` `add_license` `update_license` `delete_license` `sync_licenses_from_spdx` `get_languages` `upsert_language` `delete_language` `frontend_log` | `DashboardService`、`LogService`、`SettingsService`、`EnumService`、`service.Validate...` 等 | 仪表盘、日志查看、设置页、许可证页、语言页 |
| 内存缓存 | `get_memory_cache_stats` `flush_memory_cache` `clear_memory_cache` | `MemoryCacheService.*` | 设置 → 内存缓存 |
| 代理 | `get_proxies` `fetch_proxy_sources` `download_proxy_file` `parse_proxy_file` `clear_proxy_tables` `set_proxy_active` `delete_proxy` `update_proxy` `test_proxy` `test_proxies_batch` `test_proxy_single` | `ProxyService.*` | 代理设置页 |
| 扫描/备份/缓存 | `scan_pkg_files_cmd` `list_cache_software` `scan_all_cache_dirs` `clear_cache_software` `backup_cache_to_existing` `backup_cache_to_subdirectory` `scan_backup_directory` `list_backup_subdirectories` `deduplicate_backups` | `fileops_*.go` 函数、`store.GetAllCacheEntries/ClearCacheSoftware/...` | 缓存管理页、备份管理页 |
| 系统/安装/清理 | `list_backup_software` `clear_backup_software` `delete_backup` `get_package_file_info` `check_sudoers_config` `get_sudoers_command` `install_backup_package` `get_cache_package_info` `install_cache_package` `check_cache_install_sudoers` `get_cache_install_sudoers_command` `clean_system_cache` `clean_custom_cache_dirs` `check_cache_cleanup_sudoers` `get_cache_cleanup_sudoers_command` `clear_github_tag_cache` `clear_expired_github_tag_cache` `get_github_tag_cache_stats` `get_package_version` `list_installed_packages` | `service.*`（sysops 系列） | 备份管理、缓存管理、仪表盘维护工具 |

合计覆盖 §15 全部 88 个命令，均有等价 Go 服务方法并在界面提供入口（少数查询类操作展示为文本对话框）。

## 旧库兼容验证

使用 `legacy-db/my_aur_helper.db.gz` 解压副本（迁移前基线）：

| 项 | 值 |
|---|---|
| `software_info` / `list_software_view` | 2030 条 |
| `is_outdated=1`（迁移前 SQL） | 302 |
| 迁移后 `GetDashboardStats().PkgOutdated` 与列表统计 | 302（一致） |
| `upstream_info` | 1983 |
| `backup_software`（列表接口） | 514 |
| `cache_software` | 1 |
| `github_tag_cache` | 1213 |
| `proxies_info` | 38 |
| `enum_licenses` / `enum_programming_languages` | 762 / 165 |

`TestLegacyDatabaseCompatibility`（store 层）与 `TestLegacyDatabaseInUI`（根包 UI 层）均通过：旧库直接打开迁移后 2030 条不丢失，`is_outdated` 302 一致，仪表盘与软件管理页均显示 2030 条。

## 测试覆盖（P3 新增）

| 测试文件 | 覆盖 |
|---|---|
| `internal/logging/logging_test.go` | 日志行解析、写入/轮转/文件数限制、增量读取偏移与文件切换、清空当天日志、缺失目录返回空 |
| `internal/store/p3_test.go` | 仪表盘统计计数、License/语言 upsert 与排序/ID 解析、代理 CRUD/去重/测试统计关联/清空、软件详情字段/许可证/上下导航/更新候选/上游版本 |
| `internal/service/p3_core_test.go` | 软件 CRUD/批量删除/许可证/语言、设置缓存失效、仪表盘、枚举 CRUD、PKGBUILD 解析与改写（换行保留、缺 `pkgver` 报错）、路径校验、`BackupAndWrite` |
| `internal/service/p3_update_test.go` | `deriveStatus` 四态、未配置目录报错、列表/预览不写盘/应用写回/应用后状态 `local_updated` |
| `internal/service/p3_fileops_test.go` | 包文件名解析（含 epoch）、路径穿越与扩展名拒绝、扫描目录限制、去重计划与执行（文件/悬空记录/受保护路径）、缓存备份到子目录/已有位置、sudoers 模板与 NOPASSWD 识别、pacman 三层规则 |
| `app_test.go`（根包） | 仪表盘与侧栏导航、软件列表搜索/详情/状态保存、新增/编辑表单、设置草稿保存与重置、备份/缓存/代理/许可证/语言/日志页面渲染、更新预览/写回、未配置目录报错 |
| `legacy_ui_test.go`（根包） | 旧库副本端到端：迁移前后统计一致、2030 条、302 条 `is_outdated`、UI 显示 2030 条 |

## 校验命令与结果

```bash
./dev.sh check
# 格式检查通过（gofmt -l . 为空）
# go vet 通过
# go test -count=1 ./... 全部通过
```

## 已知差异 / 后续（P4）

- P4 仍待完成：`./dev.sh build` 打包产物、替换旧 Tauri 版本、旧仓归档说明与日常使用回归。
- 旧版独立弹窗（Settings/License/Language/Log）在本版为路由页面；如后续需要独立窗口可复用同一页面视图。
- UI 中部分大型查询（AUR 搜索、已安装包列表）以文本对话框展示结果，便于直接复制。
