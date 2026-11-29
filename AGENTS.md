# AGENTS.md

给 AI 编码助手（Codex / Claude Code / Cursor 等）的项目须知。**动代码前请完整读一遍**，否则很容易违反下面几条硬约束。

## 项目是什么

「快鸽 QuickPigeon」：局域网文件快传工具。只做两件事——**自动发现同网段设备**、**点对点互传文件与文件夹**。

结构：一个 Go 内核（发现 + 传输，所有平台共用）+ 各平台原生界面外壳（只调内核的本地 HTTP 接口）。

## 可以立刻上手的三个文件

| 文件 | 作用 |
| --- | --- |
| [docs/需求说明.md](docs/需求说明.md) | 要什么、**不要什么**、验收标准。改功能前必读 |
| [docs/设计文档.md](docs/设计文档.md) | 架构、协议字段、落盘算法、决策记录 |
| [docs/开发与调试指南.md](docs/开发与调试指南.md) | 构建、测试命令、**踩坑清单** |

## 硬约束（违反即视为改错）

1. **不要引入 WebView / 内嵌浏览器 / 网页界面**。界面必须是平台原生窗口（macOS AppKit、Windows WinForms/原生控件、Linux 原生 GUI 库或命令行）。这条是用户明确否决过的。
2. **不要引入第三方运行时依赖**。Go 侧只用标准库；Windows 只用系统自带 .NET Framework；macOS 只用系统自带框架。不要加 npm/Electron/Flutter/Tauri。
3. **保持单文件交付**：每个平台对外只有一个可执行文件或应用包（内核二进制内嵌为资源）。
4. **绝不覆盖用户文件**：同名冲突只能改名为 `名字 (1).ext`。
5. **正式文件名一旦出现，内容必须完整**：未收满的数据只能存在 `*.qpdownloading` 里。
6. **保持向后兼容**：`/api/upload` 的 multipart 分支不能删，老版本 Windows 客户端依赖它；`/api/offer` 的 `name` 字段在没有 `path` 时仍要能用。

## 改动落点速查

| 要改什么 | 改这里 |
| --- | --- |
| 发现逻辑、心跳、离线上限 | `quickpigeon/discovery.go` |
| 协商、落点计算、路径净化、重名 | `quickpigeon/transfer.go`（`sanitizeRelPath` / `resolveTarget` / `uniquePathRel`） |
| 上传落盘、分块、断点 | `quickpigeon/transfer_upload.go`（`saveStream`） |
| HTTP 路由、单实例、启动参数 | `quickpigeon/main.go` |
| 命令行子命令（ls/send/files/dir/serve） | `quickpigeon/cli.go` |
| macOS 界面 | `quickpigeon/macos/main.swift`；内核通信层 `quickpigeon/macos/core.swift` |
| Windows 界面 | `quickpigeon/windows/Program.cs`（单文件 C#，含内核通信 `Core` 与自检） |
| Linux 界面 | `quickpigeon/gui_linux.go`（cgo 内联 X11/Xft，`//go:build linux && cgo`）；入口与 flock 单实例锁 `gui_entry_linux.go`；无界面构建的兜底 `gui_stub.go` |
| 配置文件、代理、默认值 | `quickpigeon/config.go`（`DefaultConfig` / `LoadConfig` / `normalize` / `proxyFunc`） |
| 配置读写接口 | `quickpigeon/main.go` 的 `handleConfig` / `configView` / `mergeConfig` |
| 打包脚本 | `quickpigeon/build-macos.sh`、`build-linux.sh`（后者按有无 Xft 开发库决定是否出界面包） |
| 端到端测试 | `quickpigeon/tests/kernel-e2e.sh` |

注意 `main()` 里的 `wantsGUI()`：显式 `-gui`，或「有 `DISPLAY`/`WAYLAND_DISPLAY` + 无任何参数 + `guiAvailable()`」才进界面，其余走命令行。新增入口或子命令时别把这条分流弄丢——曾经因为漏了它，打包出来的 `快鸽` 双击后只起内核、窗口永不出现。

## 改完必须验证

```bash
cd quickpigeon
CGO_ENABLED=0 go vet ./... && go build -o /tmp/qp-core-test .   # 纯内核回归只测逻辑，走 gui_stub
./tests/kernel-e2e.sh /tmp/qp-core-test      # 必须全绿
```

改了 Linux 界面的，必须在 Linux 上编（cgo 不能交叉编译，需 `libx11-dev libxft-dev libfontconfig1-dev libxrender-dev pkg-config`）：

```bash
cd quickpigeon
CGO_ENABLED=1 go build -o /tmp/qpg/快鸽 .
cp /tmp/qpg/快鸽 /tmp/qpg/qp-core     # 界面只从自己所在目录拉起内核，两个文件必须同目录
cd /tmp/qpg && DISPLAY=:99 ./快鸽 &   # 无 X 时会提示无法连接显示，此时改用 ./qp
DISPLAY=:99 import -window root /tmp/qpg/shot.png
QP_UI_CHECK=1 DISPLAY=:99 ./快鸽        # 启动后自动打开只读设置面板，用于截图核对
```

**改完界面一定用发布包验证一次**，不要只验证手编的二进制：`gh release download <tag> -p "*linux-amd64-gui.tar.gz"` 解包后从解包目录直接跑。

改了 macOS 界面的，还要跑程序内自检：

```bash
swiftc -O -target arm64-apple-macos11 -o /tmp/QP main.swift core.swift   # 在 macos/ 下
# 起一个接收端内核后：
QP_UI_CHECK=2 /tmp/QP     # 验证设备行可点击/可选中
QP_UI_CHECK=3 /tmp/QP     # 验证目录发送端到端
QP_UI_CHECK=6 /tmp/QP     # 打开设置窗口（截图核对布局）
QP_UI_CHECK=7 /tmp/QP     # 填一份设置并保存，回读配置文件核对落盘
```

改了 Windows 界面的，在 Windows 上用 `csc` 编译后用环境变量自检（无需人工点击）：

```powershell
$env:QP_UI_CHECK="2"; $env:QP_CHECK_SRC="C:\path\to\dir"; $env:QP_CHECK_OUT="C:\path\to\out.txt"
.\快鸽.exe                                  # 检查待发送队列的相对路径

$env:QP_UI_CHECK="3"; $env:QP_CHECK_TARGET="127.0.0.1:8901"   # 发目录 + 续传端到端
.\快鸽.exe

$env:QP_UI_CHECK="5"; $env:QP_CHECK_OUT="C:\path\to\settings.txt"   # 打开设置窗口并停住 20 秒
.\快鸽.exe                                  # 期间用截屏核对布局，控件树写在 out 里
```

细节与前置清理步骤见 [开发与调试指南](docs/开发与调试指南.md)。

## 最容易踩的七个坑

1. **macOS 设备行点不中**：两个原因叠加。① 行内的 `NSTextField` 会截获鼠标事件，`PeerRow.hitTest` 必须返回 `self`；② `NSScrollView` 的 `documentView` 必须有高度约束（`height >= clipView.height` + `bottom == 内容底部`），否则它是 0 高度：行照样画出来（AppKit 不裁剪子视图），但点击落在边界外被丢弃。改完用 `QP_UI_CHECK=2`（真实 NSEvent 分发）和 `=5`（CGEvent 真实系统点击）验证，别只调 `onClick()`。
2. **发目录丢层级**：macOS 的 `/tmp` 是 `/private/tmp` 的软链，算相对路径要同时匹配 `parent` 与 `resolvingSymlinksInPath()` 的结果。
3. **断点续传变成"假完整"**：服务端 `saveStream` 必须做 `start+n == Expected` 校验，且 `chunked && !final` 时提前返回、不改名。
4. **`CGO_ENABLED=0` 与界面**：`gui_linux.go` 只在 `linux && cgo` 下参与编译，其余情况走 `gui_stub.go`。任何判定"要不要进界面"的代码都必须先问 `guiAvailable()`，否则无界面构建在有 `DISPLAY` 的机器上一启动就报错退出——服务器上跑 `qp` 不该被挡住。
5. **Windows 自绘文字发虚**：不要 `g.ScaleTransform` 连文字一起放大，字号已按 DPI 乘过。用 `T.Txt()`：`g.Save()` → `ResetTransform()` → 把 rect 乘 `S` 并 `Math.Round` 到整数像素 → `DrawString` → `Restore`。
6. **`DefaultConfig()` 里两个 `*bool` 不能共用一个变量取址**：`encoding/json` 解码指针字段时直接写指针指向的值，不是新分配。曾经 `AutoDiscover` 和 `Proxy.BypassLAN` 指向同一个 `t`，配置文件里写 `"auto_discover": false` 会连带把 `bypass_lan` 变成 `false`。每个指针字段要独立取址，`normalize()` 里同理。
7. **Linux 界面拉起内核不要传 `-port`**：`launchCore` 曾写死 `-port 8190`，而命令行参数优先级高于配置文件，结果图形版永远不听 `quickpigeon.json` 里的端口。只在必须隔离实例时传 `-instance`，端口交给内核（占用时它会自己往后找）。

## 提交约定

- 提交信息用 `feat: / fix: / docs: / chore:` 前缀，一句话说清"改了什么、为什么"。
- 版本号两处同步：`quickpigeon/main.go` 的 `const Version` 与 `build-*.sh` 的 `VERSION`。
- 不要提交 `dist/`（已在 `.gitignore`）。

## 当前状态

v1.4.0：加了**配置文件与设置页**。内核侧 `quickpigeon.json`（程序目录优先，不可写时回落用户配置目录；不存在就用默认值、只在保存时写盘），可配 机器名称 / 监听端口 / 接收目录 / 自动接收 / 确认超时 / 自动发现开关 / 组播地址 / 网络代理 / 已保存设备；`/api/config` 同时提供读写。macOS 与 Windows 都有齿轮按钮打开设置窗口（可编辑并落盘）；Linux 图形版顶栏也有齿轮，但面板是只读展示 + 「打开配置文件」（cgo 手绘界面没有文本输入控件，改值只能编辑 JSON 后重启）。代理三态 none/system/custom，局域网地址始终直连，设备发现走 UDP 组播不受代理影响。

v1.3.0：三端（Linux 首次提供原生窗口）与三端命令行均已实测，产物由 CI 自动构建。加了「接收前先选保存目录」、发送端按顶层目录折叠成一行、Linux 原生界面，并修掉「界面入口没接上导致双击无窗口」和 Windows 弹窗叠加。

待办见 [docs/待办与已知问题.md](docs/待办与已知问题.md)。
