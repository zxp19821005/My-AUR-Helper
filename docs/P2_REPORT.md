# P2 移植报告：检查器 / AUR / 代理 / 服务管线

日期：2026-12-31
依据：`docs/MIGRATION_SPEC.md` §6–§7、§17 P2，`docs/TEST_SEMANTICS.md`

## 交付模块

| 包 | 文件 | 说明 |
|---|---|---|
| `internal/httpclient` | `config.go` `retry.go` | 共享 HTTP 客户端单例、超时/连接/代理配置、仅超时/连接错误可重试的指数退避（T165–T166） |
| `internal/checker` | `types.go` `helpers.go` `extract.go` `browser.go` `redirect.go` `redirect_parse.go` `http_checker.go` `gitee.go` `gitlab.go` `manual.go` | 版本提取清洗、HTML 转文本、上游 URL 校验、Browser/Redirect/HTTP/Gitee/GitLab/Manual 检查器（T052–T063、T068–T071、T078–T082） |
| `internal/checker/factory` | `factory.go` | 按检查器类型构造实例（独立包避免与 `github` 子包循环依赖） |
| `internal/checker/github` | `api_urls.go` `query.go` `snapshot.go` `regex_check.go` `binary.go` `tags.go` `release.go` `history.go` `repo_info.go` `git_describe.go` `checkers.go` `batch.go` | GraphQL 批量（10 仓库/块、refs 上限 100、`TAG_COMMIT_DATE` 排序）、asset 正则与通道筛选、releases 历史扫描、git describe、tags 回填（T064–T067、T072–T077、T083） |
| `internal/aur` | `rpc.go` `metadata.go` | RPC v5 批量查询、反爬判定、元数据归档 gzip 解析/白名单字段/TTL 缓存/304 复用（T084–T103） |
| `internal/proxy` | `parse_array.go` `parse.go` `fetch.go` `test.go` | 规则 JS 数组状态机解析（跳过注释）、代理 URL 规整与协议头剥离推断、测试 URL 构造、主机提取、延迟测试（T130–T138） |
| `internal/service` | `sync.go` `pkgbuild.go` `check.go` `check_batch.go` `check_write.go` `cache.go` `validate.go` `config.go` | AUR 同步链路（全量/维护者/仅 `aur_info`/搜索/导入/本地 PKGBUILD 解析与合并）、检查管线（缓存状态机、GraphQL 批量、REST 回落、单事务写库、语言解析、缓存补写）、上游 URL 校验（10 并发/10s） |

## 测试覆盖

| 范围 | 测试文件 | 覆盖编号 | 结果 |
|---|---|---|---|
| 通用检查器/提取/重定向/Browser/HTTP | `internal/checker/checker_test.go` | T052–T063、T068–T071、T078–T082 | 通过 |
| GitHub 检查器/GraphQL/asset/URL | `internal/checker/github/github_test.go` | T064–T067、T072–T077、T083 | 通过 |
| AUR RPC 与归档 | `internal/aur/rpc_test.go`、`internal/aur/metadata_test.go` | T084–T103（T101 环境变量门控，未设跳过） | 通过 |
| 代理解析与测试 | `internal/proxy/proxy_test.go` | T130–T138（fixture 替代家目录，44 条稳定计数） | 通过 |
| HTTP 客户端 | `internal/httpclient/config_test.go` | T165–T166 | 通过 |
| 服务管线 | `internal/service/pkgbuild_test.go`、`internal/service/check_test.go` | PKGBUILD 解析/合并、缓存命中写库与 `is_outdated`、单包校验前提、上游 URL 状态分类 | 通过 |

合计覆盖 P2 相关编号 **63 条**（T052–T083、T084–T103、T130–T138、T165–T166）及新增 service 行为测试；`internal/service` 无对应旧编号测试。

## 真实 GitHub Token 验证

从本机旧库 `settings.github_token` 读取真实 Token（仅输出长度，不打印明文），通过 `github.QueryChunk` 批量查询 `electron/electron` 与 `zxp19821005/My_AUR_Files`：

- `aliases=2`，`r0`（37,724 字节）与 `r1`（3,810 字节）均存在且非 `null`，各含 4 个字段
- 标记 `GraphQL R0_NONE_CHECK_OK`：确认当前 GraphQL schema（`refs(first:100, orderBy: TAG_COMMIT_DATE)`、无 `pushedAt`）不会触发整批 `repository=null`

## 关键实现约束

- `version_extract_regex` 双语义：`HasFileExtension` 判定 asset 正则，asset 正则不匹配 tag 名；缓存命中阶段要求仓库下全部包都能重算才跳过网络，asset 正则包强制放行到网络检查
- GitHub 缓存状态机：Miss / Hit / Extend / Recalculate / Deleted，过期调用 `releases/latest` 校验
- 检查结果写库：`upstream_version` 去首 `v`、`upstream_url_status`/`last_check_error` 置空、仅用户未设语言时写入推断语言、无 AUR 版本时 `is_outdated=true`
- AUR 元数据归档使用标准库 `compress/gzip`，无管道死锁；HTML 报“反爬”、空结果报“空基线”

## 校验命令

```bash
gofmt -l .              # 空
go vet ./...            # 通过
./dev.sh check          # 格式 + vet + 全量测试通过
```
