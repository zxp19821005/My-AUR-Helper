#!/usr/bin/env bash
# dev.sh - My-AUR-Helper 根目录开发脚本
#
# 功能：
#   - dev（默认）：准备只读数据库副本，执行 MyGo 原生开发模式（热重载）。
#     `go tool mygo dev` 监听 Go 源码、mygo.json、resources 等构建输入，
#     改动后自动重新编译并重启应用；编译失败时保留旧进程继续运行。
#     终端交互：输入 r 回车手动重建重启，c 回车清屏，q 回车退出。
#   - build：打包构建（go tool mygo build，产物在 build/linux-amd64/）。
#   - install：构建并安装到当前用户（~/.local/my-aur-helper.app），
#              写入桌面入口替换旧 Tauri 版（无需 root）。
#   - package：构建并用 makepkg 生成 Arch Linux 安装包（.pkg.tar.zst）。
#   - test ：运行全部 Go 测试（含无窗口 UI 测试）。
#   - check：格式检查 + go vet + 测试。
#   - clean：清理 build/ 与 .mygo/ 产物。
#   - help ：显示用法。
#
# 环境变量：
#   MY_AUR_HELPER_DB  指定数据库路径（默认 /tmp/my_aur_helper.db，
#                     不存在时自动从 legacy-db/my_aur_helper.db.gz 解压）
#   GOPROXY           Go 模块代理（默认 goproxy.io + proxy.golang.org）
#
# 用法：
#   ./dev.sh            # 编译并运行，支持热重载
#   ./dev.sh build      # 生产打包
#   ./dev.sh test       # 测试
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

ts() { date '+%H:%M:%S'; }
info() { echo -e "${CYAN}[$(ts)] [INFO]${NC}  $1"; }
ok()   { echo -e "${GREEN}[$(ts)] [OK]${NC}    $1"; }
warn() { echo -e "${YELLOW}[$(ts)] [WARN]${NC}  $1"; }
err()  { echo -e "${RED}[$(ts)] [ERROR]${NC} $1"; }

# 国内网络优先走 goproxy.io，避免下载大模块（如 modernc.org/sqlite）卡住
export GOPROXY="${GOPROXY:-https://goproxy.io,https://proxy.golang.org,direct}"

# 准备只读数据库副本：未显式指定 MY_AUR_HELPER_DB 时用 /tmp 副本，
# 避免与旧版 Tauri 应用同时写同一个 ~/.config 下的数据库。
prepare_db() {
    if [[ -n "${MY_AUR_HELPER_DB:-}" ]]; then
        if [[ ! -f "$MY_AUR_HELPER_DB" ]]; then
            err "MY_AUR_HELPER_DB 指向的数据库不存在: $MY_AUR_HELPER_DB"
            exit 1
        fi
        ok "使用指定数据库: $MY_AUR_HELPER_DB"
        export MY_AUR_HELPER_DB
        return
    fi

    local db="/tmp/my_aur_helper.db"
    if [[ ! -f "$db" ]]; then
        if [[ -f "$ROOT_DIR/legacy-db/my_aur_helper.db.gz" ]]; then
            info "解压旧版数据库快照到 $db ..."
            gzip -dc "$ROOT_DIR/legacy-db/my_aur_helper.db.gz" > "$db"
            ok "数据库副本已就绪: $db"
        else
            warn "未找到 legacy-db/my_aur_helper.db.gz，尝试使用 ~/.config 下的旧库（只读）"
            local real_db="$HOME/.config/com.zxp19821005.aur-helper/my_aur_helper.db"
            if [[ -f "$real_db" ]]; then
                db="$real_db"
                ok "使用旧库: $db"
            else
                err "找不到任何可用数据库，请设置 MY_AUR_HELPER_DB"
                exit 1
            fi
        fi
    else
        ok "复用已有数据库副本: $db"
    fi
    export MY_AUR_HELPER_DB="$db"
}

usage() {
    cat <<EOF
用法: ./dev.sh [command]

命令:
  dev     编译并运行，支持热重载（默认）
          监听 Go 源码/mygo.json/resources，改动后自动重编译并重启；
          编译失败时保留旧窗口继续运行；终端按 r 重建、c 清屏、q 退出
  build   生产打包（输出 build/linux-amd64/，含二进制/desktop/deb/rpm/PKGBUILD）
  install 构建并安装到当前用户（~/.local/my-aur-helper.app），替换旧版桌面入口
  package 构建并用 makepkg 生成 Arch Linux 安装包
  test    运行全部测试
  check   格式检查 + go vet + 测试
  clean   清理 build/ 与 .mygo/ 产物
  help    显示本帮助

环境变量:
  MY_AUR_HELPER_DB  数据库路径（默认 /tmp/my_aur_helper.db，自动从快照解压）
  GOPROXY           Go 模块代理（默认 ${GOPROXY}）
EOF
}

cmd_dev() {
    prepare_db
    info "启动 MyGo 原生开发模式（热重载：改代码自动重编译并重启）"
    info "数据库: $MY_AUR_HELPER_DB"
    info "终端交互: r=重建重启  c=清屏  q=退出"
    exec go tool mygo dev
}

cmd_build() {
    info "打包构建中..."
    go tool mygo build
    ok "构建完成，产物在 build/linux-amd64/"
    ls -lh build/linux-amd64/ 2>/dev/null || true
}

cmd_install() {
    cmd_build
    info "安装到当前用户并替换旧版桌面入口..."
    sh "$ROOT_DIR/build/linux-amd64/install.sh"
    ok "安装完成：~/.local/my-aur-helper.app（桌面入口已更新）"
}

cmd_package() {
    cmd_build
    info "使用 makepkg 生成 Arch Linux 安装包..."
    (cd "$ROOT_DIR/build/linux-amd64" && makepkg -f)
    ok "安装包已生成：build/linux-amd64/my-aur-helper-*.pkg.tar.zst"
}

cmd_test() {
    info "运行测试..."
    go test -count=1 ./...
    ok "测试通过"
}

cmd_check() {
    info "检查 Go 格式..."
    local unformatted
    unformatted="$(gofmt -l .)"
    if [[ -n "$unformatted" ]]; then
        err "以下文件未格式化，请运行 gofmt -w .："
        echo "$unformatted"
        exit 1
    fi
    ok "格式检查通过"

    info "运行 go vet..."
    go vet ./...
    ok "go vet 通过"

    info "运行测试..."
    go test -count=1 ./...
    ok "测试通过"
}

cmd_clean() {
    info "清理构建产物..."
    rm -rf "$ROOT_DIR/build" "$ROOT_DIR/.mygo"
    ok "清理完成"
}

case "${1:-dev}" in
    dev)     cmd_dev ;;
    build)   cmd_build ;;
    install) cmd_install ;;
    package) cmd_package ;;
    test)    cmd_test ;;
    check)   cmd_check ;;
    clean)   cmd_clean ;;
    help|-h|--help) usage ;;
    *)
        err "未知命令: $1"
        usage
        exit 1
        ;;
esac
