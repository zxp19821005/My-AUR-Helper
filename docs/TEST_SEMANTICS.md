# My-AUR-Helper 旧版测试语义（TEST_SEMANTICS）

> 配套 `docs/MIGRATION_SPEC.md`。基线 commit：`aec7d8c`（Tauri + Rust 版）。
> 旧仓 `src-tauri/src` 共 **167** 个 `#[test]`（35 个文件）。本文逐条记录每个测试**锁定的行为**，作为 Go 重写的验收基线：
> **每条旧测试都必须有一个语义等价的 Go 测试**（表驱动可合并同组用例，但断言集合不得删减）。
>
> 说明：
> - 「Go 断言要点」列是迁移时必须保留的行为，不是实现方式；Go 内部结构可自由设计。
> - 标 ⚠ 的条目为**机器相关/非行为性**测试，移植时需改用 fixture 或替换为真实函数测试（见文末 §9）。
> - 标 ★ 的条目对应曾经修复的真实线上缺陷，**优先级最高，禁止弱化断言**。

---

## 1. 版本模块（versions，51 条）

### 1.1 `versions/comparison/tests.rs` —— `compare_vercmp`（12 条）

语义：ALPM 风格版本比较 + 项目自定义扩展（`~` 视为预发布、`_` 语义、`+` 构建元数据、pkgrel 独立比较）。
Go 侧建议直接实现 `CompareVercmp(a, b string) Comparison`，返回 `LessThan/Equal/GreaterThan`。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T001 | `test_equal` | `1.2.3`=`1.2.3`；`2:1.2.3`=`2:1.2.3`；`1.2.3-1`=`1.2.3-1` → Equal |
| T002 | `test_simple_comparison` | 逐段数值比较：`1.2.3<1.2.4`、`1.2.4>1.2.3`、`1.3.0>1.2.9`、`2.0.0>1.9.9` |
| T003 | `test_epoch` ★ | epoch 优先：`2:1.0.0>1:1.0.0`；`1:1.0.0`=`1:1.0.0`；**无 epoch 视为 0**：`1:1.0.0>1.0.0`、`1.0.0<1:1.0.0` |
| T004 | `test_tilde` | `~` 表示预发布：`1.2.3~beta<1.2.3`、`1.2.3>1.2.3~beta`、`1.2.3~alpha<1.2.3~beta` |
| T005 | `test_alpha_numeric` | 同位置字母后缀：`1.2.3a>1.2.3`（额外字母组件算更新）、`1.2.3<1.2.3a`、`a<b`、`b>a` |
| T006 | `test_release_candidate` | `rc` 是预发布：`1.2.3rc1<1.2.3`、`1.2.3>1.2.3rc1`、`rc2>rc1` |
| T007 | `test_build_metadata` | `+` 元数据参与比较且算更新：`1.2.3+build1>1.2.3`；反向 `<` |
| T008 | `test_underscore` | `_` 段：`1.2.3_beta>1.2.3`；`_beta1<_beta2` |
| T009 | `test_different_lengths` | 段数不同：`1.2<1.2.3`、`1.2.3>1.2`、`1.2.0>1.2`（多出的段0也算更长） |
| T010 | `test_complex` | 组合：`2:1.2.3~alpha-1<2:1.2.3`；`2:1.2.3_beta>1:1.2.3`；`1.2.3-1<1.2.3-2` |
| T011 | `test_pkgrel_not_positional` ★ | **pkgrel 不能当位置字段**：`2:9.0.1-1>2:9.0-5`；`1.2-5<1.2.3-1`；仅 pkgver 相等时比 pkgrel（`1.2.3-1<1.2.3-5`、`1.2.3-5>1.2.3-1`）；**缺 pkgrel 视为 0**：`1.2.3-1>1.2.3` |
| T012 | `matches_system_vercmp_on_shared_semantics` ★ | 与系统 `vercmp`（pacman 7.1.0）逐条对照 11 组：`1.2.3<1.2.4`、`1.2.10>1.2.9`、`1.0<1.0.0`、`1.0b>1.0a`、`1.0rc1<1.0`、`1.0-1<1.0-2`、`2:1.0>1:9.9`、`9.0.1-1>9.0-5`、`1.0=1.0`、`1.0+build1>1.0`、`2.0.1.r0.g30a6260<2.0.1.r5.g9a27946`。**刻意不纳入**两组差异，禁止"修正"为 pacman 语义：`1.0a` vs `1.0`（本实现 >，pacman <）、`1.0~beta` vs `1.0`（本实现 <，pacman >）。系统无 `vercmp` 时跳过且不得失败 |

### 1.2 `versions/upstream.rs` —— `UpstreamVersion`（12 条）

语义：`parse(raw)` 保留 `raw`，`normalized_version` 走 `CleanupRules`：去 `v`/`V` 前缀、去 `-release`/`-uos`/`-linux` 后缀、`-`→`_`、去 `+...` 构建元数据、去 git describe `.rN.gHASH`。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T013 | `test_parse_basic` | `1.2.3` → raw=`1.2.3`, normalized=`1.2.3` |
| T014 | `test_parse_with_v_prefix` | `v1.2.3` → raw 保留 `v1.2.3`，normalized=`1.2.3` |
| T015 | `test_parse_with_v_prefix_uppercase` | `V2.4.6` → normalized=`2.4.6` |
| T016 | `test_parse_with_release_suffix` | `1.2.3-release` → `1.2.3` |
| T017 | `test_parse_with_uos_suffix` | `2.4.5-uos` → `2.4.5` |
| T018 | `test_parse_with_linux_suffix` | `3.0.0-linux` → `3.0.0` |
| T019 | `test_parse_hyphen_to_underscore` | `1.2.3-beta1` → `1.2.3_beta1`（预发布连字符转下划线，**非** 去掉） |
| T020 | `test_parse_build_metadata` | `1.2.3+build123` → `1.2.3` |
| T021 | `test_parse_complex` | `v2.4.5-alpha1-release` → `2.4.5_alpha1`（前缀+后缀同去，预发布保留下划线形式） |
| T022 | `test_parse_with_custom_rules` | 自定义规则加 `myapp-` 前缀、`-custom` 后缀后 `myapp-1.2.3-custom` → `1.2.3`，raw 保留原串 |
| T023 | `test_parse_git_describe_format` | `v2.0.1.r0.g30a6260`→`2.0.1`；`1.7.0.r0.gb9a08cc`→`1.7.0`；`2.0.1.r5.g9a27946`→`2.0.1` |
| T024 | `normalized_matches_parse` ★ | `normalized(raw)` 快捷函数必须与 `parse(raw).normalized_version` 完全一致：`1.2.3`、`v2.4.5`、`1.0.0-beta1`、`1.7.0.r0.gb9a08cc`、`2.0.5-1`、`1.2.3+build123`、`1.0.0-release`、`""` |

### 1.3 `versions/aur.rs` —— `AurVersion`（9 条）

语义：解析 AUR 版本 `[epoch:]version[-pkgrel]`，`version` 是去掉 pkgrel 的 pkgver，`normalized_version` 为可比串（`-`→`_`，去 pkgrel 与 epoch 之外的内容）。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T025 | `test_parse_basic` | `1.2.3` → epoch=nil, version=`1.2.3`, pkgrel=nil, normalized=`1.2.3` |
| T026 | `test_parse_with_pkgrel` | `1.2.3-1` → version=`1.2.3`, pkgrel=`1`, normalized=`1.2.3`（删除 pkgrel） |
| T027 | `test_parse_with_epoch` | `2:1.2.3` → epoch=2, version=`1.2.3`, pkgrel=nil |
| T028 | `test_parse_full` | `2:1.2.3-4` → epoch=2, version=`1.2.3`, pkgrel=`4`, normalized=`1.2.3` |
| T029 | `test_parse_hyphen_to_underscore` | `1.2.3-alpha` → version=`1.2.3-alpha`, normalized=`1.2.3_alpha`（最后一个 `-` 才是 pkgrel 分隔） |
| T030 | `test_parse_complex` | `3:2.4.5-beta1-2` → epoch=3, version=`2.4.5-beta1`, pkgrel=`2`, normalized=`2.4.5_beta1` |
| T031 | `test_to_string_full` | `to_string_full()` 对 `2:1.2.3-4` 还原为 `2:1.2.3-4` |
| T032 | `test_to_string_comparable` | `to_string_comparable()` 对 `2:1.2.3-beta-4` 输出 `2:1.2.3_beta` |
| T033 | `test_validate` | 合法版本通过：`1.2.3`、`1.2.3-1`、`2:1.2.3`、`1.2.3_alpha`、`1.2.3+git` |

### 1.4 `versions/rules.rs` —— `CleanupRules`（9 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T034 | `test_default_rules` | 默认 prefixes 含 `v`、`V`；suffixes 含 `-release`、`-uos` |
| T035 | `test_add_prefix` | `add_prefix("custom-")` 后集合包含之 |
| T036 | `test_add_duplicate_prefix` | 重复 `add_prefix("v")` 不改变集合长度（幂等） |
| T037 | `test_remove_prefix` | `remove_prefix("v")` 后不再包含 |
| T038 | `test_add_suffix` | `add_suffix("-custom")` 生效 |
| T039 | `test_remove_suffix` | `remove_suffix("-release")` 后不再包含 |
| T040 | `test_extend_prefixes` | 批量追加 `app-`、`tool-` |
| T041 | `test_extend_suffixes` | 批量追加 `-win`、`-mac` |
| T042 | `test_clear_rules` | `clear_prefixes`/`clear_suffixes` 后集合为空 |

### 1.5 `versions/utils.rs` —— `compare_versions` / `is_outdated*`（6 条，全部 ★）

语义：`compare_versions(aur_version, upstream_version)` 与 `is_outdated(aur, upstream)`；另有 `is_outdated_with_aur_signal(aur, upstream, aur_out_of_date, pkgname)`。
迁移要点：比较前必须**保留 epoch、pkgrel、git describe 的 rN 修订号**，只剥除 tag 噪声（`v`、`-release` 等）。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T043 | `epoch_must_not_be_dropped_by_normalization` ★ | `compare_versions("2:1.2.3","1.9.9")=GreaterThan`；`!is_outdated("2:1.2.3","1.9.9")`；`compare_versions("1:1.2.3","2:1.2.3")=LessThan`。禁止归一化时丢 epoch |
| T044 | `pkgrel_is_passed_through_to_vercmp` ★ | `compare_versions("1.2.3-5","1.2.3")=GreaterThan`；`!is_outdated("1.2.3-5","1.2.3")`；`compare_versions("1.2.3-1","1.2.3-2")=LessThan`（上游无 pkgrel 视为 0） |
| T045 | `git_describe_revision_is_not_discarded` ★ | `compare_versions("2.0.1.r0.g30a6260","v2.0.1.r5.g9a27946")=LessThan`；`is_outdated(...)` 为真。走快路径保留 rN，否则 -git 包永不报更新 |
| T046 | `normalization_still_strips_tag_noise` | `1.2.3` 与 `v1.2.3`、`1.2.3-release`、`1.2.3+build7` 比较均为 Equal（剥离 tag 噪声，与 T043–045 不矛盾） |
| T047 | `aur_update_to_match_upstream_clears_outdated` ★ | `is_outdated_with_aur_signal("3.0.9-1","3.0.9",false,"calmly-writer-bin")=false`：AUR 含 pkgrel 不低于上游、无 out-of-date 信号 → 无需更新 |
| T048 | `aur_out_of_date_signal_only_fills_equal_case` ★ | (a) `1.2.3` vs `1.2.4` 无信号 → true；(b) 版本相同 + AUR OutOfDate=true → true（兜底）；(c) 版本相同无标记 → false；(d) AUR 版本更高（`1.2.4` vs `1.2.3`）即使标记 true 也 → false（陈旧的社区标记不得压过 vercmp） |

### 1.6 `versions/git_version.rs`（3 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T049 | `test_remove_git_describe` | 去 `.rN.gHASH`：`1.0.0.beta.118.r0.gc044c59`→`1.0.0.beta.118`；`v2.0.1.r0.g30a6260`→`v2.0.1`；`1.7.0.r0.gb9a08cc`→`1.7.0`；`2.0.1.r5.g9a27946`→`2.0.1`；非该格式 `1.2.3`、`1.2.3-beta1` 原样 |
| T050 | `test_extract_commit_count` | `r1234.abcdef0`→1234；`r0.abcdef0`→0；`r99999.abcdef0`→99999；`1.2.3`/`v1.2.3`/`1.2.3.r0.gabcdef0`→None（要求 `rN.` 在串首） |
| T051 | `test_is_r_format` | `r1234.abcdef0`、`r0.abcdef0`、`r99999.abcdef0` 为 true；`1.2.3`、`v1.2.3`、`1.2.3.r0.gabcdef0`、`r1234`（无 `.`）、`r1234.abc`（hash 过短）为 false |

---

## 2. 检查器模块（checkers，32 条）

### 2.1 `checkers/utils/tests.rs`（8 条）

语义：`extract_version_with_regex` / `clean_version` / `normalize_extracted_version`。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T052 | `test_regex_extraction_capture_group_semantics` ★ | 无捕获组 → 返回整个匹配（`helio-\d\.\d+-x64\.deb` 对 `helio-3.18-x64.deb` 返回 `helio-3.18-x64.deb`）；**有捕获组 → 取第 1 个捕获组**（返回 `3.18`）。Go `FindStringSubmatch` 同理（len>1 取 m[1]，否则 m[0]） |
| T053 | `test_clean_version_preserves_prerelease` | `v1.0.0-alpha.16`→`1.0.0-alpha.16`；`1.0.0-alpha.16` 不变；`v1.0.0-beta.2`→`1.0.0-beta.2`；`v2.0.0-rc.1`→`2.0.0-rc.1` |
| T054 | `test_clean_version_strips_v_prefix` | `v1.0.0`/`V1.0.0`→`1.0.0`；`v1.2.3`→`1.2.3` |
| T055 | `test_clean_version_appname_prefix` | `appname-v1.0.0`→`1.0.0`；`my-app-v1.2.3`→`1.2.3`（前缀包名 + v 一起剥） |
| T056 | `test_clean_version_keeps_pkgrel` | `v1.0.0-1`→`1.0.0-1`（保留 pkgrel 不被当预发布剥掉） |
| T057 | `test_normalize_strips_app_prefix_and_suffix` | `helio-3.18-x64.deb`→`3.18`；`3.18` 幂等；`1.0.0-alpha.16` 幂等；`有道云笔记-8.2.92-amd64-web.deb`→`8.2.92` |
| T058 | `test_normalize_extracts_embedded_version` | `Moneydance 2024.4 (5253`→`2024.4`；`Moneydance 2024.4 (5253)`→`2024.4`；`3.18`、`1.0.0-alpha.16` 不变；退化用例 `build 5253`→`5253` |
| T059 | `test_clean_version_passthrough_non_version` | 无数字、不像版本号的串原样返回：`continuous`、`latest` |

### 2.2 `checkers/browser.rs`（4 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T060 | `inline_version_not_split_by_tags` | HTML→文本时内联标签不得插入分隔：`最新版本 <span>V</span><span>3.4.2</span>` 转文本后包含 `V3.4.2`；用 `V(\d+\.\d+\.\d+)` 从纯文本提取得到 `3.4.2`（不被 `<script>` 中的 `V9.9.9` 干扰） |
| T061 | `block_boundary_separated` | 块级元素产生分隔：`<div>版本:</div><div>1.2.3</div>` 文本同时含 `版本:` 与 `1.2.3`，关键词提取得 `1.2.3` |
| T062 | `test_url_validation_http` ⚠ | 原测试为**内联断言**，未调用真实校验函数；只表达「以 `http://` 或 `https://` 开头为合法」。Go 应测真实 `ValidateUpstreamURL`：`https://example.com/pkg`、`http://example.com/pkg` 通过 |
| T063 | `test_url_validation_invalid_protocol` ⚠ | 同上为内联断言；意图：`--no-sandbox`、`/local/path`、`file:///etc/passwd`、`javascript:alert(1)` 均被拒绝。Go 应测真实函数且必须拒绝 `file://`、`javascript:` |

### 2.3 `checkers/github/graphql_batch_query.rs`（4 条，T064–T066 ★）

语义：`build_query(repos)` 生成带编号别名 `r0/r1...` 的 GraphQL 批量查询；`REFS_PAGE_LIMIT` 常量。
（对应 MIGRATION_SPEC §6.4 的 GraphQL schema 硬约束，迁移时**不得凭直觉改写查询**。）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T064 | `refs_order_field_must_be_tag_commit_date` ★ | 查询含 `orderBy: { field: TAG_COMMIT_DATE, direction: DESC }`；`refs(...)` 段内**不得出现 `CREATED_AT`** |
| T065 | `refs_must_not_request_pushed_at` ★ | 整条查询不得含 `pushedAt`（`Ref` 类型无此字段） |
| T066 | `refs_first_must_not_exceed_100` ★ | 编译期/常量断言 `REFS_PAGE_LIMIT <= 100`；查询含 `refs(first: {REFS_PAGE_LIMIT},` |
| T067 | `build_query_generates_numbered_aliases` | 两个仓库输入输出以 `query { r0: repository(owner: "o1", name: "r1"` 开头，且含 `r1: repository(owner: "o2", name: "r2"` |

### 2.4 `checkers/version_extract_clean.rs` —— `strip_file_extensions`（4 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T068 | `test_strip_arch_flavor_hyphen` | 去扩展名+架构/flavor 后缀：`8.2.92-amd64-web.deb`、`8.2.92-amd64.deb`、`8.2.92-web.deb`、`8.2.92-linux.deb`、`8.2.92-win.exe`、`8.2.92-x64.deb` → 均 `8.2.92` |
| T069 | `test_strip_distro_then_arch` | 先发行版再架构：`2.3.7.0-uos-amd64.deb`→`2.3.7.0`；`2.3.7.0-uos.deb`→`2.3.7.0`；`1.2.3-debian-amd64.deb`→`1.2.3`；`1.2.3-kylin-x64.deb`→`1.2.3` |
| T070 | `test_strip_arch_dot` | 点分隔架构：`1.2.3.x86_64.rpm`→`1.2.3`；`1.2.3.amd64.deb`→`1.2.3`；`1.2.3-aarch64.AppImage`→`1.2.3` |
| T071 | `test_strip_preserves_prerelease_and_pkgrel` | 保留预发布与 pkgrel：`1.0.0-alpha.16.deb`→`1.0.0-alpha.16`；`1.0.0-beta.2.deb`→`1.0.0-beta.2`；`2.0.0-rc.1.deb`→`2.0.0-rc.1`；`8.2.92-1.deb`→`8.2.92-1` |

### 2.5 `checkers/github/graphql_batch_helpers.rs` —— `has_file_extension`（3 条，全部 ★）

语义：判定 `version_extract_regex` 是 asset 正则还是 tag 正则（详见 MIGRATION_SPEC §6.1）。
判定标准：含文件扩展名（`.deb`/`.rpm`/`.AppImage`/`.pacman`/`.exe`…）**或**平台词（`linux`/`x86_64`/`amd64`/`aarch64`…）→ asset 正则。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T072 | `detects_asset_regexes` ★ | 以下 12 条必须判定为 asset 正则（`has_file_extension`=true）：`_(\d+\.\d+\.\d+)_amd64\.deb`、`x86_64.rpm`、`Anytxt_(\d+\.\d+\.\d+)_Linux_X86_64\.deb`、`browser360-cn-stable_([0-9.]+-[0-9]+)_amd64\.deb`、`(\d+(?:\.\d+)+)-x86_64\.rpm`、`Plexamp-(\d+\.\d+\.\d+)\.AppImage`、`-(\d+\.\d+\.\d+)\.pacman`、`115br_v(\d+(?:\.\d+)*)\.deb`、`-linux-x64-`（无扩展名）、`_linux_`（无扩展名）、`[Vv](\d+(?:\.\d+)+)_linux`（无扩展名） |
| T073 | `detects_tag_regexes` ★ | 以下 6 条必须判定为 tag 正则（false）：`v17\.\d+\.\d+`、`v2\.\d+\.\d+`、`v30\.\d+\.\d+\+wvcus`、`^v?(\d+\.\d+\.\d+)`、`V(\d+\.\d+\.\d+)`、`ubuntu\s*(\d+\.\d+\.\d+\.\d+)` |
| T074 | `asset_regex_never_matches_tag_names` ★ | 用 `_(\d+\.\d+\.\d+)_amd64\.deb` 匹配 `v2.1.0`/`v2.0.0`/`v1.3.1`/`v1.3.0`/`v1.0.0` 全部不匹配；匹配 `ai-assistant-studio_1.3.1_amd64.deb` 为真。用于证明"asset 正则拿去匹配 tag 必然静默 None" |

### 2.6 `checkers/github/release_tags_candidates.rs` —— 发布通道过滤（3 条）

语义：`channel_from_asset_regex(asset_regex)` 从 asset 正则中识别发布通道词（stable/canary 等），`filter_by_channel(tags, channel)` 过滤候选 tag。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T075 | `stable_channel_promotes_stable_tag` | `affine-([^-]+-stable)-linux-x64\.deb` → channel=Stable；对 `[v2026.12.7-canary.907, v0.27.5-beta.5, v0.27.4, v0.27.3]` 过滤后仅保留 `[v0.27.4, v0.27.3]`（排除 canary/beta） |
| T076 | `prerelease_channel_keeps_matching_tag` | `affine-([^-]+-canary)-linux-x64\.deb` → 只保留含 `-canary` 的 tag：`[v2026.12.7-canary.907, v2026.12.6-canary.904]` |
| T077 | `no_channel_word_keeps_all_tags` | `_(\d+\.\d+\.\d+)_amd64\.deb` → channel=None；`filter_by_channel(all, None)` 原样返回全部 tag |

### 2.7 `checkers/helpers.rs` —— `finish_check`（2 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T078 | `test_finish_check_preserves_all_fields` | 构造 `CheckResult` 时 `version="1.2.3"`、`license="MIT"`、`language_names=["Rust","TypeScript"]` 全部保留 |
| T079 | `test_finish_check_missing_version_keeps_languages` | 三种 `MissingVersionLog` 变体（Debug / Silence / WarnUrl）下 version=None、license=None 时 **language_names 仍保留**（`["Go"]`），不因缺版本丢语言信息 |

### 2.8 `checkers/redirect_parse.rs` + `redirect/client.rs` + `api_urls.rs`（4 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T080 | `test_percent_decode_rfc5987_filename` | `attachment; filename*=UTF-8''nfs-browser_6.0.1-m3%2B16nfs5_amd64.deb` 解码 `%2B`→`+`，其余原样 |
| T081 | `test_percent_decode_keeps_invalid_sequences` | `%zz` 原样保留：`a%zzb`→`a%zzb`；尾部 `trailing%` 保留；`%41`→`A`（不 panic） |
| T082 | `test_redirect_clients_build` | `redirect_client()` 与 `insecure_redirect_client()` 为进程级单例（两次调用指针相同，不 panic） |
| T083 | `test_urls_match_pre_extraction_literals` ★ | 13 个 GitHub URL 构造**逐字等于**：BASE=`https://api.github.com`；graphql=`/graphql`；repo=`/repos/o/r`；latest=`/repos/o/r/releases/latest`；releases(30,2)=`?per_page=30&page=2`；release_tag=`/repos/o/r/releases/tags/v1.2`；tags_page(100,1)=`/tags?per_page=100&page=1&sort=pushed_at&direction=desc`；tags_first(1)=`/tags?per_page=1`；commits(main)=`/commits?sha=main&per_page=1`；**commits("6.0+") 必须编码为 `sha=6.0%2B`**；compare=`/compare/v1...main`；license=`/license`；languages=`/languages` |

---

## 3. AUR 模块（20 条）

### 3.1 `aur/rpc_batch/tests.rs`（11 条）

语义：AUR RPC 批量 `info` 请求的 form body 编码（`arg[]=...`）、反爬拦截判定、日志预览截断。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T084 | `test_encode_info_body_plain_exact` | `[yay, paru]` → 精确等于 `arg%5B%5D=yay&arg%5B%5D=paru`（`[`/`]` 百分号编码） |
| T085 | `test_encode_info_body_plus_is_escaped` | 包名 `lib32-libsigc++`：含 `%2B`、**不含裸 `+`**；form 解码回来 key=`arg[]`、value 原样 `lib32-libsigc++` |
| T086 | `test_encode_info_body_special_chars_roundtrip` | 包名 `has space`、`中文包名`、`a&b`、`c#d`：body 不含裸空格；解码后 key 全为 `arg[]`、value 与输入逐项相等 |
| T087 | `test_encode_info_body_empty` | 空列表 → `""` |
| T088 | `test_looks_like_intercepted_json_ok` | content-type `application/json` + body `{"resultcount":0}` → 非拦截 |
| T089 | `test_looks_like_intercepted_anubis_html` | `text/html` + `<!doctype html>...Oh noes!` → 拦截 |
| T090 | `test_looks_like_intercepted_missing_ct_empty_body` | content-type 缺失 + 空响应体 → **保守判为拦截** |
| T091 | `test_looks_like_intercepted_leading_whitespace_html` | `text/plain` + `"   \n\t< html"`（前导空白后以 `<` 开头）→ 拦截 |
| T092 | `test_looks_like_intercepted_case_insensitive_ct` | `Application/JSON` + `{}` → 非拦截（content-type 不区分大小写） |
| T093 | `test_preview_truncates_by_chars` | `preview("中文测试🎉emoji", 4)`=`中文测试`（**按 Unicode 字符而非字节**）；`preview(..., 5)`=`中文测试🎉`（不 panic） |
| T094 | `test_preview_longer_than_text_and_empty` | `preview("短", 100)`=`短`；`preview("",10)`=`""`；`preview("短",0)`=`""` |

### 3.2 `aur/metadata/parse.rs`（7 条）与 `metadata/tests.rs`（2 条）

语义：解析 AUR 官方元数据归档（`.gz` 或 JSON），构建 `Name -> 精简条目` 索引，裁掉无关字段。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T095 | `parse_archive_builds_name_index_with_kept_fields` | gzip 数组 JSON 解析出 2 条索引：`Version` 保留、`Depends[0]="git"` 保留、**`NumVotes` 被裁掉**、`OutOfDate=1760000000` 保留 |
| T096 | `parse_archive_accepts_rpc_v5_object_shape` | `{"version":5,"type":"multiinfo","results":[...]}` 对象形状也能解析，索引含 `yay`→`12.0-1` |
| T097 | `parse_archive_large_payload_no_pipe_deadlock` | 2000 条、>1 MiB 载荷解析成功（不得因管道写满死锁），含 `pkg1999` |
| T098 | `parse_archive_rejects_anubis_html` | gzip 包的 HTML 与裸 HTML 都报错且错误含 `"反爬"` |
| T099 | `parse_archive_rejects_empty_results` | `{"version":5,"results":[]}` 与 `[]` 都报错且含 `"空基线"` |
| T100 | `filter_by_names_keeps_only_requested_packages` | 索引 {yay,paru} 按 `[paru, missing]` 过滤 → 只剩 paru 一条 |
| T101 | `parse_archive_real_sample` ⚠ | 读取环境变量 `AUR_ARCHIVE_SAMPLE` 指定的真实归档（未设置则直接返回通过）；断言条目数 > 50,000 |
| T102 | `test_archive_download_timeout_is_generous` | 常量 `ARCHIVE_DOWNLOAD_TIMEOUT >= 90s`（15MB 文件读取响应体不能太短） |
| T103 | `test_archive_retry_params_are_bounded` | `ARCHIVE_DOWNLOAD_RETRIES ∈ [1,3]`；`ARCHIVE_RETRY_BACKOFF <= 5s` |

---

## 4. 数据库模块（db，20 条）

### 4.1 `db/tests_aur_sync.rs`（8 条）

语义：AUR 同步 upsert 规则。**核心规则**：新建包 `upstream_url` 必须为空（不采用 AUR 的 URL 字段）；已存在包保留用户 `upstream_url`；已配置上游地址的包保留其 `checker_type_id`；推断字段（package_type/check_binary_files）可被 AUR 更新覆盖；`is_outdated` 按 AUR 版本与上游版本重算。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T104 | `test_new_package_upstream_url_is_empty` ★ | `upsert_software_from_aur` 首次导入返回 created=true；库中 `upstream_url` 为 NULL（即使入参带了 URL） |
| T105 | `test_existing_package_keeps_upstream_url` ★ | 已存在且用户配置了 `https://user-configured.example`；AUR 传入不同 URL → 更新后仍保留原值，created=false |
| T106 | `test_existing_package_updates_inferred_fields` | 已存在包（非 binary/GitHubAPI）经 AUR 同步传入 Binary + GitHubAPI + check_binary_files=true → 三字段被更新 |
| T107 | `test_recompute_outdated_when_aur_behind` ★ | 上游 `2.0.0`，AUR `1.0.0-1`，OutOfDate=false → `is_outdated=true` |
| T108 | `test_recompute_outdated_clears_when_aur_catches_up` ★ | 上游 `3.0.9`，库中旧标记 true，AUR 发布 `3.0.9-1`（OutOfDate=false）→ 重算后 `is_outdated=false` |
| T109 | `test_recompute_outdated_skips_without_upstream` | 无上游版本时 `recompute_outdated_from_aur` 不得翻转已有 true 标记（保持 true） |
| T110 | `test_recompute_outdated_with_aur_out_of_date_signal` | 版本相同（上游 `1.2.3`，AUR `1.2.3`）+ OutOfDate=true → `is_outdated=true` |
| T111 | `test_existing_configured_package_keeps_checker_type` ★ | 已配置 `115-browser-bin`：checker=Http、package=Binary、URL=`https://appversion.115.com/...`；AUR 推断出 GitHubAPI 后 → checker **仍为 Http**、upstream_url 保留；package_type 仍 Binary |

### 4.2 `db/github_tag_cache_parse.rs`（5 条，全部 ★）

语义：`recompute_version_from_tags(tags, regex)` —— 从缓存的 tag 列表按正则重算版本。
规则：按 tags 顺序（最新在前）找第一个匹配；有捕获组取第 1 组、无捕获组取整个匹配；**配置了正则但无命中/正则非法 → 返回 None（绝不回退到第一个 tag）**；仅**未配置正则（nil）**才取第一个 tag。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T112 | `recompute_uses_capture_group` | tags `[yuanbao2.94.0, gtbc-1.1.3, gtbc-1.0.0]` + `gtbc-(\d+\.\d+\.\d+)` → `1.1.3` |
| T113 | `recompute_without_capture_group_returns_whole_match` | 无捕获组 `gtbc-\d+\.\d+\.\d+` → 返回整个匹配 `gtbc-1.1.3` |
| T114 | `recompute_regex_no_match_returns_none` | 多应用仓库 tags + 无关正则 → None；非法正则 `[bad` → None；nil 正则 → `workbuddy-5.11.6`（首个 tag）；空 tags 列表 + 正则 → None |
| T115 | `recompute_asset_regex_returns_none_for_tag_names` | asset 正则 `affine-([^-]+-stable)-linux-x64\.deb` 对 tag 名列表 → **None**（零命中，调用方据此放行到网络） |
| T116 | `recompute_multi_app_repo_uses_own_regex` | 同一仓库多应用 tag：`tenvideo-v(\d+(?:\.\d+)+)`→`11.178.5334.0`；`omofun-(\d+\.\d+\.\d+)`→`2.0.5` |

### 4.3 `db/tests_cache_backup.rs`（5 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T117 | `test_schema_consistency_between_cache_and_backup` | 两表共有列：`id,name,filename,epoch,pkgrel,arch,full_path`；cache 特有 `pkgver,cache_directory`；backup 特有 `pkgver,subdirectory` |
| T118 | `test_migrate_cache_software_from_old_schema` ★ | 旧表结构（含 `software_id,size,source_dir,created_at,updated_at,version`）经 `initialize()` 迁移后：这 6 个多余列**全部不存在**；含 `name`、`pkgver`（旧测试注释称位于 filename 前，但实际仅断言存在；旧 schema 列序为 `id,name,filename,epoch,pkgver,...`）；旧行保留且 `name=foo-bin`、`pkgver=1.0.0`、`full_path=/var/cache/pacman/pkg/foo-bin-1.0.0-1-x86_64.pkg.tar.zst`（由 cache_directory/filename 回填） |
| T119 | `test_migrate_backup_software_from_old_schema` ★ | 旧 backup 表（无 `name`，有 `created_at/updated_at`）迁移后：时间戳列不存在；新增 `name`；旧行保留且 **`full_path` 不被覆盖**（`/backup/sub/foo-...`）、pkgver=`1.0.0` |
| T120 | `test_cache_entries_page_load_data_source` | 插入两条 cache：一条 name=`bar`，一条 name 为空 `baz-git-r100.abcdef-1-any.pkg.tar.zst`；`get_all_cache_entries()` 返回 2 条；bar 的 pkgver=`2.0.0`、full_path 正确；**name 为空的从文件名解析出 pkgname=`baz-git`** |
| T121 | `test_clear_cache_software_then_reload_empty` | `clear_cache_software()` 返回删除数 1，随后 `get_all_cache_entries()` 为空 |

### 4.4 `db/github_tag_cache.rs`（2 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T122 | `test_get_cache_returns_none_when_no_row` | 查不存在的 owner/repo：返回 `Ok(None)`，**不是数据库错误** |
| T123 | `test_get_cache_returns_row_after_upsert` | `upsert_cache(owner, repo, 3, '{"tags":["v1","v2","v3"]}', None)` 后查询：`tag_count=3`、`cached_version=NULL` |

---

## 5. 内存缓存模块（cache，6 条）

语义：`CacheManager`（按 `CacheDomain` 分域的内存缓存，支持 `get_or_load`、`invalidate`、`flush` 落盘 `{domain}.json`、`load_from_disk` 读盘并丢弃过期项；`Settings` 域不落盘）。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T124 | `get_or_load_miss_then_hit` | 首次 miss 调 loader 1 次返回 `[1,2,3]`；第二次命中返回同值，loader 不执行（loads 仍 1） |
| T125 | `invalidate_forces_reload` | invalidate 后再 `get_or_load` 重新调 loader，返回新值 2 |
| T126 | `flush_and_load_from_disk` | flush 返回写入数 1，存在 `licenses.json`；新实例 `load_from_disk` 后命中磁盘数据 `[10,20]`，不回源 |
| T127 | `expired_entry_dropped_on_disk_load` | 磁盘条目 `expires_at=1`（过去）→ 新实例加载后视同未命中，回源得 `[2]` |
| T128 | `disabled_cache_always_loads` | `enabled=false` 时两次 `get_or_load` 均调用 loader（loads=2） |
| T129 | `settings_domain_not_persisted` | `Settings` 域 flush 写入数为 0，不生成 `settings.json` |

---

## 6. 代理模块（proxy，9 条）

### 6.1 `proxy/test.rs`（6 条）

语义：`normalize_proxy_url` 推断代理约定（保留目标协议头 vs 去协议头），`build_test_url(base, target, stripScheme)` 构造测试下载 URL，`extract_host` 提主机。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T130 | `normalize_strips_appended_download_suffix` | `https://cdn.akaere.online/https://github.com` → (`https://cdn.akaere.online`, strip=false)；`https://down.npee.cn/?https://github.com` → (`https://down.npee.cn`, false)；`https://cdn.crashmc.com/` → (`https://cdn.crashmc.com`, false)；`https://cors.isteed.cc/github.com`（裸主机后缀）→ (`https://cors.isteed.cc`, **true**) |
| T131 | `build_url_keeps_scheme_of_target` | `build_test_url("https://cdn.crashmc.com/", "https://github.com/.../README.md", false)` = `https://cdn.crashmc.com/https://github.com/.../README.md` |
| T132 | `build_url_strips_target_scheme_for_isteed` | `build_test_url("https://cors.isteed.cc/github.com", "https://github.com/.../README.md", true)` = `https://cors.isteed.cc/github.com/zxp19821005/My_AUR_Files/releases/latest/download/README.md` |
| T133 | `build_url_strips_leading_slash` | target 前导 `/` 被去掉：`https://cdn.crashmc.com/` + `/github.com/foo` → `https://cdn.crashmc.com/github.com/foo` |
| T134 | `build_url_rejects_empty_target` | 空 target 返回错误 |
| T135 | `extract_host_handles_ssh_and_https` | `ssh://git@ssh.github.com:443`→`ssh.github.com`；`https://cdn.crashmc.com/`→`cdn.crashmc.com` |

### 6.2 `proxy/parse/parse_tests.rs`（3 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T136 | `test_parse_proxy_counts_from_file` ⚠ | 读**本机固定路径** `/home/zxp-archlinux/.config/com.zxp19821005.aur-helper/tmp/proxy_rules.js`，断言 download=30、clone=5、raw=8、ssh=1、总 44。**Go 迁移时改为内嵌 fixture，禁止依赖用户家目录**（原数量绑定用户当前规则文件内容） |
| T137 | `test_comment_entries_are_not_parsed` ⚠ | 解析同一本机文件，被注释掉的 5 个 URL（gh.api.99988866.xyz、hub.glowp.xyz、gitdl.cn、gitproxy.click、cdn.moran233.xyz）**不得被导入**。Go 用 fixture 保留同样断言（注释即 `//` 开头的条目被跳过） |
| T138 | `normalize_infers_strip_convention_from_script_entry` | 同 T130 的四组映射（`isteed`→true；`crashmc`/`down.npee`/干净源站→false）。Go 可与 T130 合并表驱动 |

---

## 7. 命令层 / 系统操作 / 文件操作（26 条）

### 7.1 `commands/sysops/backup_install.rs` —— `validate_package_path`（4 条，安全敏感）

语义：安装备份包前的路径校验：必须是绝对路径、位于允许的备份根目录内、且扩展名为包格式（`.pkg.tar.*` 等）。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T139 | `validate_accepts_pkg_inside_root` | 根目录内的 `foo-1.0.0-1-x86_64.pkg.tar.zst` → 放行 |
| T140 | `validate_rejects_pkg_outside_root` | 根目录之外的同名包文件 → 拒绝 |
| T141 | `validate_rejects_non_pkg_extension` | 根目录内 `evil.sh` → 拒绝（非包扩展名） |
| T142 | `validate_rejects_relative_path` | `relative/path.pkg.tar.zst` → 拒绝 |

### 7.2 `commands/sysops/backup_install_helpers.rs` —— `validate_backup_path`（5 条，安全敏感）

语义：`validate_backup_path(base_dir, subdir, allowed_root)` 规范化并校验目标路径在 `allowed_root` 内；失败返回 `AppError::InvalidInput`。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T143 | `test_validate_backup_path_normal` | base=临时目录、subdir 空、allowed_root=同目录 → OK，返回 base 本身 |
| T144 | `test_validate_backup_path_relative_rejected` | base=`relative/path`（相对路径）→ 错误且类型为 `InvalidInput` |
| T145 | `test_validate_backup_path_dotdot_subdirectory_rejected` | subdir=`../etc` → 错误且为 `InvalidInput` |
| T146 | `test_validate_backup_path_outside_allowed_root` | 路径含 `sub/../..` 逃出 allowed_root → 拒绝 |
| T147 | `test_validate_backup_path_empty_subdirectory` | 空 subdir 快捷用例重复确认（与 T143 同语义，可合并） |

### 7.3 `commands/sysops/software_update/pkgbuild_io.rs`（5 条）

语义：更新软件工作台改写 PKGBUILD 的 `pkgver`/`pkgrel` 与校验。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T148 | `pkgname_rejects_path_traversal` | `validate_pkgname`：`foo-bar` OK；`../etc`、`a/b`、空串 拒绝 |
| T149 | `parses_quoted_versions` | `pkgver="1.2.3"\npkgrel=4\n` → pkgver=`1.2.3`、pkgrel=`4`（支持引号） |
| T150 | `rewrite_only_touches_pkgver_and_pkgrel` ★ | 原文 `pkgname=foo\npkgver=1.2.3\npkgrel=4\nsha256sums=('abc')\n` 改写为 `1.2.4`：old_pkgver=`1.2.3`、old_pkgrel=`4`；输出含 `pkgver=1.2.4`、`pkgrel=1`（pkgrel 重置为 1）、`sha256sums` 原样；diff 含 `+ pkgver=1.2.4` 与 `+ pkgrel=1` |
| T151 | `rewrite_preserves_missing_trailing_newline` | 输入无末尾换行 `pkgver=1.0` → 输出 `pkgver=2.0`（不额外加换行；注意此输入同时缺 pkgrel，行为以原实现为准） |
| T152 | `rewrite_rejects_missing_pkgver` | 无 `pkgver` 行（`pkgname=foo\n`）→ 返回错误 |

### 7.4 `commands/fileops/backup_dedup.rs` + `backup_dedup/plan.rs`（4 条）

语义：Arch 包文件名解析（`name-epoch:version-pkgrel-arch.pkg.tar.*`）与备份去重计划。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T153 | `test_parse_pkg_filename_extracts_epoch` | `linuxqq-5:3.2.36_55123-1-x86_64.pkg.tar.zst` → name=`linuxqq`, epoch=5, version=`3.2.36_55123`, pkgrel=`1`, arch=`x86_64` |
| T154 | `test_parse_pkg_filename_without_epoch` | `foo-bar-1.2.3-4-any.pkg.tar.zst` → name=`foo-bar`, epoch=0, version=`1.2.3`, pkgrel=`4`, arch=`any`（包名可含 `-`） |
| T155 | `test_plan_keeps_file_when_records_share_path` ★ | 两条记录指向**同一物理路径**：`files` 为空（不得删除文件）；`duplicate_records` 含 1 条（id=2） |
| T156 | `test_plan_deletes_older_distinct_file` | 同包两个不同版本/路径文件：删除旧文件 id=1；`duplicate_records` 为空（保留较新版本 2.0.0） |

### 7.5 `commands/sysops/cache_cleanup.rs` + `sudoers.rs`（5 条，安全敏感 + 逐字一致）

语义：缓存清理 sudoers 规则常量与 NOPASSWD 规则检测；sudoers 追加命令模板。**规则文本与追加命令必须与旧版逐字一致**（MIGRATION_SPEC 验收硬指标 5）。

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T157 | `cleanup_args_match_sudoers_rule` ★ | `CACHE_CLEANUP_ARGS[0]=="-n"`；`CACHE_CLEANUP_ARGS[1..].join(" ") == CACHE_CLEANUP_RULE`（规则与真正传给 sudo 的命令逐 token 一致） |
| T158 | `cleanup_rule_has_no_wildcard` ★ | 规则不含 `*`；以 `/usr/bin/find ` 开头（禁止通配符提权） |
| T159 | `nopasswd_rule_detection_ignores_password_required_rules` | 文本仅含 `(ALL) NOPASSWD: /usr/bin/pacman ...`（别的前缀规则）时，对 `CACHE_CLEANUP_RULE` 的检测为 **false**；追加完整 `(ALL) NOPASSWD: {CACHE_CLEANUP_RULE}` 后为 true（必须整行/整规则匹配，不做子串误判） |
| T160 | `test_append_command_matches_rule_token_by_token` ★ | `build_sudoers_append_command(rule, line)` **逐字等于**：`sudo sh -c 'grep -qF "{rule}" {SUDOERS_FILE} || printf "%s\n" "{line}" >> {SUDOERS_FILE}; chmod 440 {SUDOERS_FILE}'`，其中 `SUDOERS_FILE=/etc/sudoers.d/aur-helper-backup`、`line="{username} ALL=(ALL) NOPASSWD: {rule}"` |
| T161 | `test_append_command_embeds_full_rule_and_username` ★ | 命令含 `grep -qF "{rule}"`（幂等判断用完整规则）；含 `printf "%s\n" "{line}"`（整行逐字）；含 `>> /etc/sudoers.d/aur-helper-backup`；以 `chmod 440 /etc/sudoers.d/aur-helper-backup'` 结尾；**不得含 `tee `**（禁止覆盖写） |

### 7.6 `commands/sysops/software_sync/aur/engine/engine_tests.rs`（3 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T162 | `test_upsert_one_creates_new_with_empty_upstream_url` ★ | `upsert_one(db, "foo-bin", aurJSON)` 对不存在包：created=true；`upstream_url=NULL`；`package_type_id=Binary`；`checker_type_id=GitHubAPI`；`check_binary_files=true`；aur_info 的 `aur_version=1.2.3-1`、`pkgdesc=测试二进制包`、`last_sync_error=NULL` |
| T163 | `test_upsert_one_keeps_existing_upstream_url` ★ | 已有包配置 `https://user-configured.example`，AUR 同步传入新 Version → created=false；`upstream_url` 保持用户值 |
| T164 | `test_merge_pkgnames_dedups_and_unions` | `merge_pkgnames({"a","b"}, [b,c])` → 集合 {a,b,c}，长度 3 |

---

## 8. 基础设施（3 条）

| ID | 旧测试 | 锁定的行为 / Go 断言要点 |
|---|---|---|
| T165 | `test_shared_client_singleton` | `shared_client()` 进程级单例：两次调用返回同一指针 |
| T166 | `test_client_config_default` | `ClientConfig::default()`：`timeout_secs=30`、`connect_timeout_secs=10`、`use_proxy=false`、`follow_redirects=true` |
| T167 | `export_bindings` ⚠ | **非行为测试**，仅导出 `src/bindings.ts`（tauri-specta）。Go 版无需移植（可删）；不纳入 `go test` 基线 |

---

## 9. 机器相关 / 无法直接移植的测试处理

| ID | 问题 | 迁移处理 |
|---|---|---|
| T012 | 依赖系统 `vercmp` 命令存在 | 保留：Arch 上执行 `vercmp` 对拍；`vercmp` 不存在时 `t.Skip`，不失败 |
| T062 / T063 | 原测试是内联断言，没调用真实校验函数 | **加强**：在 Go 侧直接测真实 `ValidateUpstreamURL`（含 `file://`、`javascript:`、`--no-sandbox`、相对/绝对路径拒绝） |
| T101 | 依赖环境变量 `AUR_ARCHIVE_SAMPLE` 的真实归档 | 保留门控（未设环境变量则跳过）；另加小型内嵌 fixture 做常规覆盖 |
| T136 / T137 | 硬编码本机 `~/.config/.../tmp/proxy_rules.js` 路径和 44 条计数 | **改为内嵌 fixture 文件**（复制该规则文件到 `testdata/proxy_rules.js`）；注释条目不得导入的断言保留；数量断言改为对 fixture 的稳定计数 |
| T167 | `export_bindings` 无行为语义 | 不移植 |
| T051/T050 | 断言 `None`/`false` 的负例 | 照常移植，Go 用 `nil`/`false` 表达 |

---

## 10. 迁移必须保留的高危不变量（★ 汇总，防回归）

1. **版本比较**：epoch 不可丢；无 epoch=0；缺 pkgrel=0；pkgrel 不得当位置段；`~`<正式版；`rc` 预发布；`_`>同版本；`+`>同版本；`.rN.gHASH` 的 rN 修订号在 `is_outdated` 快路径中保留（T003/T011/T024/T043–T048）。
2. **版本提取**：有捕获组取第 1 组，无捕获组取整段匹配（T052）；`v`/`V` 前缀、app 名前缀、`-amd64-web.deb` 后缀剥离后保留预发布与 pkgrel（T053–T058）；asset 正则绝不匹配 tag 名（T074）。
3. **GraphQL 查询**：`refs` 只能 `TAG_COMMIT_DATE`、不能 `CREATED_AT`/`pushedAt`、`first<=100`、编号别名 `r0...`（T064–T067）。
4. **tags 缓存重算**：配置了正则但零命中/正则非法返回 None，不回退到首个 tag；asset 正则返回 None 是设计行为（T112–T116）。
5. **URL 编码**：AUR form body `arg%5B%5D=`、`+`→`%2B`（T084–T086）；GitHub commits `sha=6.0%2B`（T083）。
6. **AUR 同步**：新建包 `upstream_url` 留空；已存在包保留 `upstream_url` 与用户配置的 `checker_type_id`；`is_outdated` 必须随 AUR 版本重算（T104/T105/T107/T108/T111/T162/T163）。
7. **安全**：备份安装路径须绝对且在 root 内且包扩展名；备份子路径禁 `..`；sudoers 规则无通配符、整行匹配、追加写且 `chmod 440`；PKGBUILD 改写只动 `pkgver/pkgrel`（T139–T152、T157–T161）。
8. **文件名/编码细节**：Arch 包名带 `-` 与 epoch；按 Unicode 字符截断（T093/T153/T154）；百分号解码保留非法序列（T081）。

---

*生成日期：2026-12-31；旧仓基线 commit：aec7d8c；167 条测试分布在 35 个文件。*
