# 快鸽 QuickPigeon

局域网文件快传工具，只做两件事：**自动发现同网段设备**、**点对点互传文件**。

每个平台都是**单文件/单应用包**、**原生界面**、**零外部依赖**：不装运行时、不装浏览器内核、不需要服务器或账号。

## 架构

```
┌─────────────────────────┐        HTTP (127.0.0.1)        ┌──────────────────┐
│   平台原生界面外壳        │  ──────────────────────────▶  │   Go 内核进程     │
│  macOS: Swift + AppKit   │                                │  发现 + 传输      │
│  Windows: C# + WinForms  │  ◀──────────────────────────  │  （各平台同一份）  │
└─────────────────────────┘        轮询 / 事件               └──────────────────┘
```

- **内核**：Go 编写，负责 UDP 组播发现与 TCP 文件传输，逻辑只写一次，所有平台共用同一份源码交叉编译。
- **外壳**：各平台用**系统原生界面框架**重写（不是网页、不是 WebView 套壳），只负责画界面并调用内核的本地 HTTP 接口。
- **打包**：外壳把内核可执行文件内嵌成资源，运行时释放到用户目录，因此对外只有一个文件。

## 特性

- **自动发现**：同局域网内的设备 1~2 秒内出现在左侧列表，无需配置 IP。
- **双向互传**：任何一方都可主动发送，也可接收对方的推送。
- **接收确认**：默认由接收方确认，可切换为自动接收。
- **目录与多文件**：支持拖拽多个文件或整个文件夹，接收端按相对路径原样重建目录树。
- **断点续传**：传输中断后重发同一批文件，自动从已收字节处继续；未收满的文件保留为 `.qpdownloading`，收满才落定，不会留下残缺文件。
- **重名保护**：同名但大小不同的文件自动加 `(1)`、`(2)` 后缀，不覆盖已有文件。
- **手动兜底**：组播被网络策略屏蔽时，可用「手动添加设备」输入 `IP:端口` 直连。
- **流式分块**：大文件按 4MB 分块直传，不读满内存、不生成中转临时文件，进度实时显示。

## 平台支持

| 平台 | 界面框架 | 产物 |
| --- | --- | --- |
| macOS 11+ | Swift + AppKit | `快鸽.app`（arm64 / intel 两份） |
| Windows 10/11 x64 | C# + .NET Framework WinForms | `快鸽.exe` 单文件 |
| Linux | 命令行 / X11 原生窗口 | `qp-core` 单文件（amd64 / arm64） |

## 配置文件

设置不用改代码：程序启动时从**自己所在目录**读 `quickpigeon.json`，读不到就用内置默认值。

| 优先级 | 位置 |
| --- | --- |
| 1 | 命令行参数 `-name` / `-port` / `-dir` / `-auto-accept` |
| 2 | `-config <路径>` 指定的文件 |
| 3 | 程序所在目录下的 `quickpigeon.json` |
| 4 | 用户配置目录（程序目录不可写时）：Windows `%APPDATA%\QuickPigeon`、macOS `~/Library/Application Support/QuickPigeon`、Linux `~/.config/QuickPigeon` |
| 5 | 内置默认值 |

文件不存在时**不会自动生成**，只有点了「设置 → 保存」才写盘；只在启动时读一次，改完需重启。

```json
{
  "name": "客厅的机器",
  "port": 8778,
  "save_dir": "/Users/me/Downloads/QuickPigeon",
  "auto_accept": false,
  "ask_timeout": 120,
  "auto_discover": true,
  "multicast_addr": "239.255.77.77:8777",
  "proxy": { "mode": "system", "url": "", "bypass_lan": true },
  "saved_peers": [{ "name": "书房电脑", "ip": "192.168.1.50", "os": "windows" }]
}
```

- `proxy.mode`：`none`（直连）/ `system`（跟随系统代理）/ `custom`（用 `proxy.url`，支持 `http`、`https`、`socks5`、`socks5h`，可省略协议）。
- `bypass_lan` 默认 `true`：回环、私网地址、链路本地地址、无点主机名、`.local`/`.lan`/`.home` 一律直连。
- **设备发现走 UDP 组播，代理管不到它**；代理只影响发送方向发起的 HTTP 请求。
- 端口改动在下次启动生效；被占用时内核会自动往后找可用端口。

## 构建

### macOS

```bash
export PATH=/Users/zwd/go-sdk/bin:$PATH
cd quickpigeon && ./build-macos.sh
```

产物：`dist/quickpigeon-<版本>-macos-{arm64,intel}.zip`

### Windows

本机只需系统自带的 .NET Framework 4.x 编译器（`C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe`），无需安装 SDK：

```powershell
$csc = "C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$res = "$dir\qp-core.exe" + ",qp-core.exe"
& $csc /nologo /target:winexe /platform:x64 /codepage:65001 /optimize+ `
  /r:System.dll /r:System.Core.dll /r:System.Windows.Forms.dll /r:System.Drawing.dll `
  /r:System.Web.Extensions.dll /r:System.Net.Http.dll /r:System.Net.NetworkInformation.dll `
  "/resource:$res" "/win32icon:$dir\AppIcon.ico" /out:"$dir\快鸽.exe" "$dir\Program.cs"
```

### Linux

```bash
cd quickpigeon && ./build-linux.sh
```

产物：`dist/quickpigeon-<版本>-linux-{amd64,arm64}.tar.gz`（内含 `qp-core` 与使用说明）

### 内核

```bash
GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o qp-core .
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o qp-core.exe .
GOOS=linux  GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o qp-core .
```

## 命令行（Linux / 服务器）

```bash
qp-core ls                    # 列出局域网内在线的设备
qp-core send 客厅电脑 ./相册    # 发送文件或整个目录（可写设备名或 IP:端口）
qp-core files                 # 列出已接收的文件
qp-core dir                   # 显示接收目录
qp-core serve                 # 常驻服务（端口 8778）
```

## 内核命令行参数

| 参数 | 说明 | 默认 |
| --- | --- | --- |
| `-port` | 监听端口，被占用时自动 +1 最多 50 次 | 8778 |
| `-name` | 本机显示名称 | 主机名 |
| `-dir` | 接收文件的保存目录 | `~/Downloads/QuickPigeon` |
| `-auto-accept` | 自动接收，不弹确认 | 关 |
| `-no-open` | 不自动打开浏览器（界面外壳会带这个） | 关 |
| `-parent-pid` | 父进程 PID，父进程退出时自杀 | 无 |
| `-instance` | 单实例信息文件路径 | 平台默认位置 |
| `-config` | 指定配置文件路径 | 程序所在目录的 `quickpigeon.json` |

## 协议

- **发现**：UDP 组播 `239.255.77.77:8777`，每 2 秒一次心跳，22 秒无心跳视为离线。
- **传输**：TCP 上的 HTTP，先发 offer 协商（含每个文件的相对路径、大小），接收方回填已收字节数；随后按块上传，块头带 `X-QP-Rel` / `X-QP-Offset`，接收方追加写入 `.qpdownloading`，收满后改名为正式文件。实测千兆内网约 280 MB/s。
- **兼容**：仍支持旧版 multipart 一次性上传，新旧客户端可混用。

## 目录

```
quickpigeon/
├── main.go / discovery.go                 内核入口、设备发现
├── transfer.go / transfer_upload.go        传输协商与落盘（目录结构、断点续传、分块）
├── cli.go                                  命令行子命令（ls / send / files）
├── macos/                                  macOS 界面（Swift + AppKit）
│   ├── main.swift                          界面
│   ├── core.swift                          内核通信层
│   └── README-macos.txt                    包内使用说明
├── linux/使用说明.txt                       Linux 命令行版说明
├── build-macos.sh                          macOS 一键构建
├── build-linux.sh                          Linux 一键构建
├── assets/                                 图标（icns / ico / png）
└── web/index.html                          旧版 Web 界面（已不再使用）
```
