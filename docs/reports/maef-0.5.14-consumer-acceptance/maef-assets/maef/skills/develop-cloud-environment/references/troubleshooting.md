# Cloud Develop 故障诊断

## 环境无法选择或验证

1. 保留现有 Environment，不立即删除或重建。
2. 核对 Environment 名称、配置 ID、latest published ID、运行实例来源版本。
3. 检查 Setup Script 和启动技能是否引用仅存在于旧 Task 的文件。
4. 检查 Setup 失败日志、runner 身份和退出码；不可见时标 UNKNOWN。
5. 用最小对照环境定位：一个仓库、空 Setup Script、无启动技能、保留必要网络设置。
6. 若最小环境也不能选择，停止修改工具链，收集截图、时间、Environment ID 并向平台支持报告。

## 工具安装失败

- 先确认是在 Environment Setup 还是普通 Task。
- 普通 Task UID 1000 且无 sudo 时，不运行 apt/sudo；考虑经过校验的用户级归档或 wheels。
- 安装前检查磁盘、架构、写权限、下载源和动态库。
- 保留已有工具，不覆盖系统命令。
- 记录失败命令和原始错误。

## Playwright 下载失败

- 从项目 lockfile 确定 Playwright 版本。
- 使用项目本地 CLI 的 dry-run/安装日志识别完整下载链路。
- 跟踪 3xx 重定向后的最终主机。
- 区分代理 CONNECT 403 与上游 HTTP 403。
- 只添加证据支持的必要域名；下载完成后运行真实浏览器启动 smoke。

## 网络失败分类

| 现象 | 可能层次 | 下一步 |
|---|---|---|
| DNS 失败 | DNS/策略 | 检查解析与代理配置 |
| CONNECT 403 | 代理策略 | 核对目标主机是否允许 |
| TLS 错误 | 证书/中间代理 | 读取证书链与代理日志 |
| HTTP 403 | 上游或代理 | 检查响应头/请求阶段，不能直接归因白名单 |
| 3xx 后失败 | 重定向主机 | 检查最终下载 URL |
| HTTP 200 但安装失败 | 内容/校验/解压 | 核对文件类型、大小、SHA256 和日志 |

## 版本或快照不一致

- 不比较不具映射关系的 revision 编号。
- 以发布配置 ID、来源版本 ID、脚本摘要和工具链 manifest 为主。
- 当前 Task 版本落后时，重新发布后启动新 Task；旧 Task 结果不能代表新版本。
- 工具目录存在不代表跨 Task 持久化；必须在独立 Task 中只读验证。
