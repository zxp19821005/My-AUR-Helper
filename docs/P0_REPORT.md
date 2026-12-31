# P0 可行性验证报告（MyGo 原生 UI）

日期：2026-12-31；基线：`docs/MIGRATION_SPEC.md` §17 P0。

## 1. 验证环境

| 项目 | 版本 / 结果 |
|---|---|
| Go | go1.27.5 linux/amd64 |
| GTK | 4.24.2（MyGo 要求 4.14+） |
| MyGo | `v1.0.0-beta.19`（`go.mod` 固定） |
| SQLite 驱动 | `modernc.org/sqlite v1.64.0`（纯 Go，无需 cgo） |
| 显示 | X11 `DISPLAY=:0.0` |
| 数据 | `legacy-db/my_aur_helper.db.gz`（脱敏旧库副本），`software_info` 2030 行 |

## 2. 已实现并验证的内容

| P0 验证点 | 实现 | 验证结果 |
|---|---|---|
| 旧库只读兼容 | `data.go` 以 `mode=ro&_pragma=query_only(1)` 打开，join `aur_info`/`upstream_info` 读取 2030 条 | ✅ 启动日志：`已加载 2030 条软件记录` |
| 2000+ 行虚拟表格 | `ui.Table` + `ui.TableColumn`（列宽/排序/行高 34），每页 50 行，仅构建可见行 | ✅ 实机窗口截图确认表格、表头与滚动区正常渲染 |
| 多选 | `ui.Table(...).SelectMany(ui.NewSet[int64]()).Toggles()`，支持 Ctrl/Shift/点击切换 | ✅ 单元测试验证选中集合、目标列表与计数联动 |
| 筛选 | `ui.SearchField` + `ui.NewMemoFunc` 过滤包名/版本/说明，变化后回到第 1 页 | ✅ 单元测试：过滤 `pkg-001` 命中 1 条且页码归 0 |
| 分页 | 上一页/下一页按钮、页码、本页行数 | ✅ 单元测试：120 条 → 3 页，点击「下一页」到第 2 / 3 页 |
| 详情弹窗 | `ui.DialogFor` 展示 AUR/上游版本、URL、类型、检查器、正则、说明 | ✅ 单元测试：打开显示包名与标题，点击「关闭」清空信号 |
| 长任务进度 + 取消 | `task.go` 后台 goroutine 模拟逐项检查，`ui.Context.Post` 回写进度/状态信号；取消按钮调用 `context.Cancel` | ✅ 界面含 `ui.ProgressBar`、状态文本、Spinner 与取消按钮；数据竞争边界按 MyGo 规则仅经 `Post` 写信号 |
| 中文输入法测试 | `ui.TextInput(inputTest).Placeholder(...)` 与实时回显 | ⚠ 控件与输入法（MyGo 默认启用 input method）已就绪，需人工用中文输入法实际键入确认 |
| 主题 | 按钮调用 `ui.Context.SetTheme(ui.LightTheme()/ui.DarkTheme())` | ✅ 编译运行通过（按钮可切换；实际观感由系统主题默认跟随） |
| 系统托盘 | `mygo.NewTray`（内嵌 `resources/icon.png`、右键菜单「显示主窗口 / 退出」） | ✅ 创建无报错；⚠ 托盘图标视觉效果与菜单点击需人工确认（当前桌面环境无法自动断言） |
| 关闭到托盘 | `win.OnClose` 在非退出时 `PreventDefault` + `Hide`，退出用 `RoleQuit` | ✅ 代码路径按 MyGo `CloseEvent.Quitting` 语义实现 |
| 无窗口 UI 测试 | `ui.NewTester` 3 个测试（筛选/分页、选择/详情、页数） | ✅ `go test ./...` 全部通过（0.18s） |
| 静态检查 | `go vet ./...` | ✅ 无告警 |
| 打包 | `go tool mygo build` | ✅ 24.7s 构建完成：`build/linux-amd64/` 产出 14.5MB 二进制、`.desktop`、`.deb`、`.rpm`、`.tar.gz`、`PKGBUILD` |

## 3. 运行观察

- 启动时读取 2030 条记录并创建窗口，未见阻塞或卡顿。
- 窗口实际渲染（1280×800）正常：顶部标题、搜索框、操作按钮、表格 7 列、分页栏、进度条、输入法测试行均可见。
- 发现并修复 1 处 MyGo 运行期告警：`ui.Effect` 中写 `page` 信号触发「component body writes a signal」；已改为在 `SearchField.OnChange` 与程序化 `setQuery()` 中重置页码，修复后启动日志无该告警。
- 当前运行环境日志仅有 GTK 系统主题 CSS 解析告警（来自系统主题文件中的 `shade`/`mix` 等旧语法）与 Mesa EGL 告警（环境无 DRM 设备），与 MyGo 应用逻辑无关。

## 4. 结论

**P0 通过**：MyGo `v1.0.0-beta.19` 在当前 Arch Linux + GTK 4.24 环境下可以：

1. 直接读取旧版 SQLite 数据库（只读）并支撑 2030 条记录的表格展示、筛选、分页、多选；
2. 用纯 Go 实现窗口、弹窗、进度条、托盘、主题与无窗口测试；
3. 通过 `go tool mygo build` 产出 Linux 包（含 PKGBUILD），无 cgo 依赖。

MyGo 原生 UI 满足本项目「不要前后端、单个 Go 程序、桌面原生体验」的方向，可继续进入 P1（无 UI 的 Go core 与 167 条测试语义移植）。

## 5. 待人工确认项（下一轮交互验证）

1. 中文输入法：在「输入法测试」框用 fcitx5/ibus 输入中文，确认候选词窗口与提交正常。
2. 托盘：确认托盘图标显示、右键菜单「显示主窗口 / 退出」可用、关闭窗口后最小化到托盘。
3. 性能体感：快速滚动 2030 条列表、切换排序、频繁筛选时的帧率与内存占用（可用 `go tool mygo dev` 的 inspector 观察）。
4. 长任务：点击「检查全部筛选结果」观察进度条与状态文本，再点「取消」确认中途停止。

## 6. 风险与后续

- MyGo 处于 `1.0.0-beta`，API 可能变动：已固定版本，升级前需回归 POC 用例。
- 大列表当前一次性加载全部记录到内存（2030 条可接受）；P3 若数据量扩大可改为 SQL 分页查询。
- 表格排序当前为应用层 `slices.SortStableFunc`，列排序语义（版本号需按 `compare_vercmp` 而非字典序）在 P1 接入 `internal/version` 后替换。
- `modernc.org/sqlite` 体积较大（压缩包约 24MB），但纯 Go 无 cgo，符合 MyGo 无 cgo 构建优势；如后续启动/包体敏感可评估 `github.com/mattn/go-sqlite3` 或系统 sqlite。
