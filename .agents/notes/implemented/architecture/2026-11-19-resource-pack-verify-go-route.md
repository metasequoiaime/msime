# Agent Note: 资源包校验入口迁到 Go

Status: implemented

## Problem

`resource_pack_verify` 只读检查已发布资源包目录中的固定文件、长度和 SHA-256，并拒绝缺失清单、额外文件和符号链接。资源包锁文件有多种格式，归档和语法模型快照包含额外语义。

## Decision

Go 在 macOS、Linux、Windows 和 Android 默认接管直接 `ResourceSet` 锁格式的 `japanese`、`wubi`、`language-dictionaries`、`handwriting`、`settled-model`、`local-translation`、`offline-glosses`、`pronunciations`、`target-pronunciations` 和 `rerank-model-small` 包。Go 复用 `core/resources.ResourceStore.Verify`。归档、嵌套锁和语法模型快照暂时由 Go handler 调用 Rust，保留 `MSIME_CORE_ROUTE=resource_pack_verify=rust` 逐方法回退。

## Alternatives considered

把所有资源包锁格式一次性复制到 Go 会同时引入归档成员、动态语法清单和平台签名运行库校验，无法在本切片里逐项对照。只迁移直接锁格式并对其它包保留 Rust owner，能先让只读校验边界进入 Go。

## Consequences

直接锁格式资源包的目录校验由 Go 完成。新增资源包或改变锁文件格式时，必须扩展 `ResourcePackSet` 或继续明确走 Rust，不能把未知格式当成可验证的空清单。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- `CGO_ENABLED=0` 的 Android、macOS、Windows 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
