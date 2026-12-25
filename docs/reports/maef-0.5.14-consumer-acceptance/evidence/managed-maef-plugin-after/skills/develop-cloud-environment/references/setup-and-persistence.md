# Setup、发布与跨 Task 持久化

## 状态必须分开记录

1. Draft saved：仅表示草稿保存。
2. Environment prepared：Setup 流程完成并有对应证据。
3. Published：新配置已发布，必须记录发布版本标识。
4. New Task selected：新 Task 明确选择目标 Environment。
5. Restored：新 Task 中文件/工具存在且可执行。
6. Cross-Task verified：至少两个独立新 Task 在不重新安装/下载的情况下通过相同检查。

不能用配置 revision 数字直接代替发布 ID；平台若没有 revision 映射，保留原始字段，不自行换算。

## 建议证据

- Environment 名称、配置 ID、来源版本 ID、latest published ID。
- Setup Script 内容摘要及实际绑定版本（平台可见时）。
- Setup runner UID/GID、退出码、日志（平台提供时）；不可见则 UNKNOWN。
- 安装工具实际版本、路径、SHA256、动态库检查。
- 新 Task 标识、所选 Environment、运行时间和只读 doctor 输出。
- Task A 与 Task B 的工具版本和摘要对账。

## 快照验收

新 Task A/B 不执行安装器，不调用 apt，不下载工具；只 source 激活脚本、运行 doctor、核对 SHA256 并启动工具。若工具缺失，停止并记录，不在验收 Task 内补装。

## 平台操作不可用时

若当前接口没有 Publish/Republish 或 Create Task 能力：
- 不声称完成发布或启动；
- 给出用户在 Environment Settings 的具体操作步骤；
- 等用户完成后再检查新 Task；
- 不把当前 Task 或不同 shell 冒充独立 Task。
