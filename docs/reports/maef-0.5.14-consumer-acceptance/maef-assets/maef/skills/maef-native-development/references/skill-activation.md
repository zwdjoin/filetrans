# Skill 激活与规则读取契约

本契约用于区分 MAEF 项目规则、Skill 文件可用性及宿主提供的激活动作。它不授予写权限，也不形成文件系统沙箱或运行时拦截。

## 规则与宿主能力

- 读取并遵守消费项目 `AGENTS.md` 及适用的授权、安全、质量和证据规则是 **MUST**，与宿主是否支持 Skill 激活无关。
- 显式调用/激活 `$maef-native-development` 是 **HOST-CAPABILITY-DEPENDENT**：宿主支持时按项目约定激活；不支持或无法观察状态时，不得假造激活证据。
- 当宿主不支持激活或状态为 `UNKNOWN`，Agent 可从权威仓库/发行副本读取 Skill 入口及当前任务必需的 References。若这些规则已可读取，且授权、环境和质量门禁满足，任务可继续。
- 只有任务必需的强制规则无法取得或无法核对权威来源时，才阻断依赖它的任务/操作。其他无依赖且已授权的工作可继续；不能借此放宽任何 MUST 或门禁。
- Skill 激活、读取或加载均不构成实施授权。`execution_candidate`、需求批准及计划也不能替代实施授权。

## 必须分别记录的事实

| 维度 | 可记录状态 | 证据边界 |
|---|---|---|
| 宿主激活能力 | `SUPPORTED` / `UNSUPPORTED` / `UNKNOWN` | 依据当前宿主可观察能力；不能从仓库文件推导 |
| Skill 文件 | `AVAILABLE` / `MISSING` / `MISMATCH` / `UNKNOWN` | 记录准确来源、版本或摘要；安装副本不证明宿主使用它 |
| Skill 安装 | `INSTALLED` / `NOT_INSTALLED` / `UNKNOWN` | 依据宿主/包管理器报告或明确安装目录；文件存在、仓库 checkout 或已被打包只证明可用性，不证明已安装 |
| 宿主发现 | `DISCOVERED` / `NOT_DISCOVERED` / `UNKNOWN` | 需要宿主提供的发现证据 |
| 会话激活 | `ACTIVATED` / `NOT_ACTIVATED` / `UNKNOWN` | 需要宿主当前会话证据；不支持激活时记录 `UNSUPPORTED` 能力，不伪造 `ACTIVATED` |
| 规则读取 | `READ` / `PARTIAL` / `NOT_READ` | 记录实际读取的权威入口和任务相关 References |
| 会话加载 | `LOADED` / `NOT_LOADED` / `UNKNOWN` | 只有宿主证据才能证明；读取文件本身不足以证明 |

这些状态不可互相推导。特别是 `AVAILABLE` 不表示 `DISCOVERED`，`READ` 不表示 `ACTIVATED`，`ACTIVATED` 不表示获得授权，任何一项均不表示宿主实施了访问控制。

## 规则来源矩阵

| 权威/交付来源 | 当前规则内容与显式激活要求 | 本契约下的要求 | 当前范围/证据 |
|---|---|---|---|
| MAEF 根 `AGENTS.md` | MAEF 仓库约束和授权；旧版曾把显式激活列为所有操作的前置条件 | 项目 `AGENTS.md` 必须读取并遵守；显式 Skill 激活按宿主能力，不可观测时不伪报 | 本 Issue 修改；当前 MAEF repo 入口 |
| `src/maef/deployment_templates/AGENTS.md` | 生成/部署给新项目的 MAEF 规则入口；旧版同样强制显式激活 | 规则遵守 MUST；激活动作 HOST-CAPABILITY-DEPENDENT | 本 Issue 修改模板；不会批量改消费项目 |
| Native Skill `skills/maef-native-development/SKILL.md` | Native 开发入口和任务路由；旧文案要求先激活，否则不继续 | 可读权威文件与任务所需 References 时可继续其他已授权门禁 | 本 Issue 修改；打包入口由 MAEF 当前发行资产承载 |
| Native Skill `references/rule-sources.md`、`references/skill-activation.md` | 规则权威、状态和降级边界 | 按当前任务依赖读取；不要求无差别加载全部 References | 本 Issue 增加主题矩阵与状态契约；哈希由 Native `sync.json` 校验 |
| Cloud environment Skill `develop-cloud-environment` | 负责 Cloud setup/toolchain 的安装、激活和验证脚本；其 “activate” 指环境工具链，不是 MAEF Native Skill 的宿主激活 | 与 MAEF Skill 激活机制不同，不作为 MAEF Skill 已激活/安装证据 | 不存在于本 PR 的 base main；仅在开放 Draft PR #142 中，未纳入本 Issue 写集 |
| 消费项目根 `AGENTS.md` / 项目入口 | 各项目是自身授权、安全、质量与流程规则的权威来源；既有项目可能仍保留显式激活 MUST | 每个任务必须读取并遵守现存项目规则。旧显式激活要求在该项目维护者批准迁移前仍有效；本 PR 不改消费项目 | 状态逐项目不同；不得从 MAEF 模板推断消费项目已迁移 |
| `skills/maef-native-development/sync.json` 与 `scripts/verify_skill_sync.py` | 精确文件清单/摘要和同步检查 | 只证明源文件与交付副本字节一致，不证明语义、安装、宿主发现或激活 | MAEF Native Skill 同步资产；随版本更新 |
| Wheel `share/maef/skills/maef-native-development/`、Native Skill/Plugin ZIP | 发行 Native Skill 文件副本 | 只证明被打包/校验的发行字节；安装、发现、会话加载分别需要各自证据 | MAEF 构建/发行路径；本 Issue 不创建发布 |
| MAEF CLI/Runtime | 当前没有统一 Skill host activation API，也不对 Agent 的文件操作形成沙箱 | 不声称 Runtime 强制激活或访问边界 | 本 Issue 不改 CLI、Runtime、权限或宿主配置 |

### 兼容与回滚

本 PR 仅修正 MAEF 根入口、默认部署模板和 Native Skill；已有消费项目入口不被自动迁移。消费项目维护者如决定迁移，应在其项目自己的授权和 PR 中保留本地授权/安全/质量约束，再替换普遍的激活前置条件。若迁移后需要回滚，在该消费项目以独立获授权 PR 恢复其此前规则；不得由 MAEF 批量改写。若 MAEF 本身需回滚本契约，按 MAEF 仓库常规 PR revert 本变更并同步恢复 Skill 摘要/版本；没有数据库迁移或 Runtime 数据回滚。

## 可重复决策场景

| 场景 | 授权/规则事实 | 决策 | 必须保留的结论 |
|---|---|---|---|
| A：宿主支持显式激活且成功 | 项目规则和任务授权可读 | 按宿主方式激活，再读取任务所需规则并继续常规门禁 | 激活状态可记 `ACTIVATED`，来源为宿主证据 |
| B：宿主不支持激活，权威文件可读 | 项目规则、Skill 和任务所需 References 可读 | 遵守读取到的规则；其他门禁满足时可继续 | 能力 `UNSUPPORTED`；规则 `READ`；不声称已激活/加载 |
| C：宿主激活状态未知，强制规则可读 | 当前任务所需的权威规则完整 | 按权威文本执行并继续其他门禁 | 激活 `UNKNOWN`；已读规则来源；不声称已激活/加载 |
| D：Skill 文件缺失或摘要/版本不匹配 | 有关任务所需规则完整性未确认 | 阻断依赖该 Skill 内容的操作，保留可安全执行的独立工作 | 文件状态 `MISSING` / `MISMATCH`，精确缺项和受影响范围 |
| E：任务依赖一项无法取得的强制规则 | 该规则无其他可核验权威来源 | 阻断该任务/操作并记录恢复条件；不得猜测或降低规则 | 规则/证据 `MISSING` 或 `UNKNOWN`；局部阻塞 |
| F：某一子任务规则缺失，另一项独立且已授权 | 第二项所需规则与门禁均可核验 | 只阻断第一项，继续第二项 | 两项状态分别记录，不扩大阻塞 |
| G：Skill 已激活但没有实施授权 | Skill 状态有效，授权缺失/未知 | 不得执行产品写入；允许授权范围内的只读分析 | 激活与授权分别记录，授权不成立即拒绝写入 |

## 兼容与恢复

仓库根 `AGENTS.md` 与默认部署模板只提供简短、相同的入口约束；本文件是本主题的详细来源。已有消费项目的 `AGENTS.md` 不因 MAEF 更新而自动改写，须由项目维护者按其自身授权决定迁移。迁移时保留其明确的授权、安全、质量规则，仅将普遍的显式激活硬门槛替换为本契约；不自动编辑消费项目。

恢复时重新核对当前项目规则、Skill 来源和宿主状态。缺失规则补齐后，只重新开放其依赖范围；授权、依赖、环境、质量和证据仍需各自复核。旧会话或其他 Agent 的自述不构成当前宿主证据。
