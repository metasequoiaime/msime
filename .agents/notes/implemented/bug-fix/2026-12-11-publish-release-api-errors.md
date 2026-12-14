# Agent Note: 发布脚本区分远端 tag 和 GitHub API 错误

Status: implemented

## Problem

`publish-release.sh` 原先用 `gh api repos/{owner}/{repo}/commits/<tag>` 判断 tag 指向的提交，并在失败时吞掉退出码。GitHub API 的错误正文会写到标准输出，导致限流、网络错误或 5xx 被误当成提交 SHA，发布日志错误地报告「tag 指向了别的提交」。随后 `gh release view` 的所有失败也会被当成发布页不存在，可能错误创建发布页。

## Decision

发布脚本先用 checkout 的 `origin` 执行 `git ls-remote --tags` 读取 tag；附注 tag 优先取 `^{}` 解引用提交，轻量 tag 取普通 ref。tag 缺失、远端读取失败或指向错误提交都在调用 GitHub API 前失败。读取发布页时保留 GitHub 的状态码：仅把 404 当作发布页不存在，其他状态原样输出并失败。

## Alternatives considered

- 继续使用 commits API，只给 `gh api` 加 `--silent` 或额外校验 SHA：最小改动，但 API 失败仍会把 tag 存在性和远端异常混在一起，无法区分 404、限流和网络故障。
- 对 API 调用统一重试后继续发布：可以缓解瞬时 5xx，但无法安全处理权限不足或限流；重试耗时也会掩盖发布条件未满足，因此不替代状态码判定。

## Consequences

脚本不再因 API 错误误判 tag，也不会在 release 查询失败时误创建发布页。发布作业必须能从 checkout 的 `origin` 读取已存在的不可移动 tag；缺失 tag 会明确失败。新增离线契约测试覆盖附注 tag、tag 不匹配、tag 缺失、远端读取失败和 release API 非 404 错误。
