# Agent Note: 词库清单查询迁到 Go

Status: implemented

## Problem

`dictionary_manifest` 只从资源目录读取 `msime-dictionary-manifest.json`，校验清单中的 profile 和源提交，返回设置页需要的两个字段，却仍通过 Rust host-api 提供。

## Decision

Go 处理绝对资源目录校验、私有文件打开、有界读取、JSON 清单解析、profile 文本限制和 40 位 ASCII 十六进制提交校验。只返回 `profile` 与 `sourceCommit`，缺失、不可读、格式错误和不符合约束的清单统一返回 `dictionary_manifest_unavailable`。该入口在 macOS、Linux、Windows、Android 默认由 Go 处理，逐方法 Rust 回退保留。

## Alternatives considered

继续把清单解析交给 Rust 可以避免重复一层文件读取，但会让一个没有 Engine 状态和网络依赖的查询继续跨语言调用。复用 Go 现有私有文件与有界读取组件能保持资源文件的安全边界，并与已经迁移的资源读取入口共用同一套文件策略。

## Consequences

设置页不再为清单查询跨 Rust host-api，返回字段和错误码保持原契约。清单文件仍由打包流程生成，Go 端只读取其稳定的 `profile` 和 `source.commit` 字段，不承诺解析其它元数据。

## Verification

- `go test ./core/...`
- `go test -race ./core/svc ./core/router ./core/ninekey`
- `go vet ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
