# 快鸽 QuickPigeon

[![build](https://github.com/zwdjoin/filetrans/actions/workflows/build.yml/badge.svg)](https://github.com/zwdjoin/filetrans/actions/workflows/build.yml)

局域网文件快传工具，只做两件事：**自动发现同网段设备**、**点对点互传文件和文件夹**。

不经过服务器、不需要账号、不联网也能用。每个平台的产物都是**单个可执行文件或应用包**，**原生界面**，**零外部运行时依赖**。

```
两台电脑各自打开快鸽 → 左边自动出现对方 → 拖入文件/文件夹 → 发送 → 对方接收
```

## 平台与产物

| 平台 | 界面 | 产物 | 状态 |
| --- | --- | --- | --- |
| macOS 11+ | Swift + AppKit（原生窗口） | `快鸽.app`（arm64 / intel） | ✅ 已实现、已实测 |
| Windows 10/11 x64 | C# + .NET Framework WinForms（原生窗口） | `快鸽.exe` 单文件（内嵌内核） | ✅ 已实现、已实测（目录与续传已适配 v1.2.x） |
| Linux  | Go/cgo + X11/Xft 原生窗口；同时提供 CLI（`qp`） | 单文件 GUI/CLI 包（amd64；内核支持 amd64 / arm64） | ✅ 已实现；GUI 依赖系统 X11/Xft |

三个平台的产物都在 CI 上自动构建，打 tag 时自动发布到 Release。

## 功能

- **自动发现**：UDP 组播，1~2 秒出现在设备列表，无需配置 IP；组播被屏蔽时可手动填 `IP:端口`。
- **双向互传**：任一方都能主动发送，也能接收对方的推送。
- **目录结构保留**：拖入整个文件夹，接收端按相同层级重建（`相册/2024/春天.jpg`）。
- **断点续传**：中断后重发同一批文件，从已收字节处继续；未收满的文件不会落定为正式文件。
- **重名保护**：同名但大小不同自动改名为 `名字 (1)`，不覆盖。
- **流式分块**：4MB 分块直传，不读满内存、不产生中转临时文件。

实测：千兆内网 200MB / 0.71 秒（约 283MB/s）。

## 仓库结构

```
.
├── quickpigeon/             核心工程
│   ├── main.go              内核入口、HTTP 路由、单实例
│   ├── discovery.go         设备发现（UDP 组播）
│   ├── transfer.go          协商、落点计算、目录与断点算法
│   ├── transfer_upload.go   上传落盘（multipart / 原始流 / 分块）
│   ├── cli.go               命令行子命令（ls / send / files）
│   ├── macos/               macOS 界面：Swift + AppKit
│   ├── windows/             Windows 界面：C# WinForms（单文件 Program.cs）
│   ├── linux/               Linux 命令行版使用说明
│   ├── assets/              图标
│   └── web/                 旧版 Web 界面（历史遗留，勿再使用）
├── docs/                    需求、设计、开发指南
├── dist/                    构建产物（不入库）
└── .github/workflows/       自动构建流水线
```

## 快速上手

macOS：下载 zip → 解压得到 `快鸽.app` → 拖进「应用程序」→ 双击运行（首次需在「隐私与安全性」里允许）。

Linux：

```bash
tar -xzf quickpigeon-*-linux-amd64.tar.gz && cd quickpigeon-*-linux-amd64
chmod +x qp-core
./qp-core ls                     # 看局域网里有谁
./qp-core send 客厅电脑 ./相册     # 发文件或整个目录
./qp-core serve --dir ~/收件箱     # 常驻收件
```

## 构建

需要 Go 1.21+；macOS 版另需 Xcode 命令行工具（`swiftc`）。

```bash
cd quickpigeon
./build-macos.sh     # → dist/quickpigeon-<ver>-macos-{arm64,intel}.zip
./build-linux.sh     # → dist/quickpigeon-<ver>-linux-{amd64,arm64}.tar.gz
```

推送 tag（如 `v1.2.1`）会自动触发 GitHub Actions 构建并发布 Release。

## 文档

- [docs/项目愿景与路线图.md](docs/项目愿景与路线图.md) — 产品愿景、目标、总体架构、需求优先级与版本路线图
- [docs/需求说明.md](docs/需求说明.md) — 要做什么、不要做什么、验收标准
- [docs/设计文档.md](docs/设计文档.md) — 架构、协议、落盘算法、关键决策
- [docs/开发与调试指南.md](docs/开发与调试指南.md) — 怎么改、怎么测、有哪些坑
- [docs/待办与已知问题.md](docs/待办与已知问题.md) — 未完成项与后续方向
- [AGENTS.md](AGENTS.md) — 给 AI 编码助手的入口须知

## 技术底座

- 内核：Go，负责发现与传输，逻辑只写一次，六种平台/架构交叉编译。
- 外壳：各平台用系统原生界面框架重写，只画界面并调用内核的本地 HTTP 接口。
- 打包：外壳把内核可执行文件内嵌为资源，运行时释放，因此对外只有一个文件。

> 本项目**明确不使用** WebView / 浏览器内核承载界面。详见需求说明中的「否决项」。
