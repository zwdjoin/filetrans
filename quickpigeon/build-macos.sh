#!/bin/bash
# 快鸽 · macOS 原生版构建脚本
# 产物：dist/quickpigeon-<版本>-macos-<架构>.zip（内含可双击的 .app）
set -euo pipefail

cd "$(dirname "$0")"

VERSION="${VERSION:-1.4.0}"
ROOT="$(pwd)"
DIST="$ROOT/../dist"
# 本地（macOS 自带 go 版本较旧时用自定义 SDK）与 CI 通用
if [ -d "/Users/zwd/go-sdk/bin" ]; then export PATH="/Users/zwd/go-sdk/bin:$PATH"; fi
export GOCACHE="$HOME/Library/Caches/go-build"
export GOPATH="$HOME/go"

mkdir -p "$DIST" /tmp/qp-build

build_arch() {
  local goarch="$1" swiftarch="$2" label="$3"
  echo "=== 构建 macOS $label ==="

  echo "  · 编译内核 (go/$goarch)"
  GOOS=darwin GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o "/tmp/qp-build/qp-core-$goarch" .

  echo "  · 编译界面 (swift/$swiftarch)"
  swiftc -O -target "$swiftarch-apple-macos11" \
    macos/core.swift macos/main.swift \
    -o "/tmp/qp-build/QuickPigeon-$goarch"

  local app="/tmp/qp-build/QuickPigeon-$label.app"
  rm -rf "$app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "/tmp/qp-build/QuickPigeon-$goarch" "$app/Contents/MacOS/QuickPigeon"
  cp "/tmp/qp-build/qp-core-$goarch" "$app/Contents/Resources/qp-core"
  cp assets/AppIcon.icns "$app/Contents/Resources/" 2>/dev/null || true
  chmod +x "$app/Contents/MacOS/QuickPigeon" "$app/Contents/Resources/qp-core"

  cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key><string>快鸽</string>
    <key>CFBundleDisplayName</key><string>快鸽</string>
    <key>CFBundleIdentifier</key><string>com.quickpigeon.app</string>
    <key>CFBundleVersion</key><string>${VERSION}</string>
    <key>CFBundleShortVersionString</key><string>${VERSION}</string>
    <key>CFBundleExecutable</key><string>QuickPigeon</string>
    <key>CFBundleIconFile</key><string>AppIcon</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>LSMinimumSystemVersion</key><string>11.0</string>
    <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST

  codesign --force --deep -s - "$app" 2>/dev/null || true

  local stage="/tmp/qp-build/stage-$goarch"
  rm -rf "$stage" && mkdir -p "$stage"
  cp -R "$app" "$stage/快鸽.app"
  # 命令行版：同一份内核换个名字，终端里可直接 qp ls / qp send
  cp "/tmp/qp-build/qp-core-$goarch" "$stage/qp"
  chmod +x "$stage/qp"
  cp macos/README-macos.txt "$stage/使用说明.txt" 2>/dev/null || true
  ( cd "$stage" && zip -qry "$DIST/quickpigeon-$VERSION-macos-$label.zip" . )
  echo "  ✓ $DIST/quickpigeon-$VERSION-macos-$label.zip"
}

build_arch arm64 arm64 arm64
build_arch amd64 x86_64 intel

echo
echo "全部完成："
ls -lh "$DIST"/quickpigeon-"$VERSION"-macos-*.zip
