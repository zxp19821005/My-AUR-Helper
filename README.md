# My-AUR-Helper

Arch Linux AUR 助手，使用 **Go + [MyGo](https://mygo.run/) 原生 UI** 重写（无 WebView、无前后端 IPC）。

旧版 Tauri + Rust 实现已归档：<https://github.com/zxp19821005/My-AUR-Helper-Tauri-Rust>

## 当前状态：P2 检查器 / AUR / 代理 / 服务管线完成

已完成 P1 移植：`internal/version`（版本比较/解析，T001–T051）、`internal/apperr`、`internal/model`、`internal/cache`（T124–T129）、`internal/store`（SQLite schema/迁移/CRUD/AUR 同步，T104–T123、T162–T164），并用旧库快照验证 2030 条记录只读兼容。

已完成 P2 移植：`internal/httpclient`（T165–T166）、`internal/checker` 及 `internal/checker/github`（T052–T083）、`internal/aur`（RPC v5/元数据归档/PKGBUILD，T084–T103）、`internal/proxy`（T130–T138）、`internal/service`（AUR 同步链路、检查管线与缓存状态机、上游 URL 校验）；并用真实 GitHub Token 验证 GraphQL 批量查询 `r0` 非 null。

P0 验证程序（读取旧库副本并展示软件列表）仍可运行：

- 2030 条真实软件记录的只读加载与虚拟化表格（每页 50 行、排序、多选）
- 搜索过滤与分页
- 软件详情弹窗（`ui.DialogFor`）
- 长任务进度条与取消（`ui.Context.Post` 跨线程更新）
- 深色/浅色主题切换
- 系统托盘与关闭到托盘
- 中文输入法测试输入框
- 无窗口 UI 测试（`ui.NewTester`）

详细验证结果与待人工确认项见 [`docs/P0_REPORT.md`](docs/P0_REPORT.md)。

## 运行

```bash
# 开发模式：自动准备旧库副本、编译并运行，支持热重载（改代码自动重编译重启）
./dev.sh

# 其他命令：打包 / 测试 / 格式+vet+测试 / 清理
./dev.sh build
./dev.sh test
./dev.sh check

# 等价的手动步骤
gzip -dc legacy-db/my_aur_helper.db.gz > /tmp/my_aur_helper.db
go run . -db /tmp/my_aur_helper.db
go test ./...
go tool mygo build
```

依赖版本固定：Go 1.27+、GTK 4.14+（本机 4.24）、`github.com/egoist/mygo v1.0.0-beta.19`、`modernc.org/sqlite v1.64.0`。

## 文档

- [`docs/MIGRATION_SPEC.md`](docs/MIGRATION_SPEC.md)：从旧版迁移的完整规范（DB schema、版本规则、checker、GraphQL 约束、命令清单、移植顺序）
- [`docs/TEST_SEMANTICS.md`](docs/TEST_SEMANTICS.md)：旧版 167 个单元测试的行为基线
- [`docs/P0_REPORT.md`](docs/P0_REPORT.md)：P0 验证结果与结论
- [`docs/P1_REPORT.md`](docs/P1_REPORT.md)：P1 基础领域层移植与旧库兼容验证结果
- [`docs/P2_REPORT.md`](docs/P2_REPORT.md)：P2 检查器/AUR/代理/服务管线移植与验证结果
- [`legacy-db/README.md`](legacy-db/README.md)：脱敏旧库快照说明
