# Agent Note: 更新版本规则提取到共享 Go 包

Status: implemented

## Problem

Go 的 `update_pending` 已经实现更新记录读取，但版本解析、逐段比较和构建号比较仍内嵌在服务文件里。下一步迁移 `update_check` 需要复用完全相同的版本边界，不能再复制一份。

## Decision

新增 `core/update` 共享包，集中实现 `ParseVersion`、`CompareVersions` 和 `IsNewerBuild`。`update_pending` 改为使用该包，同时保留本地兼容包装函数以维持现有测试和服务边界。缺失的版本段按零处理，只有双方都知道构建号时才比较同版本构建。

## Alternatives considered

继续在 `update_pending` 和未来 `update_check` 各自实现解析会让 `v1.2`、预发布后缀和构建号未知时的行为漂移。直接复制 Rust 更新模块到服务文件会把网络、发布资产选择和版本规则混在一起，本片先提取无 I/O 的共享规则。

## Consequences

更新规则现在可被多个 Go 更新入口复用和独立测试，`update_pending` 的公开响应不变。真正的 GitHub 发布列表、通道和资产选择仍待后续 `update_check` 迁移。

## Verification

- `go test ./core/update ./core/svc`
- `go test -race ./core/update ./core/svc`
- `go vet ./core/update ./core/svc`
- `git diff --check`

这是 `update_check` Go 化的基础切片，不改变 `update_check` 当前 Rust 路由。
