# Agent Note: NSGo 迁移的 main PR 跳过自动检查

Status: implemented

## Problem

`yldm-tech/nsgo-msime` 的 NSGo 迁移以 `main` 为集成分支，维护者要求逐个合并 PR 并暂停自动 CI。即使常规构建工作流已手动停用，分支守卫、PR 分类、冲突标签和关闭 PR 清理仍为每次更新排队。引擎 C 接口打包也会在对应路径变化时触发预检。

## Decision

在触发器上排除发往 `main` 的 `pull_request`、`pull_request_target` 和 `merge_group`。分支守卫原本只检查发往 `main` 的 PR，因此暂停该触发器的全部目标。只在 `main` 自动运行的 CodeQL 改由定时和手动入口触发。

同时移除 `main` 的检查和冲突标签推送触发，避免合并后向同一个队列补工作。引擎 C 接口保留手动发布的参数和作业。其他目标分支的过滤、定时任务、issue 事件和手动发布继续按各自的触发器运行。这个决定只用于 NSGo 迁移仓库，先前的上游取舍见 [PR 验证和打包](2026-10-09-no-packaging-on-pull-requests.md)。

## Alternatives considered

- **每次提交加 `[skip ci]`。** 改动少，但需要每位提交者记住，且 GitHub 对 `pull_request_target` 不应用此标记。
- **停用仓库的 GitHub Actions。** 可以挡住所有排队，但也会关掉手动发布和其他分支的工作流。

## Consequences

迁移 PR 开启、更新、关闭及合并入 `main` 都不会启动这批自动检查。以后要恢复，反转本次工作流触发器改动即可。

本地使用 `actionlint`、CI 路径与平台范围契约测试检查语法和过滤，用 YAML 解析核对全部工作流都不会因发往 `main` 的 PR、合并队列事件或推送触发，并确认手动发布触发配置保持相同。
