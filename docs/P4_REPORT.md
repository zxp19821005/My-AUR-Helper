# P4 移植报告：打包与替换旧 Tauri 版

日期：2026-12-31
依据：`docs/MIGRATION_SPEC.md` §17 P4（打包 + 替换旧 Tauri 版；旧仓 README 归档说明）

## 1. 交付内容

| 项 | 说明 |
|---|---|
| 版本 | `mygo.json` 升级为 `0.2.0`（构建产物、PKGBUILD、桌面入口同步） |
| 打包脚本 | `dev.sh` 新增 `install`（用户级安装并替换桌面入口）与 `package`（`makepkg -f` 生成 Arch 安装包） |
| 构建产物 | `build/linux-amd64/`：`my-aur-helper` 二进制、`my-aur-helper-0.2.0-linux-amd64.tar.gz`、`.deb`、`.rpm`、`PKGBUILD`、`my-aur-helper.desktop`、256/512 图标、`install.sh` |
| Arch 安装包 | `build/linux-amd64/my-aur-helper-0.2.0-1-x86_64.pkg.tar.zst`（8.8 MB） |
| 本机安装 | `~/.local/my-aur-helper.app/` + `~/.local/share/applications/my-aur-helper.desktop` |
| 旧仓归档 | `My-AUR-Helper-Tauri-Rust` README 归档说明已存在（commit `3cd95b5`），指向新仓库 `https://github.com/zxp19821005/My-AUR-Helper` |

## 2. 打包验证

```bash
./dev.sh build      # go tool mygo build
./dev.sh package    # makepkg -f（在 build/linux-amd64 内执行）
```

- `makepkg` 成功生成 `my-aur-helper 0.2.0-1 (x86_64)`。
- `pacman -Qp build/linux-amd64/my-aur-helper-0.2.0-1-x86_64.pkg.tar.zst`：`my-aur-helper 0.2.0-1`。
- `PKGBUILD` 声明的依赖 `gtk4>=1:4.14`、`webkitgtk-6.0` 在本机均已满足（gtk4 1:4.24.2-1、webkitgtk-6.0 2.54.6-1）。
- 包内文件：`/opt/my-aur-helper/{my-aur-helper,icon.png,.mygo-files}`、`/usr/share/applications/my-aur-helper.desktop`、`/usr/share/icons/hicolor/{256x256,512x512}/apps/my-aur-helper.png`。

## 3. 替换旧 Tauri 版

旧版以旧仓库 `src-tauri/target/debug/my-aur-helper` 的调试二进制 + 手写 desktop 文件运行：

- 替换前 `~/.local/share/applications/my-aur-helper.desktop`：`Exec="/run/media/zxp/LocalBak/git/My-AUR-Helper/src-tauri/target/debug/my-aur-helper"`（旧仓归档后该路径已失效）。
- 执行 `./dev.sh install`（`install.sh` 用户级安装，无需 root）后，`~/.local/share/applications/my-aur-helper.desktop` 更新为：

```ini
[Desktop Entry]
Type=Application
Name=My-AUR-Helper
Exec="/home/zxp-archlinux/.local/my-aur-helper.app/my-aur-helper"
Icon="/home/zxp-archlinux/.local/my-aur-helper.app/my-aur-helper.png"
Categories=Utility;
Terminal=false
StartupWMClass=my-aur-helper
```

- 配置与数据目录沿用旧路径 `~/.config/com.zxp19821005.aur-helper/`（数据库、日志、内存缓存、代理规则），未新建目录。
- 迁移前已备份真实数据库：`~/.config/com.zxp19821005.aur-helper/my_aur_helper.db.pre-go-p4`。
- 首次启动已安装二进制（X11，`DISPLAY=:0.0`）：进程持续存活至 8 秒超时（退出码 124，无崩溃/无 panic），日志文件 `logs/applog-2026-12-31.log` 追加新格式启动行 `INFO: [main] 启动 My-AUR-Helper，数据库: ...`。
- 启动后核验真实库：`software_info=2030`、`is_outdated=1` 为 `302`、表数量 12、`journal_mode=wal`，与迁移前及旧版一致。

## 4. 验证结果

- `./dev.sh check`：`gofmt -l .` 为空、`go vet ./...` 通过、`go test -count=1 ./...` 全绿（含 `TestLegacyDatabaseCompatibility` 与 `TestLegacyDatabaseInUI`）。
- 旧库兼容指标：`list_software_view` 2030 条、`is_outdated` 302 条，与旧版一致。
- `pacman -Qp` 与包内文件清单校验通过。
- GitHub dependabot 提示的低危间接依赖 `github.com/cloudflare/circl v1.6.2` 已升级至 `v1.6.3`（commit `47ad821`），并重新执行 `./dev.sh install` 使本机安装版本与仓库一致。
- GitHub dependabot 提示的低危间接依赖 `github.com/cloudflare/circl v1.6.2` 已升级至 `v1.6.3`（commit `47ad821`），并重新执行 `./dev.sh install` 使本机安装版本与仓库一致。

## 5. 待观察项（日常使用一周无回归）

P4 验收中「日常使用一周无回归」需在实际使用中持续观察，重点回归路径：

1. 启动/关闭到托盘/托盘菜单退出、设置页保存与重启后生效。
2. 软件管理：2030 条列表滚动与筛选、勾选后检查所选、AUR 同步、手动导入/编辑/删除。
3. 上游检查：GitHub GraphQL 批量、tags 缓存命中不发起网络请求、asset 正则包（如 `electronXX-bin`）版本提取。
4. 软件更新：预览 diff、写回 PKGBUILD（含 `PKGBUILD.bak`）。
5. 备份/缓存管理：扫描、去重、缓存备份、sudoers 免密检测与安装/清理命令展示。
6. 代理：抓取/测试/批量测试与统计写入。

如发现回归，修复后随下一次提交发布（`./dev.sh install` 重新安装即可覆盖 `~/.local/my-aur-helper.app`）。
