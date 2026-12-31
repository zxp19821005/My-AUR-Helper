# My-AUR-Helper 迁移规范（MIGRATION_SPEC）

> **用途**：旧项目（Rust + Tauri v2 + Vue）归档为 `My-AUR-Helper-Tauri-Rust` 后，新项目（Go + MyGo 原生 UI）按本文件复刻行为。
> **地位**：本文件是行为契约。`docs/` 下旧文档（`DATABASE.md`、`API.md`、`ARCHITECTURE.md`）存在漂移，**与代码冲突时以代码和本文件为准**。
> **配套**：`docs/TEST_SEMANTICS.md` 记录旧项目 167 个测试各自锁定的行为，是移植验收的硬标准。
> **旧项目基线**：commit `aec7d8c`（2026-12-01），201 个 Rust 文件、88 个命令、12 个视图、167 个测试。

---

## 1. 硬性总则（先读）

1. **行为优先于结构**：新项目可以重新设计包结构，但旧项目已验证的语义（版本比较、正则语义、缓存状态机、权限边界）必须逐条兑现。
2. **数据兼容**：新程序应能**直接打开旧 SQLite 文件**（路径见 §3.1）。用户现有数据：`software_info` 2030 条、`upstream_info` 1983 条、`github_tag_cache` 1213 条、`backup_software` 514 条。破坏兼容 = 用户重配 2000 个包。
3. **不要"顺手优化"语义**：旧项目里很多看起来怪异的规则（如 `1.2.3_beta > 1.2.3`、`1.2.3+build1 > 1.2.3`、asset 正则对 tag 零命中）都是真实缺陷换来的，见 §5/§6/§13。
4. **单测等价**：`TEST_SEMANTICS.md` 的 167 条必须都有对应的 Go 测试，且语义一致。
5. **旧库并发**：迁移期新旧程序**不要同时写同一个 DB**。新程序 POC 阶段请复制一份 DB 或用副本路径。

---

## 2. 运行环境与路径

| 项 | 值 |
|---|---|
| 平台 | 仅 Arch Linux，个人使用 |
| 配置根目录 | `~/.config/com.zxp19821005.aur-helper`（由 `dirs::config_dir()` + `com.zxp19821005.aur-helper` 组成） |
| 数据库 | `<配置根目录>/my_aur_helper.db`（SQLite，当前约 4.5 MB，WAL 模式） |
| 日志目录 | `<配置根目录>/logs`（可设 `log_dir` 覆盖）；文件名 `{log_prefix}-YYYY-MM-DD.log`，默认 `applog` |
| 内存缓存目录 | `<配置根目录>/cache`（可设 `memory_cache_dir` 覆盖），文件 `settings.json` / `licenses.json` / `languages.json` |
| 代理规则文件 | `<配置根目录>/tmp/proxy_rules.js` |
| 旧应用标识 | `productName = "My AUR Helper"`，`identifier = "com.zxp19821005.aur-helper"` |

**Go 侧建议**：直接复用上述目录与文件名，不新建 `~/.config/xxx-go`。用 `os.UserConfigDir()` 拼接同名子目录。

启动初始化顺序（旧 `lib.rs`）：**DB → 日志 → 托盘 → 图标 → 内存缓存**；退出事件里把内存缓存 flush 一次。窗口关闭：读 `close_action`，`minimize_to_tray` 时隐藏窗口并阻止关闭；否则退出。

---

## 3. 数据模型（SQLite）

### 3.1 建表语句（与 `src-tauri/src/db/schema.rs` 一致）

```sql
CREATE TABLE IF NOT EXISTS software_info (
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
);

CREATE TABLE IF NOT EXISTS aur_info (
    software_id     INTEGER PRIMARY KEY,
    pkgdesc         TEXT,
    aur_version     TEXT,
    license_id      TEXT,
    last_updated    INTEGER,
    depends         TEXT,
    makedepends     TEXT,
    optdepends      TEXT,
    out_of_date     INTEGER,
    last_sync_error TEXT DEFAULT NULL,
    FOREIGN KEY (software_id) REFERENCES software_info(software_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS upstream_info (
    software_id        INTEGER PRIMARY KEY,
    upstream_version   TEXT,
    upstream_license_id TEXT,
    last_checked       INTEGER,
    upstream_url_status TEXT DEFAULT NULL,
    last_check_error   TEXT DEFAULT NULL,
    FOREIGN KEY (software_id) REFERENCES software_info(software_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS backup_software (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT NOT NULL DEFAULT '',
    filename     TEXT NOT NULL,
    epoch        INTEGER NOT NULL DEFAULT 0,
    pkgver       TEXT NOT NULL DEFAULT '',
    pkgrel       TEXT NOT NULL DEFAULT '1',
    arch         TEXT NOT NULL DEFAULT 'x86_64',
    subdirectory TEXT,
    full_path    TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS cache_software (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT NOT NULL DEFAULT '',
    filename        TEXT NOT NULL,
    epoch           INTEGER NOT NULL DEFAULT 0,
    pkgver          TEXT NOT NULL DEFAULT '',
    pkgrel          TEXT NOT NULL DEFAULT '1',
    arch            TEXT NOT NULL DEFAULT 'x86_64',
    cache_directory TEXT NOT NULL DEFAULT '',
    full_path       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS proxies_info (
    proxy_id    INTEGER PRIMARY KEY AUTOINCREMENT,
    proxy_name  TEXT NOT NULL,
    proxy_type  TEXT NOT NULL DEFAULT 'download',
    url         TEXT NOT NULL UNIQUE,
    is_active   INTEGER NOT NULL DEFAULT 1,
    strip_target_protocol INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS proxies_test (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    proxy_id      INTEGER NOT NULL,
    test_time     TEXT,
    avg_latency   INTEGER,
    success_count INTEGER NOT NULL DEFAULT 0,
    fail_count    INTEGER NOT NULL DEFAULT 0,
    last_test_status TEXT,
    FOREIGN KEY (proxy_id) REFERENCES proxies_info(proxy_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS enum_licenses (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    spdx_id   TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS enum_programming_languages (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL UNIQUE,
    short_name  TEXT
);

CREATE TABLE IF NOT EXISTS settings (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    key         TEXT NOT NULL UNIQUE,
    value       TEXT NOT NULL DEFAULT '',
    description TEXT,
    category    TEXT NOT NULL DEFAULT 'general',
    created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS github_tag_cache (
    owner            TEXT NOT NULL,
    repo             TEXT NOT NULL,
    last_synced_at   INTEGER NOT NULL,
    tag_count        INTEGER NOT NULL DEFAULT 0,
    data_json        TEXT NOT NULL DEFAULT '',
    cached_version   TEXT DEFAULT NULL,
    PRIMARY KEY (owner, repo)
);

CREATE INDEX IF NOT EXISTS idx_software_pkgname ON software_info(pkgname);
CREATE INDEX IF NOT EXISTS idx_software_outdated ON software_info(is_outdated);
CREATE INDEX IF NOT EXISTS idx_backup_software_filename ON backup_software(filename);
CREATE INDEX IF NOT EXISTS idx_cache_software_name ON cache_software(name);
CREATE INDEX IF NOT EXISTS idx_proxies_test_proxy ON proxies_test(proxy_id);
CREATE INDEX IF NOT EXISTS idx_settings_category ON settings(category);
```

### 3.2 字段语义与坑

- **`software_info.language_id`** 名字是单数，实际存 **JSON 数组字符串**（如 `[1,2]`），存的是语言 ID 列表。
- **`software_info.version_extract_regex`** 一字段两语义，见 §6.1，**最高优先级坑点**。
- **`aur_info.license_id / depends / makedepends / optdepends`** 均存 JSON 数组字符串（`license_id` 如 `["MIT"]`）。
- **`aur_info.out_of_date`**：0/1，来自 AUR RPC v5 `OutOfDate`（非空即 1）。
- **`aur_info.last_sync_error` / `upstream_info.last_check_error`**：上次失败原因，成功即清 NULL。
- **`upstream_info.upstream_version`**：写入的是**去掉首字符 `v` 后**的版本串（见 `selected.rs` 的 `strip_prefix('v')`）；写回/列表展示时再做 `UpstreamVersion::normalized`。
- **`proxies_info.proxy_type`**：`download` / `clone` / `raw` / `ssh`。
- **`proxies_info.strip_target_protocol`**：代理 URL 拼接约定，见 §12。
- **`proxies_test.last_test_status`**：最近一次测试状态。
- **`github_tag_cache.data_json`**：`{"tags":[...],"releases":[...]}` 或扁平数组 `[...]`，**解析必须兼容两种**。
- **迁移**：旧库存在历史表结构（缺 `name`/`pkgver`、多 `created_at` 等），旧程序启动时做了重建表迁移；新程序**至少只读兼容现网 schema**，若要改写旧库需复刻迁移语义（见 TEST_SEMANTICS `test_migrate_*`）。

### 3.3 枚举映射（以代码为准，`docs/DATABASE.md` 中 checker 说明已过期）

| 枚举 | ID → 值 |
|---|---|
| `CheckerType` | 1=`GitHubTags`, 2=`GitHubAPI`, 3=`Gitee`, 4=`GitLab`, 5=`Redirect`, 6=`Http`, 7=`Manual`(默认，未知 ID 回落此值), 8=`Browser` |
| `PackageType` | 1=`Compiled`, 2=`Binary`, 3=`Git`, 4=`AppImage`（未知 ID 回落 `Compiled`） |
| `UpstreamUrlStatus`（字符串） | `ok` / `not_found` / `forbidden` / `redirected` / `server_error` / `timeout` / `connection_error` / `other_error` |
| `SoftwareUpdateStatus` | `pending` / `local_updated` / `missing` / `no_upstream` |
| `ProxyType` | `download` / `clone` / `raw` / `ssh` |

### 3.4 错误模型（`AppError`）

序列化形状：`{"type": "<CODE>", "message": "..."}`。错误码：
`DATABASE_NOT_FOUND`、`DATABASE_CORRUPTED`、`DATABASE_ERROR`、`DATABASE_LOCKED`、`NETWORK_CONNECT`、`NETWORK_TIMEOUT`、`NETWORK_ERROR`、`FILE_NOT_FOUND`、`FILE_OPERATION`、`FILE_PERMISSION`、`SYSTEM_COMMAND`、`COMMAND_NOT_FOUND`、`PACKAGE_NOT_FOUND`、`CONFIG_ERROR`、`AUR_SYNC_ERROR`、`VERSION_CHECK_ERROR`、`BACKUP_ERROR`、`PARSE_ERROR`、`INVALID_INPUT`、`UNKNOWN`。

**可重试判定 `is_retryable`**：仅 `NETWORK_TIMEOUT`、`NETWORK_CONNECT` 可重试；5xx 记作 `NETWORK_ERROR` 当前**不可重试**。重试退避：初始 1s，每次翻倍；HTTP 检查器默认 `DEFAULT_MAX_RETRIES = 3`；`http_retry_count` 设置默认 `2`（用于检查管线）。

---

## 4. 设置项（settings 表）

首次初始化 `INSERT OR IGNORE` 的默认值（`db/seed.rs`）：

| key | 默认值 | 分类 | 说明 |
|---|---|---|---|
| `aur_username` | `zxp19821005` | aur | AUR 用户名（同步维护者包） |
| `aur_packages_dir` | `/run/media/zxp/LocalBak/git/My_AUR_Files` | aur | 本地 AUR 包目录 |
| `aur_batch_size` | `50` | aur | AUR 批量查询每批上限（最大 100） |
| `aur_batch_interval` | `5` | aur | 批量查询间隔（秒） |
| `aur_use_metadata_archive` | `1` | aur | `0/false/no/off` 时改用 RPC v5 分批 |
| `backup_dir` | `/run/media/zxp/Backup/Linux/ZST` | backup | 默认备份目录 |
| `github_backup_repo` | `https://github.com/zxp19821005/My_AUR_Files` | backup | 备份仓库 |
| `show_tray_icon` | `true` | general | 显示托盘 |
| `close_action` | `minimize_to_tray` | general | `minimize_to_tray` / `exit` |
| `log_max_size` | `10485760` | log | 单日志文件上限（字节） |
| `log_max_files` | `7` | log | 保留日志数 |
| `log_dir` | 空 | log | 留空用默认目录 |
| `log_prefix` | `applog` | log | 日志前缀 |
| `github_token` | 空 | checker | GitHub PAT |
| `gitee_token` | 空 | checker | Gitee token |
| `gitlab_token` | 空 | checker | GitLab token |
| `http_timeout` | `30` | checker | HTTP 超时（秒） |
| `http_retry_count` | `2` | checker | 失败重试次数 |
| `list_page_size_software/update/backup/cache/proxy/license/language` | `50` | list | 各列表分页行数 |
| `list_page_size_log` | `12` | list | 日志分页行数 |
| `cache_dir_system` | `/var/cache/pacman/pkg` | cache | 系统缓存目录 |
| `cache_dir_system_enabled` | `true` | cache | |
| `cache_dir_paru` / `cache_dir_paru_enabled` | 空 / `true` | cache | |
| `cache_dir_yay` / `cache_dir_yay_enabled` | 空 / `true` | cache | |
| `cache_dirs_custom` | 空 | cache | JSON 数组 `[{name,path,enabled}]` |
| `memory_cache_enabled` | `true` | memory_cache | |
| `memory_cache_size` | `100` | memory_cache | 条目上限（LRU） |
| `memory_cache_ttl` | `300` | memory_cache | 秒，0=永不过期 |
| `memory_cache_write_interval` | `60` | memory_cache | 自动写盘周期（秒），0=关闭 |
| `memory_cache_dir` | 空 | memory_cache | 留空用默认 `cache/` |

**代码内读取但未在 seed 中登记的键**（保留兼容）：

| key | 默认值 | 读取处 |
|---|---|---|
| `github_cache_ttl` | `86400`（秒） | `db/github_tag_cache.rs::get_cache_ttl_seconds` |
| `aur_packages_dir` 等通过 `get_setting` 直接取 |

种子数据另含：10 种编程语言（Rust/TypeScript/Python/Go/C/C++/Java/Kotlin/C#/Ruby/PHP）、SPDX License 列表（MIT、Apache-2.0、BSD-3-Clause、BSD-2-Clause、ISC、Unlicense、MPL-2.0、LGPL-3.0-only、GPL-3.0-only、GPL-2.0-only 等）。程序亦支持 `sync_licenses_from_spdx` 从 SPDX 同步。

**设置项 UI 约定**：设置页全部为「本地草稿 + 右下角保存/重置」。保存才写库；重置回退到**上次已保存值**（非默认值）。外观项走 localStorage，不入库。

---

## 5. 版本处理规范（必须逐字复刻）

### 5.1 解析与归一化

- **`AurVersion::parse(raw)`**（`versions/aur.rs`）：
  - 去首尾空白；`:` 前为数字则切为 `epoch`（u32，非法则 None 且不切割语义？实现：`epoch_str.parse::<u32>().ok()`，解析失败则 `epoch=None` 但 `rest` 仍取冒号后）。
  - 剩余部分用**最后一个 `-`** 切分，右侧**全为 ASCII 数字**才视为 `pkgrel`，否则整体为 `version`。
  - `normalized_version = version.replace('-', "_")` 再去掉 git describe 元数据（`\.r\d+\.g[a-f0-9]+$`）。
  - `validate()`：version 非空，且字符合法集 `[A-Za-z0-9._+~:]`。
- **`UpstreamVersion::cleanup`**（`versions/upstream.rs`）按顺序：
  1. 去前缀：按 `CleanupRules.prefixes` 顺序，命中**第一个**后 `break`；然后用正则 `^[vV]` 去掉 v/V。
     - 默认 prefixes：`release-`、`v`、`V`、`version-`、`ver-`、`tag-`
  2. 去后缀：默认 suffixes 顺序命中第一个：`-release`、`-uos`、`-arch`、`-linux`、`-debian`、`-ubuntu`、`-fedora`、`-centos`、`-alpha`、`-beta`、`-rc`、`-pre`、`-dev`、`-stable`、`-latest`；再用正则 `-(release|uos|arch|linux|debian|ubuntu|fedora|centos|el\d+|fc\d+|srpm|rpm|deb)$` 去一次。
  3. 去 git describe：`\.r\d+\.g[a-f0-9]+$`。
  4. 去构建元数据：`\+[a-zA-Z0-9.-]+$`。
  5. `-` → `_`；trim；结果为空则返回原输入。
  - `UpstreamVersion::normalized(raw)` 与 `parse(raw).normalized_version` **必须恒等**（有测试 `normalized_matches_parse` 守）。
- `CleanupRules` API：`add_prefix/remove_prefix/add_suffix/remove_suffix/clear_prefixes/clear_suffixes/extend_prefixes/extend_suffixes`；add 去重。

### 5.2 版本比较（`versions/comparison/parser.rs`）

自实现 vercmp（不是调 pacman）。规则：
- 先比 `epoch`（无 epoch 视为 0）。
- 比较主体前先拆 `pkgrel`：`split_pkgrel` 语义见测试 `test_pkgrel_not_positional`：**先比 pkgver，pkgver 相等才比 pkgrel；pkgrel 缺失视为 0**。即 `1.2-5 < 1.2.3-1`、`1.2.3-1 > 1.2.3`。
- 组件拆分 `split_components`：数字/字母切换处拆分；`~` 单独组件；`_` 保留在组件内；其他非字母数字字符作分隔。
- 单组件比较 `compare_component`：
  1. `~` 开头组件最小（`1.2.3~beta < 1.2.3`，`~alpha < ~beta`）；
  2. 预发布标记（`alpha`/`beta`/`rc`/`pre`/`dev` 开头）小于普通组件（`1.2.3rc1 < 1.2.3`）；
  3. 数字按数值比；数字 < 字母；字母按字典序；字母数字混合按上面拆分。
- **项目扩展语义（与系统 pacman vercmp 刻意不同，不要"修正"）**：
  - `1.0a > 1.0`（额外组件默认更大；系统 vercmp 为 `-1`）
  - `1.0~beta < 1.0`（tilde 视为预发布；系统 vercmp 为 `1`）
  - `1.2.3_beta > 1.2.3`（下划线不切分且字母组件大于空）
  - `1.2.3+build1 > 1.2.3`（`+` 被当分隔符后存在额外组件）
- 对照基准：`matches_system_vercmp_on_shared_semantics` 用本机 `vercmp` 校验共享语义，Go 版可保留类似可选对照但不要依赖系统命令作为唯一验收。

### 5.3 `compare_versions(aur_version, upstream_version)`（`versions/utils.rs`）

1. **git describe 快路径**：两边都含 `.rN.gHASH` 时，直接用 `compare_versions` 比较原始串（仅去掉**上游**的 `v/V` 前缀），保留 `rN` 和 hash → `2.0.1.r0.g30a6260 < v2.0.1.r5.g9a27946`。
2. 否则 `AurVersion::parse` + `UpstreamVersion::parse`；构造 AUR 可比较串 = `[epoch:]normalized_version[-pkgrel]`（**epoch 与 pkgrel 必须保留**，否则误报）；上游用 `normalized_version` 比较。
3. `is_outdated = cmp == LessThan`。
4. `is_outdated_with_aur_signal(aur, upstream, aur_flagged_out_of_date, pkgname)`：
   - `cmp == LessThan` → `true`；
   - `cmp == Equal && aur_flagged_out_of_date` → `true`（AUR `OutOfDate` 仅作补充信号，不覆盖 GreaterThan/Incomparable）；
   - 其他 `false`。

### 5.4 git 版本（`versions/git_version.rs`）

- `remove_git_describe_metadata`：删 `\.r\d+\.g[a-f0-9]+$`。
- `extract_commit_count`：`^r(\d+)\.[a-f0-9]+$` 取数字。
- `is_r_format`：`^r\d+\.[a-f0-9]{7,}$`（hash ≥ 7）。

### 5.5 提取结果清洗（`checkers/version_extract_clean.rs` + `checkers/utils`）

- `extract_version_with_regex(text, regex)`：有捕获组取**第一个捕获组**（`caps[1]`），无捕获组取整段匹配。
- `clean_version`：去 `v/V` 前缀、去 `appname-` 类前缀（取版本子串）、保留预发布后缀（`-alpha.16` 等）、保留 `-1` 这类 pkgrel 语义、无数字的非版本串原样返回。
- `normalize_extracted_version`：先 clean，再 `strip_file_extensions`，对已是干净版本号幂等；无点分版本时兜底取数字子串（`"build 5253"` → `"5253"`）。
- `strip_file_extensions`：剥离文件扩展名与架构/flavor 段：`8.2.92-amd64-web.deb`→`8.2.92`、`2.3.7.0-uos-amd64.deb`→`2.3.7.0`、`1.2.3.x86_64.rpm`→`1.2.3`、`1.0.0-alpha.16.deb`→`1.0.0-alpha.16`、`8.2.92-1.deb`→`8.2.92-1`。
  - 具体词表与顺序见 `version_extract_clean.rs`（移植时照搬测试用例做表驱动）。

---

## 6. 版本检查器体系

### 6.1 铁律：`version_extract_regex` 的两种语义

| 语义 | 例子 | 匹配对象 |
|---|---|---|
| **tag 正则** | `v10\.\d+\.\d+`、`^v?(\d+\.\d+\.\d+)`、`V(\d+\.\d+\.\d+)`、`ubuntu\s*(\d+\.\d+\.\d+\.\d+)` | **tag 名 / release tag** |
| **asset 正则** | `_(\d+\.\d+\.\d+)_amd64\.deb`、`x86_64.rpm`、`Plexamp-(\d+\.\d+\.\d+)\.AppImage`、`-(\d+\.\d+\.\d+)\.pacman`、`115br_v(\d+(?:\.\d+)*)\.deb`、`-linux-x64-`、`_linux_`、`[Vv](\d+(?:\.\d+)+)_linux` | **release 资产文件名** |

- 判定函数 `has_file_extension(regex)`（`checkers/github/graphql_batch_helpers.rs`）：正则里含文件扩展名（如 `.deb`、`.rpm`、`.AppImage`、`.pacman`）**或**平台/架构词（`linux`、`x86_64`、`amd64`、`aarch64`、`arm64` 等）即视为 asset 正则。
- **asset 正则拿去匹配 tag 名必然全 false**，会导致静默"未找到版本"，绝不能混用。
- 多包共用仓库时（如 `electron2-bin` 正则 `v2\.\d+\.\d+` vs `electron3-bin` 正则 `v3\.\d+\.\d+`；`kota-rina3/hokeshi` 内 `workbuddy-*`/`tenvideo-*`/`omofun-*`），**每个包各自用自己的正则**，不能共用"仓库最新版本"。
- 正则命中取捕获组 1，无捕获组取整体。

### 6.2 统一接口与结果

```
CheckOptions { check_test_versions: bool, check_binary_files: bool }
CheckResult { version: Option<String>, license: Option<String>, language_names: Vec<String> }
VersionChecker.check(client, upstream_url, pkgname, version_extract_regex, options) -> CheckResult
```

`finish_check(pkgname, version, license, language_names, missing_log)`：**显式传全部字段**（不要用默认值补全吞掉 `language_names`）；有版本记 info，无版本按 checker 记 debug 或静默或 warn（gitee/gitlab 静默，redirect warn 带上游 URL）。

### 6.3 各检查器行为

| 类型 | ID | 行为要点 |
|---|---|---|
| `GitHubTags` | 1 | 解析 owner/repo；`-git` 包走 git describe；否则 tags 分页取全部 tag → 提版本（正则/默认 clean）比较取最新；`check_test_versions` 控制是否接受预发布；返回仓库 languages（失败返回空不影响）。 |
| `GitHubAPI` | 2 | 并行取 license + languages；`-git` 走 git describe；`check_test_versions=true` 走 release 历史遍历（`release_history`）；否则 latest release：`check_binary_files` + 正则时校验资产、无匹配资产→`resolve_via_tags`；有匹配资产优先从资产文件名提版本，失败回退 `clean_version(tag)`；tag 不匹配正则→回退 tags；**资产启用时不 fallback 到 tags API**；releases 为空且未启用资产检查→回退 tags API。 |
| `Gitee` | 3 | API `https://gitee.com/api/v5/repos/{owner}/{repo}/releases/latest`，取 `tag_name`，有正则先提否则 clean；`Authorization: Bearer <token>`；非 2xx 返回空结果；不取 license/languages。 |
| `GitLab` | 4 | API `https://gitlab.com/api/v4/projects/{owner}%2F{repo}/releases/permalink/latest`，`PRIVATE-TOKEN` 头；URL 解析用**最后两段**作 owner/repo；同 Gitee 提取逻辑。 |
| `Redirect` | 5 | 跟踪重定向链；支持 `<meta http-equiv="refresh">`、内联 JS 字面 URL 跳转（`location.href=/replace/assign` 仅字面 http(s) URL）；从最终 URL / `Content-Disposition`（先 `percent_decode`，如 `%2B`→`+`）提版本；`resolve_url` 处理绝对/协议相对/相对路径；脚本兜底扫描上限 `MAX_SCRIPT_FETCH=12` 个、总字节预算 16MB。 |
| `Http` | 6 | GET 上游页面（UA `my-aur-helper/0.1`，指数退避重试；非 2xx 不重试直接报 `NetworkError`）；有正则先匹配 body，失败回退 `extract_version_from_html`，再兜底 `extract_version_from_url`；结果 `normalize_extracted_version`。**重试耗尽返回空结果而非 Err**。 |
| `Manual` | 7 | 不发网络请求，返回空 `CheckResult`；批量结果里以 `"manual"` 字符串标记。 |
| `Browser` | 8 | 需本机 Chromium/Chrome，JS 渲染页面后取文本提版本；URL 仅接受 `http://`/`https://`（`--no-sandbox`、`file://`、`javascript:` 一律拒绝）；`html_to_text` 需把相邻内联 `<span>` 拼接（`<span>V</span><span>3.4.2</span>` → `V3.4.2`）、块级元素之间分隔、剔除 `<script>`。 |

**全局 HTTP 默认**（`http_client.rs`）：`timeout_secs=30`、`connect_timeout_secs=10`、默认不用代理、跟随重定向；共享客户端为进程级单例。`proxy_utils::build_client(timeout, use_proxy)`：非 GitHub 域名一般不带代理，GitHub 请求单独用 `github_client`（`use_proxy=true`）。

**URL 构造与编码**（`checkers/github/api_urls.rs`）：`commits_url` 的 `sha` 必须对 `+` 编码为 `%2B`（如分支 `6.0+` → `6.0%2B`），否则 404；`tags_page_url` 固定 `per_page=100&page=N&sort=pushed_at&direction=desc`。

### 6.4 GitHub GraphQL 批量（`checkers/github/graphql_batch*`）

- 仅在**配置 GitHub Token** 时启用；无 Token 返回空结果并全部回落逐包 REST。
- 按 `(owner, repo)` 去重，每块最多 `MAX_REPOS_PER_QUERY=10` 个仓库，块间并行（JoinSet）。
- 查询 alias 命名：块内 `r0: repository(owner:"o", name:"r")`、`r1:` …
- **Schema 硬约束（违反即整批 `repository` 置 null，静默回落 REST）**：
  - `refs(orderBy: { field: TAG_COMMIT_DATE, direction: DESC }, first: N)`：`RefOrderField` **只有** `ALPHABETICAL` / `TAG_COMMIT_DATE`，**没有 `CREATED_AT`**；`first` 上限 **100**；**`Ref` 无 `pushedAt` 字段**。
  - `releases` 可取 `first: 50`（含 assets）。
  - 快照解析出 `tags`（按 `pushed_at` 降序，窗口=500 由多页/多次构成）、`releases`、`languages`、`license`。
- `-git` 包（`package_type == Git`）不走批量（git describe 无廉价 GraphQL 等价，走 REST）。
- 仓库 404 / 分块失败 → 该仓库不产结果，回落逐包 REST；该仓库也不进 `cache_map`，由 §6.5 补写。
- 版本选择 `select_version(snapshot, item, all_tags)`：
  - tag 正则：按 pushed_at 降序遍历 tags，首个匹配返回（捕获组优先）。
  - asset 正则：不匹配 tag 名；走 release 资产匹配（`release_tags.rs` 逻辑）：按版本形状筛候选 tag（pushed_at 倒序）→ 逐个取该 tag 的单个 release，用 asset 正则校验资产 → 首个命中即最新可用版本。
  - 无正则：`check_test_versions` 决定是否过滤 prerelease；否则取最新。
  - 渠道词（asset 正则含 `stable` / `canary` 等）：`channel_from_asset_regex` 提取渠道，`filter_by_channel` 只保留匹配渠道的 tag（`affine-([^-]+-stable)-linux-x64\.deb` → 仅 `v0.27.4` 这类无 prerelease 的 stable tag；`canary` → 仅含 canary 的 tag；无渠道词 → 保留全部）。

### 6.5 GitHub tags 缓存（`github_tag_cache` 表 + `software_sync/cache*.rs`）

- 键 `(owner, repo)`；TTL 读 `settings.github_cache_ttl`，默认 **86400 秒（24h）**。
- `data_json` 快照格式 `{"tags":[...],"releases":[...]}`（也兼容扁平 `[...]`）；`cached_version` 用于过期增量校验。
- 状态机 `check_and_extend_cache(owner, repo, regex)`（注意：这是唯一允许用 `reqwest::blocking` 的地方，在 Rust 里必须放 `std::thread::spawn` 里跑，否则 tokio panic；Go 版用普通 goroutine 即可）：
  - 无记录 → `Miss`；
  - `now - last_synced_at <= ttl` → `Hit`；
  - 过期 → 调 `releases/latest` 校验：与 `cached_version` 一致 → `Extend`（顺延 TTL）；不一致 → `Recalculate{new_version}`（用缓存 tags 重算并更新）；仓库不可达/无版本 → `Deleted`（清缓存）。
- `recompute_version_from_tags(tags, regex)`：
  - **配置了正则但无任一 tag 命中 → 必须返回 `None`，绝不回退到第一个 tag**（多应用仓库会串版本）；正则编译失败同样 `None`；
  - 仅「未配置正则」才取 `tags.first()`；
  - 命中优先取 `caps[1]`，无捕获组取整个匹配。
- **命中跳过两阶段**（`software_sync/cache.rs`）：对仓库下**全部**包逐个用各自正则重算；**只有全部能重算成功才把 `(owner,repo)` 加入 `skip_keys` 并直接用缓存版本生成结果**；只要有一个包重算为 `None`（典型：asset 正则包），**整个仓库不 skip**，全部放行到网络检查（否则该包既不命中结果也不进网络，静默丢失）。
- **补写**（`cache_fill.rs`）：批量检查结束后，对「GitHub 检查器 + 本次成功出版本 + 未被 GraphQL 快照覆盖 + 库中尚无缓存」的仓库，补拉 tags（`fill_tags`，正则传 `None`、最多 `MAX_TAG_PAGES=60` 页，空页停），写盘 `{"tags":tags,"releases":[]}`、`cached_version=None`。理由：无 Token / GraphQL 失败回落 REST 时不写缓存会导致每次重查。
- 缓存管理命令：`get_github_tag_cache_stats`、`clear_github_tag_cache`、`clear_expired_github_tag_cache`；`preload_github_tag_cache`（预置仓库快照，如 electron/electron）。

### 6.6 检查管线（`software_sync/upstream.rs`、`software_check/selected.rs`）

`check_all_upstream`（全部）与 `check_selected_upstream`（选中）/`check_upstream_version`（单包，先校验包存在且有 AUR 版本，否则报错）**共用同一流程**：

1. 读 DB：全部/选中 `SoftwareInfo`、checker 设置（3 个 token）、`http_timeout` / `http_retry_count`；预取 `language_ids`、AUR 版本 map、AUR `out_of_date` ID 集合（避免 N+1）。
2. 组装任务；`skip_check_upstream=1` 的包不参与 `check_all_upstream`；`check_selected` 只保留**有 AUR 版本**的包。
3. 构造 `client`（非代理）与 `github_client`（代理）。
4. GitHub repos = 检查器为 GitHubTags/GitHubAPI 且 `package_type != Git` 且能解析 owner/repo 的 `(owner,repo)` 去重集合。
5. `check_github_cache`：命中/顺延的仓库生成 `cache_hit_results` 并从任务剔除。
6. `batch_check_upstream(tasks, client, github_client, settings, retry)`：
   - 分类：Manual 直接回 `manual` 列表（不写库）；Browser 并发上限 `MAX_BROWSER_CONCURRENCY=4`；其余网络检查并发上限 `MAX_NETWORK_CONCURRENCY=16`；GitHub 包先走 GraphQL 批量（有 Token），未覆盖/失败的逐包 REST 回落。
   - GitHub 缓存写盘：GraphQL 快照成功 → `write_github_tag_cache`。
7. 结果合并：`cache_hit_results` + `outcome.checked`。`upstream_version` 为空 → `is_outdated=false` 写库。
8. 非空结果计算 `is_outdated`：有 AUR 版本用 `is_outdated_with_aur_signal(aur, upstream, flagged, pkgname)`；**无 AUR 版本时 `is_outdated = true`**。
9. 补写缺失缓存（`collect_missing_repos` → `fetch_repo_tags` → `write_back`）。
10. 编程语言 ID：`resolve_language_ids(language_names)`；**仅当用户未手动设置语言列表（原为空）时**才写入。
11. 单事务写库：`update_software_outdated`、按需 `update_software_languages`、`upsert_upstream_info`（`upstream_version` = 结果去首 `v`；`upstream_license_id`；`last_checked = now`；`upstream_url_status`/`last_check_error` 置空）。
12. 返回 `Vec<(pkgname, upstream_version)>`（manual 包返回 `(pkgname, "manual")`）。

---

## 7. AUR 模块

### 7.1 数据获取

- **RPC v5**：`https://aur.archlinux.org/rpc/v5/`（search / info）。批量 `info` 用 form body `arg[]=pkg1&arg[]=pkg2`：
  - `[` `]` 百分号编码（`arg%5B%5D=...`）；
  - 字面 `+` 必须编码 `%2B`（`lib32-libsigc++`），空列表 body 为空串；
  - `aur_batch_size` 默认 50、上限 100；`aur_batch_interval` 默认 5 秒。
- **反爬拦截识别** `looks_like_intercepted(content_type, body)`（`aur/rpc_batch`）：`text/html` 或 body 去前导空白后以 `<` 开头 → 判定被 Anubis 拦截；content-type 缺失且 body 为空 → 保守判定拦截；content-type 大小写不敏感识别 `application/json`。`preview(s, n)` 按 **Unicode 字符**截断（emoji 不 panic）。
- **元数据归档**（`aur/metadata/parse.rs`，`aur_use_metadata_archive=1` 时优先）：
  - 下载 gzip（约 15MB），解压解析 JSON：既能解析扁平数组 `[{Name,Version,Depends,License,OutOfDate,...}]`，也能解析 RPC v5 对象 `{version,type,resultcount,results:[...]}`；
  - 每个条目只保留白名单字段（Name、Version、Depends、License、OutOfDate、Description、URL、LastModified、MakeDepends、OptDepends 等；`NumVotes` 等无关字段裁掉）；
  - HTML（反爬页）→ 报错含「反爬」；空结果 `[]` 或 `results: []` → 报错含「空基线」；
  - 大载荷（>1MiB）不得因管道缓冲死锁（Rust 用独立线程读 stderr；Go 用 `exec.Command` 正常 `Output()`/显式 goroutine 即可）；
  - 下载超时 `ARCHIVE_DOWNLOAD_TIMEOUT >= 90s`；重试次数 1~3；退避 ≤5s。
  - `filter_by_names(index, names)` 只保留请求的包名。
- **维护者包**：`fetch_packages_by_user(client, username)` = `search(maintainer)` + `search(comaintainers)` 合并去重。

### 7.2 PKGBUILD 解析与推断（`aur/pkgbuild.rs`）

逐行正则（去首尾空白后）：
- `^pkgname=([a-zA-Z0-9@._+-]+)`、`^pkgver=(.+)`、`^url="([^"]*)"`、`^_ghurl="..."`、`^_giteeurl="..."`、`^_gitlaburl="..."`、`^_dlurl="..."`、`source=` 数组行内 `github\.com/([^/]+/[^/]+)`。**`_ghurl/_giteeurl/_gitlaburl/_dlurl` 优先级高于 `url`；`_dlurl` 仅在 upstream_url 为空时采用。**
- 未显式 upstream 时：`url` 兜底为 upstream；域名含 `github.com`→GitHubAPI、`gitee.com`→Gitee、`gitlab.com`→GitLab。
- 包名后缀：`-bin`→Binary、`-git`→Git、`-appimage`→AppImage、其余 Compiled；目录名无 `pkgname` 时兜底包名。
- 检查器修正：Git→GitHubAPI；Compiled 且当前为 GitHubAPI → GitHubTags；其余保留。
- `check_test_versions`：pkgver 小写包含 `beta`/`alpha`/`rc`/`dev`/`pre` 任一 → true。
- `check_binary_files`：`-bin` 或 `-appimage` → true。
- `auto_check_enabled=false`（PKGBUILD 新解析默认关闭）；`version_extract_regex=None`；`language_ids=[]`。
- PKGBUILD 无 `PKGBUILD` 文件 → 跳过。

**`detect_package_defaults(pkgname)`**（AUR 同步用，与 PKGBUILD 推断略有差异，注意 `check_test_versions`/`auto_check`）：
- `-git` → `(Git, GitHubAPI, check_test_versions=true, check_binary_files=false)`
- `-bin` → `(Binary, GitHubAPI, false, true)`
- `-appimage` → `(AppImage, GitHubAPI, false, true)`
- 其他 → `(Compiled, GitHubTags, false, false)`

### 7.3 三条同步链路

1. **`sync_from_aur`**（全量对齐，复用 `aur/engine.rs`）：
   - 包名集合 = 本地已有 ∪ `aur_username` 名下维护/共同维护（`aur_username` 为空则仅本地，不报错、不记失败）；`merge_pkgnames` 并集去重。
   - 对每个包 `upsert_one`（见下）。
   - 返回 `SyncFromAurResult{synced, created, failed}`。
2. **`sync_packages_by_maintainer`**：仅按维护者用户名列（与全量共用 `upsert_one`/`resolve_pkgnames`）。
3. **`update_aur_info(pkgname_list?)`**：只更新 `aur_info` 表（批量查询、遵循 `aur_batch_size/interval`），返回更新数量；**不更新 software_info**；写 `aur_info.last_sync_error` 标记失败。关于 `is_outdated` 重算：旧 `update_aur_info` 是否重算以代码为准（`engine.rs` 注释称三条链路共用 `recompute_outdated_from_aur`，新实现应三处都重算）。

**`upsert_one(db, pkgname, data)` 语义**：
- `parse_aur_fields` 取 `Description/Version/URL/LastModified/License(JSON 数组)/Depends/MakeDepends/OptDepends/OutOfDate`。
- 推断字段用 `detect_package_defaults(pkgname)`；`auto_check_enabled=true`、`skip_check_upstream=false`。
- `upsert_software_from_aur`：
  - **新建**：`upstream_url` **强制留空**（AUR 的 `URL` 是主页不是版本检查源）；写入推断的 `package_type_id/checker_type_id/check_test_versions/check_binary_files`。
  - **已存在**：`upstream_url` 保留原值；`package_type_id`/`check_test_versions`/`check_binary_files` 等推断字段更新；**若用户已配置 `upstream_url`（非空），`checker_type_id` 保留原值**（否则 `-bin` 推断的 GitHubAPI 会覆盖用户手工选定的 Http/Redirect/Browser）。
- `upsert_aur_info`：刷新全部 AUR 字段并置 `last_sync_error=NULL`。
- `recompute_outdated_from_aur(sid, aur_version, aur_flagged, pkgname)`：
  - 无 `upstream_version`（空/None）→ **跳过，不翻转已有 `is_outdated`**；
  - 否则 `is_outdated = is_outdated_with_aur_signal(aur_version, upstream_version, aur_flagged, pkgname)`；
  - 例：上游 `2.0.0`、AUR `1.0.0-1` → true；上游 `3.0.9`、AUR `3.0.9-1` → false（AUR 追上清除标记）；版本相同 + `OutOfDate` → true。

**`sync_from_pkgbuild(pkgname?)`**：遍历 `aur_packages_dir` 子目录读 PKGBUILD；已有记录字段合并规则：
- **始终取自 PKGBUILD**：`package_type_id`、`check_test_versions`、`check_binary_files`、`auto_check_enabled`；
- **用户已配置时保留**：`upstream_url`（非空）、`version_extract_regex`（非 None）、`language_ids`（非空）、以及**用户已配置 upstream 时的 `checker_type_id`**（否则取 PKGBUILD 推断值）。
- 进度事件 `sync-progress`：`{current, total, pkgname, message}`。

**`search_aur_packages` / `import_aur_package`**：按包名搜索 AUR 并导入单个包（复用上述 upsert 语义）。

---

## 8. 软件更新工作台（`commands/sysops/software_update`）

- **`list_software_updates()`**（只读）：取 `is_outdated=1` 的行；读 `aur_packages_dir`（未配置报 `CONFIG_ERROR`）；每包读本地 `PKGBUILD` 的 `pkgver/pkgrel`；`target_version = UpstreamVersion::normalized(upstream_version)`；状态：
  - `upstream_version` 空 → `no_upstream`；
  - 本地 PKGBUILD 缺失/无 pkgver → `missing`；
  - `local.pkgver.trim() == target_version`（字面相等）→ `local_updated`；
  - 否则 `pending`。
  - 排序按包名升序；浏览时不重新跑检查、不写库。
- **`preview_software_updates(pkgnames)`**（dry-run，绝不写盘）：逐包 `plan_rewrite`；**目标版本一律从 DB `upstream_info` 重新读取**（不信任前端）；与入参同序返回 `SoftwareUpdatePreview{pkgname, pkgbuild_path, old_pkgver, new_pkgver, old_pkgrel, new_pkgrel:"1", diff, error}`；单包失败放 `error` 不中断。
- **`apply_software_updates(pkgnames)`**：重新生成计划 → 备份（`PKGBUILD.bak` 类，见 `pkgbuild_io::backup_and_write`）→ 写回；只改 `pkgver` 与 `pkgrel` 两行，`pkgrel` 重置为 `1`，其余字节（含 `sha256sums`、末尾换行有无）原样保留；diff 形如 `+ pkgver=1.2.4`、`+ pkgrel=1`；`pkgname` 校验（`validate_pkgname`）：允许字母数字 `. _ + - @`，拒绝 `../etc`、`a/b`、空串（路径穿越）。
- 缺失 `pkgver=` 行 → 报错。
- 写回后**不改数据库**；列表状态靠磁盘 pkgver 重新推导。

---

## 9. 缓存（内存缓存 + tags 缓存）

### 9.1 内存缓存（`cache/`）

- 域：`Settings`（仅内存，**不落盘**，因含 token）、`Licenses`、`Languages`（可落盘）。
- 配置见 §4 `memory_cache_*`；`enabled=false` 时每次直接 load（`disabled_cache_always_loads`）；`max_entries>=1` LRU；`ttl_secs=0` 永不过期；`write_interval` 定时写盘（0 关闭，退出时仍 flush）。
- 磁盘文件结构 `PersistedCache{meta:{domain, created_at, expires_at, size}, data}`；原子写（`.tmp` + rename）；启动 `load_from_disk` 时丢弃已过期条目。
- `Settings` 域 `flush()` 不写盘（`settings_domain_not_persisted`）。
- API：`get_or_load(domain, loader)` miss 调 loader 并缓存、hit 不调；`invalidate(domain)` 强制下次回源；`flush()` 返回写盘域数。

### 9.2 GitHub tags 缓存

见 §6.5。

---

## 10. 备份与缓存管理（文件操作类）

### 10.1 路径安全（通用）

- `validate_backup_path(path, subdirectory, allowed_root)`：
  - `path` 必须绝对路径且 canonicalize 后在 `allowed_root` 内（`..` 穿越/相对路径 → `INVALID_INPUT`）；
  - `subdirectory` 为空合法，含 `..` 拒绝；结果 = `canonical(root)/subdir`。
- `validate_package_path(full_path, roots)`：必须绝对路径、扩展名 `.pkg.tar.zst`、canonical 后在任一允许根目录内。
- `scan_backup_directory` 同样要求绝对路径 + canonical 在 `backup_dir` 内。
- `scan_pkg_files_cmd`：扫描目录 `.pkg.tar.zst`。

### 10.2 包文件名解析（`backup_dedup::parse_pkg_filename`）

`.pkg.tar.zst` 结尾；从右往左 `rsplitn(3, '-')` 得 `arch`、`pkgrel`、`name_ver`；`name_ver` 最后一个 `-` 左边是包名、右边是「`[epoch:]pkgver`」。例：
- `linuxqq-5:3.2.36_55123-1-x86_64.pkg.tar.zst` → name=`linuxqq`, epoch=5, version=`3.2.36_55123`, pkgrel=`1`, arch=`x86_64`
- `foo-bar-1.2.3-4-any.pkg.tar.zst` → name=`foo-bar`, epoch=0, version=`1.2.3`, pkgrel=`4`, arch=`any`

### 10.3 缓存扫描（`fileops/cache_*`）

- 启用目录来源（`get_cache_dirs`）：`cache_dir_system`（`cache_dir_system_enabled != "false"`）、`cache_dir_paru`、`cache_dir_yay`、`cache_dirs_custom`（JSON 数组 `{name,path,enabled}`，默认名「自定义缓存」，`enabled` 缺省 true）；展开 `~`。
- `scan_all_cache_dirs`：清空 `cache_software` 表旧记录 → 逐目录扫描 `.pkg.tar.zst` → 写入表 → 返回 `PkgFileInfo[]`。
- `list_cache_software`：直接读表（不扫盘）；`name` 为空时从文件名解析包名（如 `baz-git-r100.abcdef-1-any.pkg.tar.zst` → `baz-git`）。
- `clear_cache_software` 返回删除条数。

### 10.4 备份扫描与去重

- `backup_software` 表记录扫描结果；`list_backup_software` 关联包名展示。
- `deduplicate_backups(backup_path)`：按包名分组备份记录，用 vercmp 比较版本（版本串 `epoch:version-pkgrel` 或 `version-pkgrel`）：
  - **同一物理路径的多条记录**：保留一条，其余进 `duplicate_records`，**该文件不进删文件列表**（`test_plan_keeps_file_when_records_share_path`：id=2 为重复记录，files 为空）。
  - 版本不同的旧文件：旧版本进 `files`（删文件 + 记录）。
  - 结果 `DeduplicateResult{removed_files, removed_records, errors}`；进度事件 `dedup-progress`。
- `delete_backup(id, backup_path)`：删记录 + 磁盘文件；`clear_backup_software` 只删表不删盘。
- 备份到子目录/已有目录命令见 `commands/fileops/cache_backup/*`（`backup_cache_to_existing(filenames, backup_path)`、`backup_cache_to_subdirectory(...)`，返回 `(成功数, 失败列表)`）。

### 10.5 安装与 sudoers（安全敏感）

- **`install_backup_package(full_path)` / `install_cache_package`**：校验路径（§10.1）→ `sudo pacman -U --noconfirm <full_path>`；`get_package_file_info` 走 `pacman -Qip`。
- **sudoers 片段文件**：`/etc/sudoers.d/aur-helper-backup`，三个入口共用（备份安装 / 缓存安装 / 缓存清理），**只用 `>>` 追加不覆盖**。
- 追加命令模板（必须逐字一致，含单引号包裹整段 sh）：
  ```
  sudo sh -c 'grep -qF "<rule>" /etc/sudoers.d/aur-helper-backup || printf "%s\n" "<user> ALL=(ALL) NOPASSWD: <rule>" >> /etc/sudoers.d/aur-helper-backup; chmod 440 /etc/sudoers.d/aur-helper-backup'
  ```
- 免密探测：`sudo -n -l` 输出中查 `(ALL) NOPASSWD: <rule>`（逐 token 精确；`(ALL : ALL) ALL` 这类需要密码的规则不算）。
- **`CACHE_CLEANUP_ARGS`**：`["-n", <规则 token...>]`，`args[1..].join(" ") == CACHE_CLEANUP_RULE`；规则**不含通配符 `*`**，以 `/usr/bin/find ` 开头（完整值见 `commands/sysops/backup_install.rs` 常量，移植时照抄）。
- `clean_system_cache`：`sudo <CACHE_CLEANUP_ARGS>` 清理 `/var/cache/pacman/pkg`；`-n` 保证无免密码时立即失败不挂起；失败提示「sudo 免密未生效」。
- `clean_custom_cache_dirs`：**只删已知缓存产物**（后缀 `.pkg.tar.zst`/`.SRCINFO`/`PKGBUILD`，子目录白名单 `pkg`/`src`/`.BUILD`/`.SRCINFO`），禁止 rm 整个目录。
- 系统包查询：`get_package_version(pkgname)`、`list_installed_packages()`（`pacman -Q` 等）。

---

## 11. 代理模块

- **来源**：Greasyfork userscript `https://update.greasyfork.org/scripts/412245/...user.js`，解析 `download_url_us`（回退 `download_url`）→ `download`；`clone_url` → `clone`；`clone_ssh_url`（回退 `ssh_url`）→ `ssh`；`raw_url` → `raw`。**被注释掉的条目不得导入**。
- 下载后文件路径 `<配置根目录>/tmp/proxy_rules.js`；`download_proxy_file` 返回字节数；`parse_proxy_file` 解析入库返回数量。
- **`normalize_proxy_url(url) -> (base, strip_target_protocol)`**：
  - 源站 base 只保留 `scheme://host[:port]`；分隔符 `/` 或 `?` 后的后缀：
    - 后缀为空（如 `https://cdn.crashmc.com/`）→ base + `false`（保留目标协议头）；
    - 后缀含 `http://` 或 `https://`（`.../https://github.com`、`.../?https://github.com`）→ base + `false`；
    - 后缀为裸主机（如 `https://cors.isteed.cc/github.com`）→ base + `true`（去除目标协议头）。
  - `extract_proxy_name`：取 `://` 后到第一个 `/` 的域名。
- **URL 拼接 `build_url(base, target, strip)`**：
  - `strip=false`：`base.rstrip('/') + "/" + target`（目标保留 `https://`）；
  - `strip=true`：先把 `target` 去掉 `http(s)://` 并去掉前导 `/`，再拼到 base。
  - `target` 为空 → 报错；`build_url_strips_leading_slash`。
- **`extract_host`**：`ssh://git@ssh.github.com:443` → `ssh.github.com`；`https://cdn.crashmc.com/` → `cdn.crashmc.com`。
- **代理测试**：`test_proxies_batch` 有界并发（`MAX_PROXY_TEST_CONCURRENCY`，默认 8）、单次 `TEST_TIMEOUT=10s` 超时映射 `NETWORK_TIMEOUT`，结果按完成顺序返回、前端按 `proxy_id` 映射；`test_proxy_single` 写结果到 `proxies_test`；`test_proxy(proxy_url)` 返回延迟 ms；`set_proxy_active`、`delete_proxy`、`update_proxy`。
- 代理应用：GitHub 请求通过 `github_client`（按配置代理），普通上游请求与代理测试走对应客户端；具体是否走代理见 `commands/sysops/proxy_utils.rs`。
- 测试 `parse_tests` 读取本机 proxy_rules.js 断言 30/5/8/1 共 44 条 —— **该测试依赖本机文件，移植时改为内置 fixture，不要照搬硬编码路径**。

---

## 12. 日志与诊断

- 文件日志：`{log_prefix}-YYYY-MM-DD.log`，轮转 `log_max_size`/`log_max_files`；`apply_log_settings(max_size, max_files)` 运行时生效；`get_logs(limit?)`、`get_new_logs`、`clear_logs`；新日志行事件 `log-entry`（前端 `LogViewer.vue` 订阅）。
- 前端诊断：`frontend_log(level, area, message, ts)` 仅打印到进程 stdout，**不写 applog 文件**；前端经 `src/utils/felog.ts` 调用。
- 日志禁止输出 token/凭据/代理 URL 中的敏感信息（旧代码用「已配置 Token / 未配置 Token」代替）。

---

## 13. 事件与长任务

旧项目通过 Tauri emit 推送 4 个事件（新 Go UI 可用回调/Channel/状态更新替代，但**进度语义与字段**应保留）：

| 事件 | 载荷 | 触发方 |
|---|---|---|
| `sync-progress` | `{current, total, pkgname, message}` | `sync_from_pkgbuild` |
| `dedup-progress` | 去重进度（见 `backup_dedup.rs`） | `deduplicate_backups` |
| `validate-upstream-progress` | 验证进度（见 `upstream_validate.rs`） | `validate_upstream_urls` |
| `log-entry` | 新日志行 | `logger.rs` |

- `validate_upstream_urls(pkgname_list?)`：最多 10 并发、单次 10s 超时；更新 `upstream_info.upstream_url_status`（`ok/not_found/forbidden/redirected/server_error/timeout/connection_error/other_error`）。
- `check_all_upstream` / `check_selected_upstream` 返回 `Vec<(pkgname, version)>`；其余长任务返回结果列表（无进度事件，新 UI 建议补进度展示，但不得改变结果语义）。

---

## 14. 前端页面与交互契约（重写 UI 时保持）

### 14.1 页面结构（12 个视图）

主窗口：`Dashboard`（`/`）、`PackageList`（`/packages`）、`PackageDetail`（`/packages/:pkgname`）、`SoftwareUpdate`（`/updates`）、`BackupManager`（`/backup`）、`CacheManager`（`/cache`）、`ProxySettings`（`/proxy`）。
弹出窗口：`Settings`（多分类子路由：general/list/aur/checker/backup/cache/memory-cache/…）、`LicenseManager`、`LanguageManager`、`LogViewer`。

### 14.2 硬约定（详见旧 `AGENTS.md` 与 `docs/COMPONENTS_GUIDE.md`）

1. **PageToolbar 三段式**：`操作按钮(最左) | 分隔符 | 筛选(中·靠左紧邻按钮组) | 分隔符 | 搜索框(最右恒渲染)`；分隔符仅相邻两区非空才渲染；刷新按钮属 TabBar；无 FilterBar 联动时 `show-filter-button=false`。
2. **表格选中同步**：列表页"已选集合"必须由表格 selection-change 转换 rowKey → 业务键（pkgname 等）后向上同步；严禁直接用空外部集合走"全量操作"分支（旧项目曾出现「勾选 13 个 → 全量更新上游」）。
3. **软件详情区块顺序**：`SoftwareInfoTable`（描述→上游地址→依赖→语言）→ `SoftwareStatusRow`（自动检查→测试版本→二进制→检查器→跳过检查）→ 分隔线 → `SoftwareSideCards` → 底部工具栏。
4. **列表大数据**：约 2000 条数据需虚拟滚动/浅响应；分页行数读 `list_page_size_*`。
5. **设置页**：本地草稿 + 保存/重置（见 §4）。
6. **颜色变量**：旧主题 `--accent` #6c63ff，语义色 `--success/--warning/--error`；`--info/--danger/--muted/--muted-bg` 未定义不要用。
7. **前端 IPC 分层**（旧项目）：`src/api/*` 按领域封装；新项目无 IPC，但仍建议把"领域服务"与视图分离，便于单测。
8. **仪表盘**：一次聚合返回 `DashboardStats{pkg_total, pkg_updated, pkg_outdated, backup_total, cache_total, proxy_total, proxy_active, license_total, language_total}`。
9. 软件/备份/缓存/代理列表的工具栏批量操作语义（检查、同步、安装、备份、去重、清空、测试）与命令一一对应，见 §15 命令清单。

---

## 15. 命令清单（88 个，按领域；Go 侧应提供等价服务方法）

> 参数细节见旧 `src/bindings.ts` / `src/api/*.ts`。**新项目不需要 IPC 命令层，但旧前端每个调用点都对应一个功能，逐项核对不遗漏。**

| 领域 | 命令 |
|---|---|
| 软件 CRUD/查询（`commands/software.rs`） | `list_software`, `list_software_view`, `get_software_list_entry`, `get_software`, `get_software_detail`, `get_prev_next_software`, `search_software`, `add_software`, `update_software`, `set_software_license`, `set_software_language`, `delete_software`, `batch_delete_software` |
| 同步/导入 (`software_sync/`) | `sync_from_aur`, `update_aur_info`, `sync_from_pkgbuild`, `sync_packages_by_maintainer`, `search_aur_packages`, `import_aur_package`, `preload_github_tag_cache` |
| 上游检查 (`software_check*`, `upstream_validate`) | `check_all_upstream`, `check_selected_upstream`, `check_upstream_version`, `validate_upstream_urls` |
| 软件更新 (`software_update/`) | `list_software_updates`, `preview_software_updates`, `apply_software_updates` |
| 仪表盘/日志/设置/枚举 | `get_dashboard_stats`, `get_logs`, `get_new_logs`, `clear_logs`, `apply_log_settings`, `get_settings`, `get_setting`, `set_setting`, `get_licenses`, `get_license`, `add_license`, `update_license`, `delete_license`, `sync_licenses_from_spdx`, `get_languages`, `upsert_language`, `delete_language`, `frontend_log` |
| 内存缓存 (`memory_cache.rs`) | `get_memory_cache_stats`, `flush_memory_cache`, `clear_memory_cache` |
| 代理 (`proxy/`) | `get_proxies`, `fetch_proxy_sources`, `download_proxy_file`, `parse_proxy_file`, `clear_proxy_tables`, `set_proxy_active`, `delete_proxy`, `update_proxy`, `test_proxy`, `test_proxies_batch`, `test_proxy_single` |
| 扫描/备份/缓存 (`fileops/`) | `scan_pkg_files_cmd`, `list_cache_software`, `scan_all_cache_dirs`, `clear_cache_software`, `backup_cache_to_existing`, `backup_cache_to_subdirectory`, `scan_backup_directory`, `list_backup_subdirectories`, `deduplicate_backups` |
| 系统/安装/清理 (`sysops/`) | `list_backup_software`, `clear_backup_software`, `delete_backup`, `get_package_file_info`, `check_sudoers_config`, `get_sudoers_command`, `install_backup_package`, `get_cache_package_info`, `install_cache_package`, `check_cache_install_sudoers`, `get_cache_install_sudoers_command`, `clean_system_cache`, `clean_custom_cache_dirs`, `check_cache_cleanup_sudoers`, `get_cache_cleanup_sudoers_command`, `clear_github_tag_cache`, `clear_expired_github_tag_cache`, `get_github_tag_cache_stats`, `get_package_version`, `list_installed_packages` |

---

## 16. Rust → Go 模块映射建议

| 旧 Rust | 新 Go（建议包） | 备注 |
|---|---|---|
| `versions/*` | `internal/version` | 纯函数，最先移植 + 测试 |
| `db/*` | `internal/store` | `modernc.org/sqlite`（纯 Go）或 `mattn/go-sqlite3`；MyGo 本身需 cgo，二者皆可 |
| `checkers/*` | `internal/checker`（+ `github`/`gitee`/`gitlab`/`redirect`/`browser`） | `browser` 通过 `exec.Command` 调 chromium headless |
| `aur/*` | `internal/aur` | RPC v5 + metadata archive + PKGBUILD 解析 |
| `proxy/*` | `internal/proxy` | 解析/测试/URL 拼接 |
| `cache/*` | `internal/cache` | 内存域 + LRU |
| `commands/*` | `internal/service`（按领域拆） | 无 IPC，直接供 MyGo 视图调用 |
| `errors/*` | `internal/apperr` | 保留 `type` 错误码字符串 |
| `models/*` | `internal/model` | |
| `src/views/*` | `ui/views/*`（MyGo） | 按 §14 契约 |

**Go 实现注意**：
- 旧 Rust 的 `reqwest::blocking` in async panic 教训 → Go 中网络/磁盘阻塞放在独立 goroutine（`go func()`），**UI 线程只做状态更新**；MyGo 的信号更新需确认是否线程安全（必要时切回 UI 调度）。
- 旧 `Mutex<AppState.db>` 串行锁 → Go 用 `database/sql` 连接池 + 写事务；但**迁移期同一 DB 不要与新 Tauri 版并写**。
- `exec.Command` 调 `pacman`/`sudo`/`chromium` 一律走参数数组，不拼 shell；sudoers 追加命令是**展示给用户复制执行的文本**，按 §10.5 模板生成。
- HTTP 客户端：复用 `http.Transport`，超时 `http_timeout`（默认 30s），连接超时 10s，重试仅对超时/连接失败；代理按 `proxies_info` 活跃项 + `strip_target_protocol` 构造。
- MyGo 版本固定（beta 阶段 API 会变）；若 MyGo 虚拟表格/托盘不可用，保留 core 包不变，UI 层换 `gotk4`。

---

## 17. 移植顺序与验收

| 阶段 | 内容 | 验收 |
|---|---|---|
| P0 | MyGo POC（2000 行虚拟表、多选/筛选/分页、托盘、中文输入、对话框、长任务进度、主题） | 能只读打开旧库副本并操作；无卡顿/错乱；记录启动/滚动/内存数据 |
| P1 | `internal/version` + `internal/store` + `internal/model` + `internal/apperr` + `internal/cache` | `TEST_SEMANTICS.md` 中 versions/db/cache/errors 相关测试全绿；直接读旧库成功 |
| P2 | `internal/checker`（含 GitHub GraphQL/tags 缓存/asset 正则）+ `internal/aur` + `internal/proxy` + `internal/service` | checker/aur/proxy/db 相关测试全绿；真实 token 跑通 `r0 is None` 检查 |
| P3 | MyGo 页面逐个替换：Dashboard → Settings/Proxy → PackageList → PackageDetail → Backup/Cache/Language/License/Log → SoftwareUpdate；数据迁移/兼容 | 功能对照 §14/§15 无遗漏；旧库直接可用；`is_outdated` 计算与旧版一致 |
| P4 | 打包（`makepkg` 或 `go build`）+ 替换旧 Tauri 版；旧仓 README 归档说明 | 日常使用一周无回归 |

**验收硬指标**：
1. 167 条测试语义全部有 Go 测试，`go test ./...` 通过。
2. 旧库副本打开后：`list_software_view` 返回 2030 条且字段与旧版一致；`is_outdated` 数量与旧版一致。
3. `version_extract_regex` 双语义用例（`electron2-bin`、`electron3-bin`、`affine-bin`、`ai-assistant-studio-bin`、`115-browser-bin`、`calmly-writer-bin`）行为与旧版一致。
4. 缓存命中不再发 GitHub 网络请求；asset 正则包不会被缓存跳过丢弃。
5. 备份安装/缓存安装/缓存清理 sudoers 规则文本与旧版逐字一致。

---

## 18. 已知文档漂移与待确认点（避免被旧文档误导）

1. `docs/DATABASE.md` 的 `checker_type_id` 映射（写成 1=github_release、2=github_tag…）**已过期**，以 §3.3 代码为准。
2. `docs/DATABASE.md` 缺 `last_sync_error`、`last_check_error`、`strip_target_protocol`、`last_test_status`、`github_tag_cache` 表说明。
3. `docs/API.md` 仍写 9 个 API 模块、未覆盖 `software_update` / `memory_cache` / `fe_log` 等新命令；命令清单以 §15 为准。
4. `github_cache_ttl` 未出现在 `seed.rs` 默认设置里，仅在读取时回落 86400；新项目建议显式 seed。
5. `proxy/parse/parse_tests` 硬编码本机路径与 44 条计数（机器相关），移植时改 fixture。
6. `checkers/browser.rs` 两个 `test_url_validation_*` 测试是内联断言（未调用真实函数），仅表达 URL 仅允许 `http(s)` 的意图；Go 版应测真实校验函数。
7. `lib.rs::export_bindings` 不是行为测试，仅导出 TS 类型，不需要移植。
8. `update_aur_info` 是否重算 `is_outdated`：代码注释称三链路共用，但命令本身描述"只更新 aur_info"；新实现按 §7.3 统一重算并加测试覆盖。

---

*生成日期：2026-12-31；基线 commit：aec7d8c。*
