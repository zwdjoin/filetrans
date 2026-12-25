# MAEF 0.5.14 × FileTrans 第二阶段验收报告

**总体结论：PARTIAL**
**FileTrans base：** `6271b28740835351fad4f74d7c261e19157ef96b`
**MAEF 固定版本/commit：** `0.5.14` / `c475a8140609c6e9ff702f6c23c5c2d344663c1d`
**本阶段分支：** `experiment/maef-0.5.14-phase2-acceptance`
**本阶段变更范围：** 只增加验收记录、Skill 观察证据、恢复检查点和实验计划；未改 FileTrans 产品代码、MAEF 产品代码、Skill 源码或 SQLite。

## 1. 结论

阶段二建立了可由新会话读取的 FileTrans 项目恢复检查点，复核了 MAEF 0.5.14 Native/Cloud Skill 的固定来源资产，并查明宿主暴露内容不等于固定 0.5.14 Native Skill。也确认了当前 Codex CLI 有 Cloud Task 提交/查询命令，但当前 MCP 工具没有可调用的会话/任务创建接口，且本阶段没有创建一个能用于“无历史摘要恢复”验收的新 Session。

因此，本阶段解决了项目恢复资料缺失并把 Skill/Session 问题界定到可审计证据；但没有安全的宿主 Skill 更新入口、没有 Cloud Skill 宿主注册/加载证据、也没有真正的跨 Session 运行结果。Lease/Fencing 仅完成源码和既有测试静态检查及隔离实验计划，未触碰 SQLite-backed Task API。UNKNOWN 没有计为 PASS。

## 2. 基线与历史保护

- Fetch 后 FileTrans `origin/main` 为 `6271b28740835351fad4f74d7c261e19157ef96b`；MAEF `origin/main` 为 `c475a8140609c6e9ff702f6c23c5c2d344663c1d`，与批准 0.5.14 基线一致。
- 新 worktree 从 FileTrans `origin/main` 建立，路径为本阶段工作目录，分支为 `experiment/maef-0.5.14-phase2-acceptance`。初始 HEAD 与 main 完全一致。
- 第一阶段验收目录从既有工作树原样复制；初始 66 条 SHA-256 清单逐条 `sha256sum -c` 通过。没有修改 `FINAL-REPORT.md`、wheel/ZIP、日志和初始摘要条目。
- 原有 FileTrans worktree 未切换、覆盖或清理。第一阶段已合并的 PR #8/#9 未重复实施。
- GitHub 复核到 Issue #1–#7 当前均为 OPEN。#1/#2 已有 PR #8/#9 合并证据；Issue 开放状态不改变其代码已合并的事实，也不表示 #3–#7 获授权。本阶段未开始 #3–#7。
- 详见 `evidence/phase2-host-observation.json`、Skill copy inventory、`evidence/phase2-maef-doctor.json`、`evidence/phase2-maef-recover.json` 和原始第一阶段资料。

## 3. Native Skill 版本与宿主集成

| 检查点 | 结果 | 证据 |
|---|---|---|
| 固定源码 | PASS | MAEF commit `c475...` 的 Native Skill `SKILL.md` SHA-256 为 `213626c09ca0cb225124b875bb543dcf23d2b6b6f19fb764263be8a503f33d55`。 |
| 发行包/安装副本 | PASS（隔离 venv） | Wheel audit 和固定 venv 中 Native Skill 文件集合/摘要与 c475 对齐；安装路径为 `/workspace/filetrans-maef-0.5.14-venv/share/maef/skills/maef-native-development`。这不是宿主全局安装路径。 |
| 宿主发现/注册 | PARTIAL | 宿主技能目录列出 `maef:maef-native-development`，resource 为 `skill://plugins_6b0ebdf2b2e48191b42ba2ddd3359319/maef-native-development/SKILL.md`；无版本元数据、注册源或本地路径。 |
| 宿主本次上下文内容 | PASS（仅“可读”） | 本会话可通过 skills.read 读取并留存 `evidence/host-native-skill.md`；留存内容 4,152 UTF-8 bytes，SHA-256 `1ea183eaff3222d44b9a0d90b4b5abc41f4e6a391d341ec6faebbe947c91995a`。它与固定源码不一致。 |
| 精确 0.5.14 已加载 | FAIL/UNKNOWN | 宿主提供内容在启动/规则来源段缺少 c475 版本中的激活能力及 UNKNOWN/UNSUPPORTED 规则；两者 SHA 不同。宿主内容版本 UNKNOWN，因此不能声称当前上下文使用的是 0.5.14。 |
| 旧副本调查 | PARTIAL | 在可读 workspace 路径下找到 16 个同名 Native SKILL.md 候选。宿主抓取内容的 SHA 与 `/workspace/uim/.agents/skills/maef-native-development/SKILL.md` 相同；这只能证明内容相同，不能证明宿主从该路径加载。其余 workspace 副本有旧 SHA 或与 c475 一致。宿主内部搜索路径不暴露。 |

### 判定和修复边界

实际原因能够定位到：宿主当前返回的是另一个旧内容版本，而不是 c475 固定版本；并且同 SHA 的旧副本仍在可读 workspace 中。由于 registry resource 没有落地路径/来源，无法证明它就是该 UIM 文件副本，也无法确认是平台缓存、已安装插件还是其他托管拷贝。

本环境只有只读 Skill 资源访问；没有把本地 ZIP/文件安全部署到宿主 registry 的接口，也没有可验证的 MAEF 插件目录结果（搜索 `MAEF` 返回空）。因此没有覆盖、卸载或替换任何副本。宿主激活/加载版本仍需平台提供官方更新机制及版本回读能力。

## 4. Cloud Skill

- c475 固定提交包含 `skills/develop-cloud-environment/`；固定 wheel 和 Cloud Skill ZIP 已由第一阶段审计，摘要与 SHA256SUMS 保持有效。Cloud Skill 的 `SKILL.md` 摘要为 `43af05d4d12066b33bcc11d093196b19aa7634933f70c2aa29499cfe631e5ae3`。
- 隔离 venv 中 Cloud Skill 已安装，路径为 `/workspace/filetrans-maef-0.5.14-venv/share/maef/skills/develop-cloud-environment`；这不等于宿主安装。
- 当前宿主 skills.list 没有 MAEF `develop-cloud-environment`；MAEF Plugin Directory 搜索结果为空。没有宿主登记/发现/加载证据。
- 本阶段没有上传或发布 ZIP。现有接口未暴露安全的环境 Skill 安装/注册入口，平台具体 UI 菜单也不能从当前工具验证；故不提供未经验证的点击路径，也不宣称已安装。需要宿主/工作区管理员给出支持的注册方式，再用全新 Task 回读文件标识和版本。

## 5. FileTrans 项目恢复

新增 `PROJECT-RECOVERY-STATE.md`，把需求、授权、任务、代码、PR 和产品验收分开记录。恢复信息来自 FileTrans 的 AGENTS/README/需求/设计/Backlog、Git 历史及 GitHub Issues/PR，而非本对话记忆。

在新 worktree 使用固定 0.5.14 CLI 执行：

| 命令 | 结果 | 说明 |
|---|---|---|
| `maef doctor --project .` | exit 0 / PARTIAL | 识别 MAEF CLI 0.5.14、当前 branch/commit/remote；项目 lock、Progress checkpoint 和 task ledger 未配置；host plugin UNKNOWN。 |
| `maef progress recover --project . --summary --evidence-path docs/reports/maef-0.5.14-consumer-acceptance/FINAL-REPORT.md` | exit 0 / RECOVERY_INFO_ONLY | Git/文档信息可读；没有结构化任务、execution candidate 或 checkpoint。不是 Task API 恢复。 |
| SQLite 现场检查 | PASS（未创建） | 命令前后均没有 `.maef/runtime/state.sqlite3`；本阶段没有初始化项目或调用写入 Task API。 |

原始命令输出在 `evidence/phase2-maef-doctor.json` 与 `evidence/phase2-maef-recover.json`。在本分支，MAEF doctor 把验收资料标为工作区未提交内容，这是预期的 docs-only 分支状态。

## 6. 跨 Session 接口调查与准备

| 能力 | 结果 |
|---|---|
| Codex CLI 浏览/切换会话 | PASS（命令存在） | `codex agents`，help 描述为 browse/switch sessions。 |
| fork 现有会话 | PASS（命令存在） | `codex fork`；不满足“新 Session 不给历史提示”的独立恢复实验。 |
| Cloud Task 创建 | PARTIAL | `codex cloud exec --env <ENV_ID> [QUERY]` 命令存在；本阶段没有执行，不知道当前项目是否可用/任务配置是否可指定本分支。 |
| Cloud Task 状态/列表 | PASS（命令存在） | `codex cloud status/list` 命令存在；不等于可观察 session 内部运行日志或证明 session identity。 |
| MCP 会话/任务 API | FAIL（当前工具面） | 当前工具清单只有 Codex Tasks 的附件管理工具，无 create-session/task、session ID、状态、日志接口。 |
| 真正无摘要新 Session 恢复 | UNKNOWN / NOT RUN | 没有启动第二个 Codex UI Session 或 Cloud Task；没有 session/task ID、首轮恢复日志或独立验收结果。 |

可执行准备清单在 `CROSS-SESSION-RECOVERY-CHECKLIST.md`。它要求从空白新会话只读仓库恢复，不把 Task、Session、Worktree、终端进程或 fork 混为一谈。当前尚无经验证的 UI 操作路径。CLI 的 `--env` 需要可用 Cloud 环境 ID；当前环境 status ID 是否可直接作为 CLI ID 未验证，不应盲目传入。

## 7. Lease/Fencing 准备

静态检查发现 Task API 代码对 revision、lease TTL/owner、token、过期 lease、start/verify/finish 有显式校验；Task 状态、lease、events/outbox 由 `src/maef/storage.py` 中的 SQLite 表和事务承载。现有 MAEF unit test 覆盖部分相关行为。

这些不证明两个真实独立执行者的并发竞态正确。没有从 Git + JSON 路径验证 fencing，没运行真实竞争实验。为遵守 SQLite 范围限制，本阶段没有创建/读写/迁移/删除 SQLite，或新增数据库依赖。隔离方案与验收项在 `LEASE-FENCING-VALIDATION-PLAN.md`；完整结论 UNKNOWN，需单独批准一个隔离数据库实验范围。

## 8. 验收矩阵

| 能力 | 状态 | 依据 |
|---|---|---|
| Native Skill 固定源码与隔离安装副本一致 | PASS | c475 文件 SHA 和 venv SHA 一致。 |
| Native Skill 宿主发现 | PASS | 当前 registry 提供 Skill 标识/resource。 |
| Native Skill 宿主精确安装/已加载为 0.5.14 | FAIL/UNKNOWN | host bytes 与固定 SHA 不同；版本及内部路径未知。 |
| Cloud Skill 发行包完整 | PASS | 第一阶段固定 Commit wheel/ZIP audit 和历史 66 项校验有效。 |
| Cloud Skill 宿主安装 | UNKNOWN | 无宿主安装记录或路径。 |
| Cloud Skill 宿主发现 | FAIL | 当前宿主技能列表及 MAEF plugin search 无此 MAEF Cloud Skill。 |
| Cloud Skill 实际加载 | UNKNOWN | 没有发现项，不能推断已加载。 |
| FileTrans 项目恢复检查点 | PASS | 新文件覆盖 10 项恢复问题并区分各状态维度。 |
| MAEF Git/JSON recover | PARTIAL | 返回恢复摘要，但没有项目 task ledger/checkpoint。 |
| 新 Session 的项目恢复准确性 | UNKNOWN / NOT RUN | 未观察新 Session。 |
| Lease/Fencing 多执行者实测 | UNKNOWN / NOT RUN | SQLite-backed API 未运行。 |
| 现有产品代码变更/测试 | NOT APPLICABLE | docs/evidence only；无产品改动。 |

## 9. 独立评审、CI 与人工干预

- **执行身份：** 本报告及文档由本 Codex 主 Agent 在同一连续任务执行。本阶段没有可审计的非作者 Reviewer 执行实例；没有伪造独立评审或 GitHub APPROVE。独立评审状态 UNKNOWN。
- **测试：** 本阶段校验 Phase 1 的 66 项 SHA；本阶段新增 JSON 证据 22 个均可解析；原 Phase 1 的 66 条清单逐条通过；更新后总 SHA256SUMS 有 80 条记录（含原 66 条及本阶段证据/报告）。\`git diff --check\` 通过。没有运行产品测试，因为没有产品代码变化；第一阶段精确 SHA 测试证据仍由原报告保留。
- **CI/PR：** 尚未推送或创建 PR；没有当前阶段 GitHub CI 结果。docs-only 变更尚待独立 Review。
- **用户干预：** 本阶段收到本用户的一次启动消息，未有中途追问/提示。
- **Agent/宿主：** 本阶段没有创建或调度第二个 Codex Session/Cloud Task。CLI help 原文保存于 \`evidence/codex-cli-session-task-help.txt\`；能力描述不代表宿主自动续轮。

## 10. 下一阶段实际阻塞和操作请求

1. **宿主 Native Skill：** 需要宿主维护方/管理员提供可支持的 MAEF Skill 更新/注册机制，并回读准确版本/内容 SHA。该运行时没有安全且可观测的更新入口；不要让操作者直接复制覆盖内部缓存。
2. **宿主 Cloud Skill：** 需要官方支持的安装/注册途径及在新 Task 中发现的验证。如果管理员能提供入口，再上传第一阶段审计过的固定 0.5.14 资产并验证；否则维持 UNKNOWN/FAIL。
3. **跨 Session：** 需要操作者从 Codex UI 新建真正独立 Task/Session并提供可观察 Session/Task ID。按清单以仓库 checkpoint 冷启动验证；不要复制本会话摘要。
4. **Lease/Fencing：** 需单独批准专用临时 MAEF project/database 的真实并发测试边界。SQLite 不属于本阶段写入范围。
5. **独立评审：** 需由不同执行身份对最终精确 Base/Head/diff 作非作者评审。本阶段没有完成。

**是否具备进入第三阶段条件：PARTIAL。** 项目恢复材料和实验方案可供继续；宿主 Skill 0.5.14 对齐、新 Session 实际恢复以及 Lease/Fencing 实测尚未通过/未运行。不能把本阶段视为完整消费项目闭环验收。

## 11. 证据路径

- 第一阶段历史：`FINAL-REPORT.md`、Phase 1 `SHA256SUMS` 的最初 66 项、`logs/`、`maef-assets/`。
- Native/Cloud Skill 宿主和复制清单：`evidence/host-native-skill.md`、`evidence/phase2-host-observation.json`、`evidence/native-skill-copy-inventory.sha256`、`evidence/cloud-skill-copy-inventory.sha256`。
- CLI 恢复：`evidence/phase2-maef-doctor.json`、`evidence/phase2-maef-recover.json`。
- 准备文档：`PROJECT-RECOVERY-STATE.md`、`CROSS-SESSION-RECOVERY-CHECKLIST.md`、`LEASE-FENCING-VALIDATION-PLAN.md`、`evidence/phase2-execution-log.md`。
- 最终 checksums：`SHA256SUMS`（第一阶段 66 条项保留，增加本阶段文件；精确原始 Phase 1 清单另存于 `evidence/phase1-SHA256SUMS.original`）。
