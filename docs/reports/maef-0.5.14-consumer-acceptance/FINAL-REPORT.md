# FileTrans × MAEF 0.5.14 消费项目验收

**检查时间：** 2026-12-25 UTC  
**FileTrans main：** `6271b28740835351fad4f74d7c261e19157ef96b`  
**MAEF 固定提交：** `c475a8140609c6e9ff702f6c23c5c2d344663c1d`  
**总体结论：PARTIAL**

## 1. 结论摘要

MAEF 0.5.14 的 Python CLI 可从固定 MAEF 提交构建、安装并运行。FileTrans main 上的完整 Go 核心测试、静态检查、构建、E2E 及 GitHub main CI 均通过；Issue #1 和 #2 的既有产品增量分别已通过 PR #8、PR #9 集成。两项专项测试在两个独立 FileTrans worktree 中并行重复 50 次也通过。

本轮没有新增产品代码任务：原维护者授权明确只覆盖 Issue #1/#2、最多两个产品 PR；PR #8 和 #9 已合并，授权范围已耗尽。#3–#7 尚无本轮授权，不能据此自行开发。

MAEF 0.5.14 的完整消费验收仍为 **PARTIAL**：宿主发现的 Native Skill 文本与固定提交不一致；MAEF Cloud Skill 未在宿主技能目录中发现；FileTrans 没有 MAEF project lock 或 Progress task ledger；任务 API 使用 SQLite 执行状态，本轮按要求没有触碰该数据库；宿主工具无法创建第二个真实 Codex Session，因此跨 Session 恢复未验证。UNKNOWN 不计为 PASS。

## 2. FileTrans 项目状态恢复

恢复来源为 FileTrans `README.md`、`AGENTS.md`、`docs/需求说明.md`、`docs/设计文档.md`、`docs/待办与已知问题.md`、Git 历史、GitHub Issues/PR/CI，以及 main 中已合入的 P0-2A 最终验收报告。没有把当前对话摘要当作项目权威来源。

| 维度 | 状态 | 恢复结果 |
|---|---|---|
| 项目定位 | PASS | QuickPigeon 局域网设备发现及点对点文件/目录传输。 |
| 产品目标 | PASS | 保持原生界面、无云中转、不覆盖用户文件、未完成文件不作为正式文件。 |
| 技术架构 | PASS | Go 传输核心；各平台原生外壳通过本地 HTTP 接口调用核心；CI 构建多平台包。 |
| 已实现功能 | PASS | #1 核心边界单测已由 PR #8 合并；#2 并发落盘、同目标锁及资源边界由 PR #9 合并。 |
| 未实现需求 | PASS | GitHub #3–#7 仍开放，包含 Linux GUI、队列管理、历史持久化、空目录传输等需求。 |
| 当前 Backlog | PASS | GitHub 当前仍列出 #1–#7 为 OPEN；#1/#2 已合并并有最终验收报告，但 Issue 未关闭。未由关闭状态推断完成。 |
| 当前开发任务 | PARTIAL | 没有 MAEF `.maef/progress.json` 或 active task ledger；现有权威记录表明 #1/#2 已集成，未发现本轮已授权的新任务。 |
| 阻塞事项 | PASS | 新产品范围 #3–#7 缺少明确授权；Task API/Lease 验证需 SQLite；新 Codex Session 创建能力不可用。 |
| 下一步建议 | PASS | 维护者明确授权新的 Issue 集合及写集后再推进；建议先选一项 P1 并定义 PR/Review/CI 范围。 |

## 3. GitHub 与产品任务证据

| 任务 | 需求 | PR 与集成 | 当前验证 |
|---|---|---|---|
| T1 / #1 | 传输核心算法边界单测，保护不覆盖和 partial-file 不变式。 | PR #8 head `754277987df58078e1e16210f4641d6ad49bf2c0`；merge commit `dcd18a23a761050efa7b72b883a17e227985d916`。 | 最新 main 全套 `go test -count=50` PASS；T1 独立 worktree 专项测试重复 50 次 PASS。 |
| T2 / #2 | 同目标并发落盘、失败安全、请求/资源上限及旧 multipart 兼容。 | PR #9 最终 head `1b38e488b3e5bba74321db61dc926ccdad596e65`；merge commit `4ae5eebb7aff1da0fae11c780feec13186ad802d`。 | 最新 main 全套 `go test -count=50` PASS；T2 concurrency/resource 专项测试在独立 worktree 重复 50 次 PASS。 |
| 文档验收 | 记录批次交付边界和验收结果。 | PR #10 合入，merge commit/current main `6271b28740835351fad4f74d7c261e19157ef96b`。 | 当前 main build workflow run `51605946685` terminal SUCCESS。 |

PR #8、#9 均已关闭且 merged；当前没有开放 PR。PR #10 是验收文档 PR。Issue #1/#2 目前仍 OPEN；本轮没有关闭 Issue、创建新 PR、推送分支、合并或发布。

GitHub 当前 main run `51605946685` 绑定 SHA `6271b28740835351fad4f74d7c261e19157ef96b`：9 个构建/测试 Job 全部 SUCCESS；Release Job SKIPPED（符合非发布事件条件）。详情见 [`github-state.json`](github-state.json)。

历史最终报告将 #1/#2 独立 Review 记为 PASS。但 GitHub PR reviews API 对 #8/#9 返回空列表；可见的 traceability 评论由仓库所有者 `zwdjoin` 发布，评论转述了独立 reviewer 的结论。故历史技术评审有项目记录，但无法仅由 GitHub API 独立核验 Reviewer 身份；不把它当成正式 GitHub APPROVE。

## 4. MAEF 0.5.14 固定版本核验

MAEF `origin/main` 已核实为 `c475a8140609c6e9ff702f6c23c5c2d344663c1d`。`pyproject.toml` 与 `maef.__version__` 都是 `0.5.14`。GitHub 最新正式 Release 仍为 `v0.5.2`（指向旧 commit），因此本轮没有混用 Release 资产；从固定 commit 构建并审计 wheel/ZIP。

| 资产/能力 | 状态 | 证据 |
|---|---|---|
| Python 包 | PASS | `maef-core 0.5.14` 安装并执行于 `/workspace/filetrans-maef-0.5.14-venv`；`maef --version` 输出 `maef 0.5.14`。Python 3.12.14。 |
| Native Skill 包 | PASS（发行副本） | 精确安装于 `.../share/maef/skills/maef-native-development`；18 个文件的 file set 和 SHA-256 与 c475 源一致。 |
| Cloud Skill 包 | PASS（发行副本） | 精确安装于 `.../share/maef/skills/develop-cloud-environment`；6 个文件与 c475 源一致。 |
| Wheel/ZIP 来源 | PASS | 构建 provenance 和审计均指向 c475；Wheel 与 Plugin/Native Skill/Cloud Skill ZIP 审计无问题。 |
| Host Native Skill 发现 | PARTIAL | 当前 Skill registry 提供 `maef:maef-native-development`，可通过 `skills.read` 读取。Host 没有给出版本元数据。 |
| Host Native Skill 与 0.5.14 一致 | FAIL | Host 返回文本 2,151 字符；固定提交 Native Skill 为 2,603 字符，启动/激活契约处开始不一致。Host 内容版本 UNKNOWN，不能声称加载的是 MAEF 0.5.14。 |
| MAEF Cloud Skill 宿主发现 | UNKNOWN / 未发现 | 当前可用 Skill 列表没有 `develop-cloud-environment`；平台的 `cloud-environment-runtime` 是不同技能，不能冒充 MAEF Cloud Skill。 |
| Host 会话实际加载版本 | UNKNOWN | 工具返回的 Native Skill 内容已读入本次上下文，但其版本不明且与 c475 不一致；隔离 venv 中的 0.5.14 副本不等于宿主已加载该副本。 |

当前宿主未暴露显式替换/激活本地 0.5.14 Skill 副本的接口；Plugin Directory 对 `maef` 的只读搜索返回 0 个可安装项。本轮只安装到隔离 venv，没有修改 Codex 全局配置、项目 `AGENTS.md` 或产品代码。固定版本包及独立审计 JSON 位于本报告目录 `maef-assets/`。

资产 SHA-256：

- Wheel：`ee0db9943e15b71d47b9e2e4410ac0092b0acbb5a16b489e030fe9028eb7cb32`
- Plugin ZIP：`d38e91a6ceb9b2354d86782c86ffca3520f47e5e4bc293b75ce943d1ca0b9027`
- Native Skill ZIP：`23eed988ac1c6bd61049f77c4929ecffe06afed0a7eba6df413da3b512f5b6c6`
- Cloud Skill ZIP：`72ff0ac4652a1ca7c113233b3254575f8dafc8666aee7a0632ae52a6f956bc7f`
- Provenance：`9c0fc24c1e6620050b3b0f1e580f90bab527b9353e7e79b4acfc2790289bec48`

## 5. MAEF Git/JSON 恢复与 SQLite 边界

MAEF 0.5.14 CLI 的 `doctor` 与 `progress recover --remote --summary` 在 FileTrans latest-main worktree 上运行成功。恢复结果为 `RECOVERY_INFO_ONLY`：识别当前 SHA、远端 main 和工作树；返回无 `.maef/progress.json`（`NOT_INITIALIZED`）、无 task ledger、无 active task、无 execution candidate；正式接受状态保持 `UNKNOWN_NOT_INFERRED`。指定历史验收资料后 `historical_evidence=PARTIAL`，仍没有自动恢复为结构化任务。原始恢复结果在 `logs/maef-progress-recover-with-history.json`。

这证明 MAEF 0.5.14 的项目恢复诊断可在不初始化数据库的情况下读取 Git/JSON 与历史文档；它没有证明本项目已配置 MAEF Progress，也没有从 Markdown 自动重建 Task State。

版本源码明确规定 `src/maef/tasks.py:187` 的 SQLite Task Engine 是执行状态权威，`src/maef/storage.py:42-51` 将本地数据库路径设为 `.maef/runtime/state.sqlite3` 并连接 SQLite。Progress 恢复路径在 `src/maef/progress.py:2722-2727` 读取 `.maef/progress.json`。因此：

- Git/JSON Progress 恢复：本轮已运行，不依赖 SQLite 文件。
- Task create/lease/start/verify/finish、revision、lease/fencing 与 outbox：未运行；不能用 JSON Progress 结果替代。按用户约束，没有创建、迁移、读取或删除 SQLite 文件，也没有增加数据库依赖。
- 任务级并发、过期 Lease、恢复中的任务保护和 outbox 事件处理：UNKNOWN。

## 6. FileTrans 回归验证

所有测试绑定精确 FileTrans main `6271b28740835351fad4f74d7c261e19157ef96b`，使用项目既有 Go SDK Go 1.22.12。原始日志及实际 exit code 位于 `logs/`。

| 命令 | 结果 |
|---|---|
| `CGO_ENABLED=0 go test -count=50 ./...` | PASS，exit 0，`quickpigeon` package 通过。 |
| `CGO_ENABLED=0 go vet ./...` | PASS，exit 0。 |
| `CGO_ENABLED=0 go build -o <temporary> ./...` | PASS，exit 0。 |
| `./tests/kernel-e2e.sh <temporary>` | PASS，exit 0；目录结构、断点续传、完整文件跳过、重名、路径穿越和 multipart 兼容均通过。 |
| T1 路径/目标/保存边界专项，`-count=50` | PASS，独立 worktree，exit 0。 |
| T2 同目标并发/别名/重复 final/资源限制专项，`-count=50` | PASS，独立 worktree，exit 0。 |

GitHub current-main workflow run `51605946685` 的 9 个构建/测试 Job 通过。没有在 Linux 上声称原生 GUI race detector 通过；本轮未执行原生 CGO race 检查。

## 7. Worktree、多任务和连续性

- 原有 `/workspace/filetrans` 保持在 `work` 分支及旧 HEAD `654b8ed77b84baf5ef90e183f590d0ddcc5e0911`，相对最新 main 落后 9 个提交；原有未跟踪 `docs/reports/maef-p0-2a/` 资料完整保留，没有覆盖或切换。
- 现有 `/workspace/filetrans-p0-2a` 历史任务 worktree 保持干净，位于 T2 原分支历史提交 `1b38e488b3e5bba74321db61dc926ccdad596e65`。
- 本轮另建 latest-main detached worktree，以及 T1/T2 两个独立 detached 验收 worktree。T1/T2 50 次专项测试由同一批并发调用启动，记录显示起始时间相差约 5 ms；两个 worktree 测试后均干净。原始命令/时间/退出码在 `logs/t1-parallel-metadata.json` 与 `logs/t2-parallel-metadata.json`。未修改或提交产品文件。
- 这仅验证独立 worktree 上的并行回归测试互不改写；未模拟两个 Agent 同时写同一 worktree，也未验证 MAEF Task API/Lease 提交互斥。
- PR #8/#9 的产品提交和 PR 已分别集成，但当前没有在独立工作树中并行修改/提交两个新授权产品任务。授权范围不允许再开 #3–#7。

跨 Session 验收未执行。当前工具没有创建一个全新 Codex Session 的接口；新 Session ID、宿主唤醒/调度和 Token 用量均不可观测。没有用 sub-agent 或当前会话自述伪装成第二个 Codex Session。

## 8. 问题分类与剩余风险

| 分类 | 观察 | 影响 |
|---|---|---|
| MAEF / 分发 | 宿主 Native Skill 与固定 0.5.14 文件不一致；Cloud Skill 未发现。 | 不能把真实宿主 Skill 使用判为完整通过。 |
| MAEF / 项目状态 | Progress JSON ledger 未初始化；Task API 使用 SQLite state。 | 可恢复 Git/文档线索，不能恢复当前结构化 task/lease。SQLite 事项留待既定专项。 |
| FileTrans | 本轮验证未发现新增 Go Core/E2E 回归；#3–#7 是仍开放需求。 | 不表示 #3–#7 已实现或获授权。 |
| Codex 宿主 | 没有新 Session 创建 API；Token 和 Session ID 不可见。 | 跨 Session 与宿主自动调度能力 UNKNOWN。 |
| 验证证据 | 历史 Review 由 PR 作者的评论转述；GitHub formal review API 为空。 | 独立 reviewer 的身份/隔离无法从 GitHub API 独立复核。 |
| 授权 | P0-2A 只覆盖 #1/#2 与两个产品 PR，均已使用；#3–#7 无本轮明确授权。 | 后续产品开发必须先由维护者明确范围。 |

## 9. 验收矩阵

| 能力 | 结果 |
|---|---|
| FileTrans 项目状态从 README/需求/设计/GitHub 恢复 | PASS |
| MAEF CLI 0.5.14 从固定 commit 安装并执行 | PASS |
| Native/Cloud Skill 固定提交资产打包与载荷校验 | PASS |
| 宿主实际使用 Native Skill 0.5.14 | FAIL/UNKNOWN（Host 内容 mismatch） |
| 宿主发现并加载 MAEF Cloud Skill 0.5.14 | UNKNOWN（目录未列出该 Skill） |
| Git + JSON 项目恢复诊断 | PARTIAL（返回 Git/文档信息；无 ledger/task 恢复） |
| #1/#2 产品任务 mainline 回归验证 | PASS |
| 当前 main GitHub CI | PASS |
| PR 历史独立 Review 身份可审计 | PARTIAL |
| 两个独立 worktree 上并行测试隔离 | PASS（仅只读测试） |
| 两个 Agent 并发写入与 lease fencing | UNKNOWN（SQLite Task API 未触碰） |
| 跨 Codex Session 无提示恢复 | UNKNOWN（无法创建/观察新 Session） |
| 连续执行多个新授权产品任务 | NOT RUN（没有剩余已授权任务） |

**总体结果：PARTIAL。** MAEF 0.5.14 已能在该 Cloud 环境中安装并运行 CLI，且 FileTrans 两项已集成的真实产品工作在当前 main 上通过核心测试和 CI。但消费项目未配置 MAEF task ledger，宿主 Skill 版本对齐未证明，SQLite-backed task API 与跨 Session 恢复没有验证；因此不能证明 MAEF 0.5.14 已可靠支撑跨会话、多写入者的连续研发闭环。

## 10. 下一步所需决策

原授权中没有可继续实施的产品 Issue。要继续真实产品开发，需维护者明确新的 Issue 集合/优先级及允许写入路径、PR/合并边界。要验证 SQLite Task API，需等既定 SQLite 专项授权和边界明确；本报告不执行该专项。要验证跨 Session，需提供或启用可观察的新 Codex Session 创建/恢复入口。要让宿主使用 0.5.14 Skills，需通过宿主正式分发/激活机制更新 Native Skill 并注册 Cloud Skill，再从宿主获取版本/加载证据。

本轮无用户中途提示；初始指令是唯一用户输入。Token 消耗与 Codex Session ID：UNKNOWN。

## 独立报告评审

另一执行任务 `/root/review_pr9_final` 对本报告和引用的日志、GitHub 元数据、MAEF 资产审计及 SHA256SUMS 做了只读复核，结果 PASS，无剩余严重性发现。该 Reviewer 确认 SHA256SUMS 中所有条目均可验证。该评审是报告技术复核，不是第二个 Codex Session，也不是 GitHub 正式审批。

## 证据索引

- `github-state.json`：实时 PR merge、Issue、review endpoint 和 main CI 元数据。
- `run-metadata.json`：命令与退出码。
- `logs/worktree-evidence.txt`、`logs/host-skill-observation.json`、`logs/maef-releases.json`：worktree/并行测试、Host Skill 状态和正式 Release 清单。
- `logs/`：Go 测试/构建/E2E 与 MAEF CLI 恢复结果。
- `maef-assets/`：由 c475 固定 commit 构建的 Wheel、Plugin/Skill ZIP、provenance 和同步/分发审计。
- `SHA256SUMS`：本报告目录下的完整文件摘要（不包含 SHA 文件本身）。
