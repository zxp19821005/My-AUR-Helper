# My-AUR-Helper

Arch Linux AUR 助手，使用 **Go + [MyGo](https://mygo.run/) 原生 UI** 重写（无 WebView、无前后端 IPC）。

旧版 Tauri + Rust 实现已归档：<https://github.com/zxp19821005/My-AUR-Helper-Tauri-Rust>

## 当前状态：P4 打包与替换旧 Tauri 版完成

已完成 P1 基础领域层：`internal/version`（T001–T051）、`internal/apperr`、`internal/model`、`internal/cache`（T124–T129）、`internal/store`（SQLite schema/迁移/CRUD/AUR 同步，T104–T123、T162–T164）。

已完成 P2 检查器/同步管线：`internal/httpclient`（T165–T166）、`internal/checker`（含 `github` GraphQL/asset/缓存，T052–T083）、`internal/aur`（T084–T103）、`internal/proxy`（T130–T138）、`internal/service`（AUR 同步、检查管线、上游 URL 校验）。

已完成 P3 原生 UI 与全部领域服务：

- 页面（MyGo 原生 UI）：仪表盘（聚合统计/更新占比/维护工具）、软件管理（虚拟表格/筛选/分页/多选/检查/同步/导入/删除）、软件详情（描述→上游→依赖→语言 → 状态行 → 侧卡片 → 工具栏）、软件更新（预览 diff + 写回 PKGBUILD）、备份管理（扫描/去重/删除/安装 + sudoers 检测）、缓存管理（扫描/备份/清理/安装）、代理设置（抓取/解析/测试/编辑）、设置（分类草稿保存/重置、令牌脱敏、日志与内存缓存）、许可证管理（SPDX 同步）、编程语言管理、日志查看
- 数据兼容：直接打开旧库并迁移，`list_software_view` 返回 2030 条，`is_outdated=1` 数量与旧版一致（302）
- 无窗口 UI 测试（`ui.NewTester`）覆盖各页面渲染与核心交互，并含旧库副本端到端测试

已完成 P4 打包与本机替换：

- 版本 `0.2.0`：`./dev.sh build` 生成二进制/tar.gz/deb/rpm/PKGBUILD，`./dev.sh package` 用 `makepkg` 生成 Arch 安装包，`./dev.sh install` 安装到 `~/.local/my-aur-helper.app` 并替换旧 Tauri 版桌面入口
- 真实旧库首次启动验证通过：迁移后 `software_info=2030`、`is_outdated=302` 与旧版一致，日志正常写入 `~/.config/my_aur_helper/logs`
- 配置目录统一为 `~/.config/my_aur_helper/`（数据库、`logs/`、`cache/`、`tmp/`），启动时自动迁移旧设置中的日志/缓存目录路径
- 使用内嵌 Lucide 图标（侧栏、页面标题、统计卡片与按钮），窗口显式设置 128×128 `_NET_WM_ICON` 以保证任务栏图标正常显示
- 设置 → 显示设置新增按钮显示方式：仅显示图标 / 仅显示文字 / 图标和文字，保存后立即全局生效
- 旧仓 `My-AUR-Helper-Tauri-Rust` README 归档说明已存在并指向本仓库

详细验证结果见 [`docs/P4_REPORT.md`](docs/P4_REPORT.md)（此前阶段见 P0/P1/P2/P3 报告）。

## 运行

```bash
# 开发模式：自动准备旧库副本、编译并运行，支持热重载（改代码自动重编译重启）
./dev.sh

# 其他命令：打包 / 安装 / Arch 包 / 测试 / 格式+vet+测试 / 清理
./dev.sh build      # 生成 build/linux-amd64/ 下的二进制与安装介质
./dev.sh install    # 用户级安装并替换旧版桌面入口（无需 root）
./dev.sh package    # 用 makepkg 生成 .pkg.tar.zst（Arch 安装包）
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

- [`docs/DEV_RULES.md`](docs/DEV_RULES.md)：开发协作规则（禁止自行编译/安装/启动程序；`dev.sh` 热重载说明）
- [`docs/MIGRATION_SPEC.md`](docs/MIGRATION_SPEC.md)：从旧版迁移的完整规范（DB schema、版本规则、checker、GraphQL 约束、命令清单、移植顺序）
- [`docs/TEST_SEMANTICS.md`](docs/TEST_SEMANTICS.md)：旧版 167 个单元测试的行为基线
- [`docs/P0_REPORT.md`](docs/P0_REPORT.md)：P0 验证结果与结论
- [`docs/P1_REPORT.md`](docs/P1_REPORT.md)：P1 基础领域层移植与旧库兼容验证结果
- [`docs/P2_REPORT.md`](docs/P2_REPORT.md)：P2 检查器/AUR/代理/服务管线移植与验证结果
- [`docs/P3_REPORT.md`](docs/P3_REPORT.md)：P3 MyGo 页面替换、88 命令覆盖对照与旧库兼容验证
- [`docs/P4_REPORT.md`](docs/P4_REPORT.md)：P4 打包产物、本机替换旧 Tauri 版与真实旧库启动验证
- [`legacy-db/README.md`](legacy-db/README.md)：脱敏旧库快照说明
