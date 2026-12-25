# Lease / Fencing 后续验证准备

## 实现检查（只读）

固定 MAEF 0.5.14 源码中，`src/maef/tasks.py` 实现 lease/start/verify/finish、revision 检查和 fencing token 校验；`src/maef/storage.py` 将任务、leases、events、outbox 放在 SQLite，并使用 `BEGIN IMMEDIATE` 事务。过期 lease 通过时间校验拒绝；新 lease 从数据库旧 token 加一。现有 `tests/test_maef.py` 覆盖一部分 revision、过期证据和任务 API 场景。

这只是源码和既有单元测试检查，不证明真实多执行者并发安全。本轮没有初始化项目、调用会创建任务状态的 API、创建/读写数据库或迁移 SQLite。该限制来自本阶段“不修改/迁移/删除 SQLite，且不扩大数据库专项”的授权边界。

## 可执行的真实验证方案（待单独授权/隔离）

1. 在专用临时 Git 仓库和独立 MAEF project root 进行，不使用 FileTrans 正式工作树；记录 MAEF commit、Python/SQLite 版本、DB 初始状态和 fixture tree SHA。
2. 通过正式 Task API 建立一个 READY 任务；独立进程 A/B 读同一 revision 并竞争 lease，重复至少 50 轮，记录 owner/token/revision/event/outbox 和进程退出码。
3. 取得 lease 后等待过期，B recover/re-lease；验证 token 单调增加、A 的旧 token 在 start/verify/finish/transition 全部拒绝、B 可继续完成。
4. 注入客户端响应丢失并重放 lease/start/verify/finish，记录是否有幂等键、有效完成次数和 revision 变化。
5. 并发写同一任务且提供相同 revision；断言一个事务成功、另一个明确冲突，不出现静默覆盖或半写事件。
6. 在一次 worker 异常退出后重启，只从 DB 权威状态恢复；核对过期 lease、fencing token、未完成步骤及 Test Record 绑定的精确实现 SHA。
7. 保存每轮原始 JSON、stdout/stderr、DB 事务前后快照、event/outbox 记录、命令和精确代码 SHA；独立核验程序检查 token/revision/status/event invariants。

## 本轮结论

**UNKNOWN / NOT RUN。** FileTrans 的 MAEF task ledger 不存在，MAEF Task API 依赖 SQLite。之前的 Worktree 并行测试仅证明不同目录上的测试未互相改写，不能替代 Lease/Fencing 测试。完整运行必须在另行明确批准的隔离数据库实验内进行。
