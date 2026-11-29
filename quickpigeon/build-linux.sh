#!/bin/bash
# 快鸽 · Linux 构建脚本
# 产物：
#   dist/quickpigeon-<版本>-linux-<架构>.tar.gz        命令行版（qp）
#   dist/quickpigeon-<版本>-linux-<架构>-gui.tar.gz    原生界面版（快鸽 窗口 + qp-core 内核）
#
# 原生界面只用系统自带的 X11 / Xft / fontconfig（零第三方打包），编它需要开发头文件：
#   Debian/Ubuntu: sudo apt install libx11-dev libxft-dev libfontconfig1-dev libxrender-dev pkg-config
set -euo pipefail

cd "$(dirname "$0")"
export COPYFILE_DISABLE=1

VERSION="${VERSION:-1.3.0}"
DIST="$(pwd)/../dist"
# 本地（macOS 自带 go 版本较旧时用自定义 SDK）与 CI 通用
if [ -d "/Users/zwd/go-sdk/bin" ]; then export PATH="/Users/zwd/go-sdk/bin:$PATH"; fi
export GOCACHE="$HOME/Library/Caches/go-build"
export GOPATH="$HOME/go"
mkdir -p "$DIST" /tmp/qp-build

# 能否编出带界面的版本：必须是 Linux 主机（cgo 不能交叉编译）且装了 Xft 等开发库
has_gui_deps() {
  [ "$(uname -s)" = "Linux" ] || return 1
  command -v pkg-config >/dev/null 2>&1 || return 1
  pkg-config --exists xft x11 fontconfig xrender 2>/dev/null || return 1
  [ -f /usr/include/X11/Xft/Xft.h ] || return 1
}

for arch in amd64 arm64; do
  echo "=== 构建 Linux $arch 命令行版 ==="
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "/tmp/qp-build/qp-core-linux-$arch" .

  pkg="/tmp/qp-build/quickpigeon-$VERSION-linux-$arch"
  rm -rf "$pkg"
  mkdir -p "$pkg"
  cp "/tmp/qp-build/qp-core-linux-$arch" "$pkg/qp"
  chmod +x "$pkg/qp"
  cp linux/使用说明.txt "$pkg/使用说明.txt"

  tar -czf "$DIST/quickpigeon-$VERSION-linux-$arch.tar.gz" -C /tmp/qp-build "$(basename "$pkg")"
  echo "  → dist/quickpigeon-$VERSION-linux-$arch.tar.gz ($(du -h "$DIST/quickpigeon-$VERSION-linux-$arch.tar.gz" | cut -f1))"
done

if has_gui_deps; then
  arch="$(go env GOARCH)"
  echo "=== 构建 Linux $arch 界面版（cgo + X11/Xft）==="
  CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o /tmp/qp-build/快鸽 .
  cp /tmp/qp-build/快鸽 /tmp/qp-build/qp-core

  pkg="/tmp/qp-build/quickpigeon-$VERSION-linux-$arch-gui"
  rm -rf "$pkg"
  mkdir -p "$pkg"
  cp /tmp/qp-build/快鸽 "$pkg/快鸽"
  cp /tmp/qp-build/qp-core "$pkg/qp-core"
  cp linux/使用说明.txt "$pkg/使用说明.txt"
  chmod +x "$pkg/快鸽" "$pkg/qp-core"

  tar -czf "$DIST/quickpigeon-$VERSION-linux-$arch-gui.tar.gz" -C /tmp/qp-build "$(basename "$pkg")"
  echo "  → dist/quickpigeon-$VERSION-linux-$arch-gui.tar.gz ($(du -h "$DIST/quickpigeon-$VERSION-linux-$arch-gui.tar.gz" | cut -f1))"
else
  echo "=== 跳过界面版：当前主机不是 Linux，或缺少 X11/Xft 开发库 ==="
  echo "    安装：sudo apt install libx11-dev libxft-dev libfontconfig1-dev libxrender-dev pkg-config"
fi
