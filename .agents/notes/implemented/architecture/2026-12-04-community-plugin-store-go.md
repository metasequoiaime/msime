# Agent Note: 注入会话的社区插件操作迁到 Go

Status: implemented

## Problem

社区插件的目录模式已经由 Go 处理，但移动宿主传入 `session_store` 时，插件列表、详情、评分、删除、打包预览、发布和安装仍从 `community` 入口整体回退 Rust。这样同一个插件协议在目录会话和宿主安全存储之间有两套 owner。

## Decision

`community` 的 `session_store` 分支为插件操作建立 Go 路由。打包预览先复用 Go 插件读取和校验，发布和远端读写复用 Go `account.Session` 与现有 HTTP API，安装复用 Go 下载校验和原子安装流程。缺少脚本校验器或原生归档能力时保留既有窄回退，其他插件操作不再调用 Rust 社区入口。

## Alternatives considered

- **继续让注入会话走 Rust。** 这样能沿用移动宿主现有 ABI，但 Go 的账号会话和社区 API 会被同一请求分成两条生命周期，插件迁移无法覆盖移动端，因此没有采用。
- **复制一套 session-store HTTP 客户端。** 这会绕过已验证的 `account.Session` 校验、刷新和错误映射，增加第三套社区协议实现，因此没有采用。

## Consequences

移动宿主的社区插件列表、详情、评分、删除、发布预检、发布和安装现在共享 Go 账号会话。插件脚本校验和需要原生归档读取的能力仍保持现有局部回退边界，不能把这些边界误认为社区入口整体仍由 Rust 持有。

## Verification

新增注入会话插件列表 HTTP 测试，并运行社区插件、社区资源、候选皮肤相关 Go 测试、`go vet ./core/account ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
