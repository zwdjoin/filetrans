> Status snapshot captured 2026-12-24 13:41 UTC. It records GitHub state observed at that time; use the live PR page for later changes.

# MAEF × FileTrans P0-2A 批次最终报告

**原批次报告状态（历史记录）：** 两项授权任务的产品代码在各自记录的 head 完成独立 Review 和 CI；当时两项 PR 均开放。以下历史证据保留不变。

**PR #9 集成后续（当前状态）：** PR #8 已于 squash merge 进入 main，merge commit `dcd18a23a761050efa7b72b883a17e227985d916`。PR #9 的 T2/证据提交已重放到当前 main。独立 Review 先后发现 symlink、case-only 和 Unicode 规范等价文件名可绕过字符串锁键。产品提交 `c16a55525be3e1829bc71c4306ad4a441ade0d24` 按实际父目录 `os.SameFile` 共享锁，保留大小写折叠回退并覆盖三类回归。本地验证通过，原生 CGO Race 因 Cloud 缺少开发库 BLOCKED。最后一次已推送 Head `daf6716bb90aa7f7b536da24622efaecf5d079f9` 的 GitHub Actions run `51592986633` 为 SUCCESS（9 项构建/测试成功，Release 跳过）。产品 Review 在 c16 PASS；Reviewer 对 daf 的复查只指出报告仍写“推送待完成”，此提交更正该状态。此报告提交需再推送并对新 Head 重验 CI/Review。详见 `PR9-MAIN-ALIGNMENT-AND-VALIDATION.md`。

## 1. 授权与实验边界

- 授权来源：维护者在当前 Codex 对话中明确批准 FileTrans Issue #1、#2 的批次级持续研发；不是 GitHub Issue 评论或外部审批。未伪造外部授权。
- 允许范围：仅 #1、#2，最多两个产品 PR；允许实现、测试、普通修复、提交、推送、PR、Review/CI 反馈修复和进度记录。
- MAEF Skill/Runtime：按授权使用 0.5.2；未升级、未改 Runtime。Skill 宿主激活状态 UNKNOWN。
- 独立 worktree：`/workspace/filetrans-p0-2a`。
- 初始 `origin/main`：`91f34627668a3cc858fc755559b008021f8d48d6`。本次重新 fetch 后仍为该 SHA；T1/T2 均未写入 main。
- PR 配额：PR #8、#9，共 2/2。没有启动 #3–#7。

## 2. T1 — Issue #1：Go 传输核心单元测试

- **需求与授权：** GitHub Issue #1，测试路径净化、目标选择、同名处理、续传边界及 `saveStream` 完整/中断/分块 final 行为；批次授权明确包括 #1。
- **实施：** 在 `quickpigeon/` 增加纯本地 Go 单测，保护“不覆盖既有正式文件”和“未完整数据不成为正式文件”；现有核心 CI job 增加 `go test ./...`。没有改生产实现。
- **实现提交 / 精确 head：** `754277987df58078e1e16210f4641d6ad49bf2c0`。
- **PR：** [#8 — test: add transfer core boundary coverage](https://github.com/zwdjoin/filetrans/pull/8)，base 为 `main`，目前 OPEN、未合并。
- **本地验证：** 50 次 core unit test、vet、CGO-disabled build、kernel E2E 和 core race overlay 均通过。标准 CGO race 构建因 Cloud 缺少 xft/x11/fontconfig/xrender 开发包而不可运行；没有安装系统依赖。原始日志在本目录 `t1-*` 文件。
- **独立 Review：** PASS，精确绑定 head `754277987df58078e1e16210f4641d6ad49bf2c0`；结论由独立 reviewer agent 完成，PR #8 评论中有记录。它不是受保护分支账户审批。
- **GitHub CI：** run `51472483008`，head `754277987df58078e1e16210f4641d6ad49bf2c0`。第一次运行因 GitHub hosted macOS runner 未被调度而失败，相关 job 未执行任何步骤。官方 rerun 后终态成功：9 个构建/测试检查 PASS，Release 检查按 PR 事件 SKIPPED。根因是 runner 容量/调度，不是代码问题。

## 3. T2 — Issue #2：并发传输落盘与资源边界

- **需求与授权：** GitHub Issue #2，same-target 并发、失败落盘安全、资源上限与旧 multipart 兼容；批次授权明确包括 #2。T1 终态 CI 后重新核验 Issue/PR 并进入 T2。
- **实施范围：** `quickpigeon/main.go`、`transfer.go`、`transfer_upload.go`、测试及 E2E。实现目标路径锁、同目标完成请求幂等与 offset 冲突保护、同步/关闭后 final rename、offer 与上传请求/路径/文件数/总大小/并发数/保留记录/请求时长限制、multipart 兼容。PR 说明列出各上限与具体行为。
- **实现过程：** 初始产品提交 `691ac8929219d1f75fa471fdcd3eb948d21be7a8` 后，又提交两项范围内修复：`892ced66e3894d2a2b5755a85911c42dbf22e39f` 在文件系统工作前预留 offer 容量；`73dd57c70bb7b185570c27bc0efcf43863878fc7` 令预留 token 按请求区分，避免并发请求释放彼此预留。没有新增 PR。
- **最终产品 head：** `73dd57c70bb7b185570c27bc0efcf43863878fc7`。
- **PR：** [#9 — fix: harden concurrent upload persistence and limits](https://github.com/zwdjoin/filetrans/pull/9)，base 为 PR #8 的精确 head `754277987df58078e1e16210f4641d6ad49bf2c0`，目前 OPEN、未合并。`73dd57c…` 是最后一个产品代码 head；后续提交只更新报告/证据，不改 `quickpigeon/`。
- **最终 head 本地验证：** `/workspace/.cloud-build-tools/go/bin/go` Go 1.22.12：
  - `CGO_ENABLED=0 go test -count=50 ./...` — PASS，exit 0。
  - `CGO_ENABLED=0 go vet ./...` — PASS，exit 0。
  - `CGO_ENABLED=0 go build -o /tmp/qp-core-p0-2a-t2-head-73dd .` — PASS，exit 0。
  - `./tests/kernel-e2e.sh /tmp/qp-core-p0-2a-t2-head-73dd` — PASS，exit 0。
  - race detector + 临时 GUI overlay — PASS，exit 0；该 overlay 只验证 core，不验证 native GUI。没有 GUI 代码修改。
  - `git diff 754277987df58078e1e16210f4641d6ad49bf2c0..73dd57c70bb7b185570c27bc0efcf43863878fc7 --check` — PASS。
- **独立 Review：** 独立 reviewer 对完整 PR #9 diff 在 head `73dd57c70bb7b185570c27bc0efcf43863878fc7` 给出 PASS、无阻塞发现。评审涵盖写集、request-specific offer reservation、same-target 锁、落盘不变式、资源边界、multipart 与测试。追溯评论：[PR #9 独立评审记录](https://github.com/zwdjoin/filetrans/pull/9#issuecomment-8024023438)。这不是正式 GitHub 账户审批，也不是合并授权。
- **GitHub CI：** run `51492410479`，所有检查绑定产品代码 head `73dd57c70bb7b185570c27bc0efcf43863878fc7`。该 run 终态为 9 个构建/测试检查 PASS、Release 检查 SKIPPED。文档提交会创建新 PR head；新 head 的检查必须以 PR 页面实时状态为准，不能沿用旧 head 的 CI 作为证明。
- **环境调用问题：** 该 Cloud 会话默认 `/usr/bin/go` 仍返回 `Go: Unknown option`；实际 SDK 已在用户目录可用，通过 `source /workspace/.cloud-build-tools/env.sh` 调用，没有更改系统安装。第一次测试/ vet 用错 Go wrapper、第一次 E2E 从错误目录启动、第一次 race overlay 缺 GUI entry shim 的失败证据均保留；更正后的精确 head 命令通过。详见 `t2-head-73dd-validation.md` 和相邻日志。

## 4. 连续执行与指标

| 指标 | 结果 |
|---|---|
| 完成实现、Review、终态 CI 的授权任务 | 2/2（PR gates complete；尚未主线集成） |
| 自动选择任务 | 2：#1、#2 |
| 批次范围内自动批准任务 | 2：依据维护者对 #1/#2 的批次授权，无逐 Issue 批准请求 |
| 用户逐项提示 | 0；没有要求用户为 #1、#2 各自下达提示词 |
| 用户中途干预 | 记录到一次 PR #8 CI 恢复/继续的用户提示；因此不声称整个批次完全无人干预 |
| T1→T2 续轮 | T1 CI 终态成功后继续 T2；当时 T1 CI 因 hosted runner 容量暂停，恢复由用户消息触发 |
| 重复开发 | 0 个等价外部 PR；最终开放 PR 为本批 #8/#9 |
| T2 返工/修复 | 2 个范围内修复提交，均在最终 CI 前完成 |
| 最终本地测试与 CI | T1/T2 各自在其记录的精确 head 上通过；T2 另有 50 次本地重复测试 |
| 提前成功结案 | 0；本报告区分 PR 门禁完成与主线集成/正式验收 |
| 主 Agent / reviewer | 一个主 Agent负责任务推进；另有独立 reviewer agent 执行审查 |
| Cloud/Codex session id / Token | UNKNOWN / 无法取得 |
| 宿主自动唤醒或调度 | 未观察到，也不声称存在 |

本批有过 CI 容量阻塞并由用户提示恢复，因此不能把整个过程表述成完全连续、无人工触发的一次无缝执行。记录显示主 Agent 在恢复后没有等待逐项任务提示，并按批次授权继续 #2。

## 5. 最终门禁与停止状态

- 两项实现均限制在冻结范围；最终 T2 写集与授权路径相符，Review 与 CI 均针对最终产品 head。
- PR #8 与 PR #9 都保持 OPEN、未合并；GitHub Issue #1/#2 均保持开放，等待维护者集成及产品验收。PR #9 文档/证据更新后，只有在该最新 PR head 的独立 Review 与 CI 终结通过后才可将批次标为 PR 门禁完成。
- PR 配额 2/2 已满，达到授权停止条件。本批不再创建 PR，不合并到 main，不关闭 Issue，不发布正式版本。
- 如后续在现有 PR 出现 Review/CI 意见，可在对应授权分支修复并重复门禁；不能开启第三个 PR 或扩展到 Issue #3–#7。

## 6. 证据索引

- 授权与冻结范围：`AUTHORIZATION-RECORD.md`、`TASK-PLAN.md`。
- 状态与交接：`PROGRESS.md`、`HANDOVER.md`。
- T1 测试：`t1-go-test.log`、`t1-go-vet.log`、`t1-go-build.log`、`t1-e2e.log`、`t1-race-overlay.log` 及 runner 失败/恢复记录。
- T2 原始本地验证：`T2-QUALITY-EVIDENCE.md`、`t2-*.log`。
- T2 最终 head 73dd 精确验证：`t2-head-73dd-validation.md` 与 `t2-head-73dd-*` 日志/退出码。
- 独立评审：PR #8 评论记录、PR #9 评论记录。
- GitHub CI：PR #8 run `51472483008`，PR #9 run `51492410479`。

## 7. PR #9 与 main 对齐后续

- 最新 main `dcd18a23a761050efa7b72b883a17e227985d916` 与 PR #8 source head `754277987df58078e1e16210f4641d6ad49bf2c0` 的 tree 完全一致。PR #8 T1 为测试覆盖和 CI 调用，不含生产实现；该 tree 已由 main 继承，未重复重放。
- PR #9 原 Head `2591b4210d04ac9a9aded5aa361aae059778f867` 是恢复点。六个后续提交按 `git rebase --onto origin/main 754277987df58078e1e16210f4641d6ad49bf2c0 <branch>` 重建；无冲突且六个 patch 均与原提交等价。随后通过两项 in-scope integrity fixes；当前本地产品 head 为 `c16a55525be3e1829bc71c4306ad4a441ade0d24`。
- 新 head 的 50 次单测、vet、CGO-disabled build、Kernel E2E、关键上传/持久化/资源测试 50 轮、core race overlay、diff check 已通过；native CGO race 未能运行，原因是 Cloud 缺少系统图形开发包，原始阻断日志保留在 `pr9-rebase-race-native.*`。
- Historical previous Head `daf6716bb90aa7f7b536da24622efaecf5d079f9` has workflow run `51592986633` terminal SUCCESS (nine build/test jobs; Release skipped). Further docs-only status corrections have been pushed. The latest checked PR Head is `7659906f83e8de12465d19b280f732ac68270de7`, and workflow run `51595666936` is terminal SUCCESS (nine build/test jobs passed; Release skipped). The independent reviewer identified no product blocker; this point-in-time report records the corrected status. Verify current Head, fresh exact-head review, and mergeability before Squash Merge. Merge SHA is available only after GitHub merges the PR.

### Independent review finding and fix

- Independent reviewer at `85fb7b30725f7da1206ec04174bafe0a44cf9ffd` found that `filepath.Abs` produced different lock keys for `real/file.bin` and `alias/file.bin` when `alias -> real`. The reviewer reproduced two accepted concurrent uploads returning 200 and 409 while the final 2 MiB file contained a mix of both payloads. This is a P1 integrity blocker; that Head must not be merged.
- Commit `4bf5933cc55d3ad9565a240ee4320500715ac6b7` resolves parent-directory symlinks before keying the lock and adds `TestSaveStreamConcurrentSymlinkAliasIsSerialized`. The test ran 50 times without skipping on this Linux environment.
- A second review found case-only aliases on Windows/macOS; a third review found composed/decomposed Unicode aliases on default APFS remained distinct strings after lowercasing. Product commit `c16a55525be3e1829bc71c4306ad4a441ade0d24` shares locks when parent directories identify as the same filesystem object with `os.SameFile`. It keeps lowercased path keys as a fallback and adds regression coverage for symlink, case and Unicode-normalization aliases.
- At `c16a555…`, `CGO_ENABLED=0 go test -count=50 ./...`, focused alias tests (50 runs), vet, pure-core build, Kernel E2E, core race with temporary GUI overlay, and `git diff --check` all passed. Native CGO race remains BLOCKED by missing Xft/X11/fontconfig/Xrender packages. Logs are `pr9-filesystem-id-*`.
- A preliminary Unicode test had a mismatched offer map key and wrote generated files into the package directory; the helper was corrected to map each relative path to its temp target, generated files were removed, and the corrected focused/full suites passed with a clean worktree. Only corrected final-head evidence counts.
- A fresh independent review and CI run for the repaired remote Head are mandatory. No merge has occurred.
