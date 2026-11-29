#!/bin/bash
# 快鸽 · Linux 命令行版构建脚本
# 产物：dist/quickpigeon-<版本>-linux-<架构>.tar.gz
set -euo pipefail

cd "$(dirname "$0")"
export COPYFILE_DISABLE=1

VERSION="${VERSION:-1.2.1}"
DIST="$(pwd)/../dist"
# 本地（macOS 自带 go 版本较旧时用自定义 SDK）与 CI 通用
if [ -d "/Users/zwd/go-sdk/bin" ]; then export PATH="/Users/zwd/go-sdk/bin:$PATH"; fi
export GOCACHE="$HOME/Library/Caches/go-build"
export GOPATH="$HOME/go"
mkdir -p "$DIST" /tmp/qp-build

for arch in amd64 arm64; do
  echo "=== 构建 Linux $arch ==="
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "/tmp/qp-build/qp-core-linux-$arch" .

  pkg="/tmp/qp-build/quickpigeon-$VERSION-linux-$arch"
  rm -rf "$pkg"
  mkdir -p "$pkg"
  cp "/tmp/qp-build/qp-core-linux-$arch" "$pkg/qp-core"
  chmod +x "$pkg/qp-core"
  cp linux/使用说明.txt "$pkg/使用说明.txt"

  tar -czf "$DIST/quickpigeon-$VERSION-linux-$arch.tar.gz" -C /tmp/qp-build "$(basename "$pkg")"
  echo "  → dist/quickpigeon-$VERSION-linux-$arch.tar.gz ($(du -h "$DIST/quickpigeon-$VERSION-linux-$arch.tar.gz" | cut -f1))"
done
