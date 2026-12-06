# Agent Note: 发布脚本区分 API 失败与资源不存在

Status: implemented

## Problem

`publish-release.sh` 用 `gh api` 查询 tag 指向的提交，并用 `gh release view` 判断发布是否存在。命令失败时原脚本吞掉错误，API 限流、网络错误和服务端故障会被解释为 tag 尚未存在或 release 尚未创建，导致发布作业给出错误根因，甚至尝试创建重复 release。

## Decision

tag 查询只把 GitHub 返回的 `No commit found` 视为远端还没有可解析的 tag。其它错误原样输出并终止发布。release 查询改用带状态行的 API 请求，只把 HTTP 404 视为 release 不存在，其它状态码终止发布。tag 和 release 查询的临时错误文件由脚本退出钩子清理。

## Alternatives considered

无

## Consequences

限流、网络故障和服务端错误会在发布步骤中保留真实错误信息，发布不会继续执行。确实不存在的 tag 或 release 仍沿用原有创建路径。

## Verification

- `bash -n scripts/publish-release.sh`
- `git diff --check`
