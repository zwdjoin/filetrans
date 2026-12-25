# FileTrans 项目恢复检查点

**检查基线：** `main` / `6271b28740835351fad4f74d7c261e19157ef96b`
**检查时间：** 2026-12-25 UTC
**来源：** 仓库文档、Git 历史、GitHub Issues/PR、第一阶段验收报告及当前 MAEF 0.5.14 `doctor` / `progress recover` 输出。

## 项目和产品状态

- **项目目标：** QuickPigeon 是局域网设备发现和点对点文件/目录传输工具；不做云中转，要求不覆盖用户文件、未完成数据不冒充正式文件。
- **架构：** Go 传输核心和本地 HTTP 接口；各平台原生 UI 调用核心。
- **已合并功能：** Issue #1 的核心算法测试经 PR #8 合入（merge `dcd18a23a761050efa7b72b883a17e227985d916`）；Issue #2 的并发落盘及资源边界加固经 PR #9 合入（merge `4ae5eebb7aff1da0fae11c780feec13186ad802d`）。PR #10 的验收文档合并到当前 main `6271b28740835351fad4f74d7c261e19157ef96b`。
- **尚未实现的需求：** GitHub #3–#7 仍为 OPEN：Linux GUI 设备添加/滚动、Linux 设置编辑、队列单任务取消/重试、历史持久化、空目录传输。Issue 状态是需求状态，不等于产品验收。
- **当前产品任务：** UNKNOWN / 无已授权进行中的产品任务。旧批次只授权 #1/#2、最多两个产品 PR，两个 PR 已合并；本记录不授权 #3–#7。
- **项目恢复所需验证：** `cd quickpigeon && CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go build ./...`，随后运行 `./tests/kernel-e2e.sh <built-binary>`。第一阶段对精确 main SHA 的重复测试、vet、build、E2E 及 GitHub CI 证据见 `FINAL-REPORT.md` 和其第一阶段摘要清单。

## 状态维度必须分开

| 维度 | 权威来源 | 当前状态 |
|---|---|---|
| 需求 | Issue、需求文档 | #1–#7 均存在；#1/#2 已集成但 Issue 仍 OPEN，#3–#7 尚未实施。 |
| 授权 | 维护者明确批次授权记录 | 旧批次仅含 #1/#2；已耗尽。新 Issue 无本轮实施授权。 |
| 任务 | MAEF Task API / 项目任务状态 | FileTrans 无结构化 MAEF task ledger；当前任务状态 UNKNOWN。 |
| 代码 | 精确 Git tree / commit | #1/#2 的产品增量存在于 main；其他需求不据 Issue 推断代码状态。 |
| PR | GitHub PR 状态 | #8/#9 merged；第一阶段读取时无开放 PR。 |
| 产品验收 | 真实测试、评审、CI 与验收记录 | #1/#2 的阶段性证据在第一阶段报告；不把 Issue 状态当验收。 |

## 恢复命令与边界

在新的工作会话中，先检查 `git status --short --branch`、`git rev-parse HEAD`、`git fetch origin` 和 `git status -sb`；再阅读 `AGENTS.md`、`README.md`、`docs/需求说明.md`、`docs/设计文档.md`、`docs/待办与已知问题.md`、本检查点及对应 PR/Issue。开始产品实施前必须重新确认授权。

MAEF 0.5.14 `doctor` 与 `progress recover` 在本分支的实际输出见 `evidence/phase2-maef-doctor.json` 和 `evidence/phase2-maef-recover.json`。二者返回 Git/文档恢复信息；没有项目锁、Progress checkpoint 或 task ledger。运行过程中没有创建 `.maef/runtime/state.sqlite3`。因此该文件是可供新会话读取的项目恢复资料，不是 MAEF Task API 状态替代品，也不代表宿主自动恢复。
