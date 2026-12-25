# Cloud Develop 环境架构

## 目录建议

在确认平台快照范围后再选定持久化位置。以下为逻辑布局，不代表这些路径天然跨 Task 持久：

```text
develop/
  manifest.yaml
  setup.sh
  task-setup.sh
  browser-setup.sh
  activate.sh
  doctor.sh
  network-check.sh
  toolchain-check.sh
  reports/
repos/
  <project>/
worktrees/
  <project>/<task>/
cache/
tools/
artifacts/
logs/
registry/
```

## 三层职责

| 层 | 负责内容 | 生命周期 |
|---|---|---|
| Environment Setup | 系统包、系统运行库、基础工具 | 通过官方准备/发布快照复用 |
| User toolchain | 用户目录内固定版本工具、激活脚本、SHA256 manifest | 是否跨 Task 保留必须实测 |
| Project setup | 锁文件依赖、项目本地浏览器、构建缓存 | 按项目和 Task 管理 |

## 工具链清单

工具版本不得写死成永久标准。以项目 CI/锁文件和当前支持矩阵为准。曾验证的参考基线（仅作为迁移参考，不代表永远要求）：

- CMake 4.5.1
- Ninja 1.13.2
- Clang/clang-format/clang-tidy 20.1.8
- Go 1.26.12
- Playwright 1.66.0（AECC 对应项目锁定版本）
- PySide6 6.12.1（IMU Analyzer 当时验证版本）

用户级工具链示例目录：`/workspace/.cloud-build-tools`。这是 DEVELOP-005 单次 Task 的历史可用观察，不代表当前平台能力或跨 Task 持久性；新 Task 恢复必须单独验证。

## Worktree 与并行

- 主 checkout 用于基线与集成，不直接承载多个并行写入任务。
- 每个写入任务分配唯一分支和独立 worktree。
- 多仓库任务必须显式登记仓库身份，避免多个同名 checkout 混淆。
- 任务结束不自动删除 worktree；先检查未提交、未推送、PR 和租约/执行者状态。
- Cloud Task 之间是否共享 registry、cache 或 worktree 未知时，按隔离处理。
