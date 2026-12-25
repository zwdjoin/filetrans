---
name: develop-cloud-environment
description: 初始化、配置、验证和维护 Codex Cloud 开发环境，覆盖受限网络、C/C++/Python/Go/Web/桌面 UI 工具链、Environment Setup、发布快照与跨 Task 恢复。适用于创建或修复 Cloud Environment、工具链持久化、Playwright 浏览器安装及环境诊断。
---

# Codex Cloud Develop Environment

## 目标与原则

建立可复现、可验证、可跨 Cloud Task 恢复的开发环境。优先使用 Codex Cloud Environment 官方设置与受限网络能力；将系统级准备、普通 Task 用户级工具链和项目依赖分层管理。不要把单个 Task 的临时状态误认为 Environment 持久化。

- 先检查已有 Environment 和仓库挂载，优先修复/复用，不重复创建。
- 保留受限网络；只添加经实际下载链路证明必要的域名。
- 不假设普通 Task 是 root。不得通过 sudo、提权或绕过沙箱安装系统包。
- 工具版本必须来自项目锁文件、CI、官方发布元数据或已验证基线；下载归档须校验 SHA256。
- 项目依赖使用项目自己的锁文件，不将项目依赖混入全局工具链。
- 不覆盖系统已有命令；冲突工具安装到独立用户目录并明确 PATH 激活方式。
- 区分配置草稿保存、Environment 准备、发布/保存快照、新 Task 恢复和 Task 内安装。
- 所有状态按证据报告；UNKNOWN 不得写成 PASS。

## 工作流

### 1. 盘点与基线

只读收集：
- Environment 名称、配置/发布版本标识、当前运行状态及可观察的来源版本。
- 已挂载仓库、远端、默认分支、当前 HEAD 和工作区状态。
- OS、架构、CPU、磁盘、当前用户 UID/GID、sudo/root 能力。
- Git、Python、uv/pip、Node/npm/pnpm、Go、C/C++ 编译器、CMake、Ninja。
- 当前代理、网络策略和实际目标连通性。
- 项目 README、CI、锁文件及构建入口。

不得将 Task UID 推断为 Environment Setup runner UID；没有 runner 日志时，执行身份与退出码标记 UNKNOWN。

### 2. 分层安装设计

**Environment Setup 层**
- 仅放置需要在 Environment 准备阶段完成并进入发布快照的系统级依赖、运行库和基础工具。
- 先检查 runner 权限、包管理器和系统目录写权限，再安装。
- 固定版本/来源；记录命令、退出码、实际版本和安装日志。
- 如果 runner 权限不足，停止并说明；不得在普通 Task 中尝试 apt 或提权替代。

**用户级工具链层**
- 对无法通过 Environment Setup 安装或需要避免系统冲突的工具，考虑官方预构建归档或可信 PyPI wheels，安装到独立可写目录。
- 保存 manifest：工具名、版本、平台/架构、来源 URL、SHA256、安装路径、动态库依赖、验证命令。
- 提供幂等安装脚本、激活脚本和只读 doctor。安装与激活分离。
- 不把 /workspace 或 HOME 自动认定为快照持久目录；先通过跨 Task 实验验证。

**项目依赖层**
- Python：按项目声明使用 uv sync --locked 或等效锁定安装。
- Node：按锁文件使用 npm ci / pnpm install --frozen-lockfile。
- Playwright：先安装项目锁定依赖，再调用该项目本地 Playwright CLI 安装匹配浏览器。
- Qt/PySide、Go modules、CMake FetchContent 等按项目工作流单独安装和缓存；不得修改锁文件来绕过网络或版本问题。

### 3. 网络诊断

- 先识别代理环境变量和当前受限网络 preset。
- 对每个真实依赖执行 DNS、代理 CONNECT、TLS、HTTP、重定向逐跳检查。
- 区分代理拒绝、上游 HTTP 错误、DNS 失败、TLS 失败和目标不存在。
- Playwright 浏览器下载必须根据项目锁定版本和官方 dry-run/实际日志确定完整下载链路；不能只放行初始域名而忽略重定向主机。
- 只申请最小必要域名；不建议 unrestricted access。
- Setup runner 与普通 Task 的网络路径分别验证。

### 4. 发布与持久化

- 保存 draft 不等于执行 Setup。
- 准备成功不等于已发布。
- 发布成功不等于当前旧 Task 已切换到新版本。
- 记录 Environment 名称、发布配置 ID/来源版本、Setup Script SHA256、工具链 manifest SHA256。
- 在平台允许时保存/发布准备后的 Environment 快照。
- 新 Task 必须显式选择目标 Environment；旧 Task 的验证不能代替新 Task 验证。
- 两个独立新 Task 只运行激活和 doctor，不运行安装/下载脚本；核对工具文件、版本、SHA256、动态库、PATH 和实际执行。
- 如果平台没有发布或创建 Task 的工具，明确提供用户界面操作步骤，不声称已发布或已启动新 Task。

### 5. Doctor 与验收

按层输出状态，不用一个总状态掩盖细节：

- CORE：Git、Python、Node、C/C++ 编译链、CMake/Ninja、Go，以及目标项目必需工具。
- WEB：项目本地 Playwright 版本、浏览器 revision、浏览器启动 smoke。
- DESKTOP：Qt offscreen；Xvfb 与真实桌面显示单独列为可选/独立能力。
- NETWORK：按依赖链路报告目标、代理状态、重定向和最终结果。
- PERSISTENCE：Environment 发布证据、Task A/Task B 恢复证据。
- PROJECT：只有用户明确要求后，才运行具体项目构建/测试。

工具版本、SHA256 和安装路径必须与 manifest 一致。工具缺失时报告具体缺口，不自动改变版本或网络策略。

## Cloud 多项目与 Worktree

- 一个 Cloud Task/工作目录不等于跨 Task 共享的持久工作区。
- 每个项目登记仓库 URL、默认分支、基线 SHA、工具需求、锁文件和验收入口。
- 每个并行写入任务使用独立分支与 worktree；一个 worktree 同时只允许一个写入执行者。
- 创建/回收前检查脏状态、分支占用、未推送提交、PR 状态和其他 Agent 使用情况。
- 不假设 MAEF Lease/Fencing 已接入 Cloud 宿主；只有实际代码和并发测试证明后才报告已验证。
- 跨 Task 文件共享、缓存共享和 worktree 共享分别验证，不能互相推导。

## 故障处理

按 [故障诊断](references/troubleshooting.md) 分类。环境选择验证失败时，先检查 Environment 登记/发布状态和最小环境对照，不要先删除原环境或重建工具链。保留已验证安装成果及证据。

## 输出要求

每次初始化/维护交付：
1. 当前状态与证据来源；
2. 配置草稿、发布版本和运行实例分别是什么；
3. 安装层级与工具链 manifest；
4. 网络检查与最小白名单；
5. doctor 结果及未覆盖能力；
6. 跨 Task 持久化证据；
7. 未解决风险、用户操作和恢复检查点。

不得声称执行了未实际执行的发布、Task 创建、安装、下载、构建或测试。
