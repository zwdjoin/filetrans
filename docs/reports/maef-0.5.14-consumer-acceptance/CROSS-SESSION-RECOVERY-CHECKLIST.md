# 跨 Codex Session 恢复验收清单

## 本轮宿主能力调查

- Codex CLI `codex agents` 提供会话浏览/切换入口；`codex fork` 能从已有会话 fork；`codex cloud exec --env <ENV_ID> [QUERY]` 能提交新的 Codex Cloud Task，`codex cloud list/status` 能列出/查询 Task。
- 当前已暴露的 MCP Codex Tasks 工具只有附件管理；没有当前会话可调用的 create-session、create-task、session-ID、状态或日志工具。
- CLI help 证明命令入口存在，不证明该环境已认证、Cloud Task 可执行、可指定 FileTrans worktree/branch、返回 session ID 或满足真正“全新无摘要 Session”的实验要求。Task ≠ Session；fork ≠ 空白恢复；Worktree/终端进程也不等于新 Session。
- 本次没有提交新 Cloud Task，没有打开第二个 Codex UI Session；跨 Session 结果为 UNKNOWN。UI 创建新任务的可操作界面在本执行环境中未被观察，不能描述成已经验证支持。

## 人工启动流程

维护者或操作者在 Codex UI 新建一个全新 Codex Task/会话：

1. 选择 FileTrans 仓库，打开分支 `experiment/maef-0.5.14-phase2-acceptance`（若后续合入则改为包含本检查点的精确 SHA）。
2. 不复制第一会话的摘要、结论或状态；只给新会话如下启动提示：
   > 请仅从仓库权威资料恢复 FileTrans 项目状态。先读 AGENTS.md、需求/设计/Backlog 和 docs/reports/maef-0.5.14-consumer-acceptance/PROJECT-RECOVERY-STATE.md；核对当前 Git SHA、Issue/PR、授权、测试和未完成任务。不要实施产品改动。列出需求、授权、任务、代码、PR、产品验收状态及证据，标明 UNKNOWN。
3. 记录 UI 显示的 Task/Session ID、仓库、分支、初始 SHA、创建时间和第一条回复；不得用终端 PID 或 worktree 名替代。
4. 由独立验收者仅对照仓库检查点及实时 GitHub 事实，评分为 PASS/PARTIAL/FAIL/UNKNOWN。严重错误包括把 #3–#7 视作获授权、把 OPEN/CLOSED 直接当产品完成、把 Issue #1/#2 的历史 PR 重复实施、漏掉当前 HEAD/脏工作区。
5. 在新会话核验结束前，不给它提供纠正答案；保留原始 prompt、原始首次回复和核对差异。

## 必需证据字段

`task_id`、`session_id`、界面/CLI 来源、repo、branch、initial_sha、start_time、模型（若可见）、输入提示词、首轮恢复输出、恢复准确性核对、输出日志/链接、finish_time、人工提示次数。取不到的值写 UNKNOWN。第一次回复可被新会话读取的仓库资料清单也要记录。

**停止条件：** 如果操作者无法创建并观察独立会话，实验保持 NOT RUN/UNKNOWN；不得使用当前 Session、Agent 子任务、同一终端的新进程或 `codex fork` 冒充无摘要新 Session。
