# P1 移植报告：基础领域层（version / apperr / model / cache / store）

日期：2026-12-31
依据：`docs/MIGRATION_SPEC.md` §17 P1、`docs/TEST_SEMANTICS.md`

## 交付模块

| 包 | 文件 | 说明 |
|---|---|---|
| `internal/version` | `git_version.go` `rules.go` `upstream.go` `aur.go` `comparison.go` `utils.go` | ALPM 风格 vercmp 扩展、`AurVersion`/`UpstreamVersion` 解析与清洗规则、git describe、`CompareVersions`/`IsOutdated*` |
| `internal/apperr` | `apperr.go` | 20 个错误码、`{"type","message"}` 序列化形状、中文前缀、仅网络超时/连接可重试 |
| `internal/model` | `model.go` | 枚举（未知值回落 Manual/Compiled/download/other_error）与 10 个核心结构体 |
| `internal/cache` | `domain.go` `config.go` `persistence.go` `manager.go` | 按域内存缓存、TTL/LRU、原子落盘与加载；`Settings` 域不落盘 |
| `internal/store` | `store.go` `schema.go` `migrations_core.go` `migrations_other.go` `migrations_enum.go` `migrations_github.go` `seed.go` `settings.go` `software*.go` `aur_info.go` `upstream_info.go` `cache_software.go` `backup_software.go` `github_tag_cache*.go` `aur_sync.go` | SQLite schema/11 步迁移/seed、各表 CRUD、AUR upsert 与 `is_outdated` 重算 |

## 测试覆盖

| 范围 | 测试文件 | 覆盖编号 | 结果 |
|---|---|---|---|
| 版本比较 | `internal/version/comparison_test.go` | T001–T012（含系统 `vercmp` 对拍，未跳过） | 通过 |
| 版本解析/规则/判定 | `internal/version/version_test.go` | T013–T051 | 通过 |
| 内存缓存 | `internal/cache/cache_test.go` | T124–T129 | 通过 |
| DB AUR 同步/重算 | `internal/store/tests_aur_sync_test.go` | T104–T111、T162–T164 | 通过 |
| DB cache/backup/tags 解析 | `internal/store/tests_cache_backup_test.go` | T112–T123 | 通过 |
| 错误模型 | `internal/apperr/apperr_test.go` | 错误码序列化/可重试/前缀 | 通过 |
| 枚举回落 | `internal/model/model_test.go` | checker/package/status/proxy 解析 | 通过 |

合计 Go 测试覆盖 `TEST_SEMANTICS.md` 中 P1 相关 **58 条**（T001–T051、T104–T129、T162–T164）。

## 旧库兼容验证

`internal/store/legacy_compat_test.go::TestLegacyDatabaseCompatibility` 直接解压只读快照 `legacy-db/my_aur_helper.db.gz` 并跑 `Initialize()`：

- `software_info` 2030 条（迁移前后一致）、`aur_info` 2030 条、`upstream_info` 1983 条
- `is_outdated=1` 302 条（迁移前后一致，`GetSoftwareListEntries()` 统计一致）
- `GetSoftwareListEntries()` 返回 2030 条且字段可完整扫描；`GetAllSoftware()` 2030 条、`language_id` JSON 解析正常
- `backup_software` 514 条、`cache_software` 1 条、`github_tag_cache` 1213 条、`settings` ≥ 43 条均可正常读取
- 抽样对比 raw SQL：`is_outdated=1` 首条记录的 AUR/上游版本字段齐全且一致

## 文档漂移修正

`TEST_SEMANTICS.md` T118 原写“`pkgver` 位于 `filename` 前”，但旧测试代码仅断言两列存在，未断言顺序；旧版 `schema.rs` 与旧库实际列序均为 `id, name, filename, epoch, pkgver, ...`。已修正文档描述，测试按旧测试真实语义断言（存在性 + 旧数据保留 + `full_path` 回填）。

## 校验命令

```bash
gofmt -l .        # 空
go vet ./...      # 通过
go test -count=1 ./...  # 全绿
```
