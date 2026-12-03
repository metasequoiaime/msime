# Agent Note: 桥接进程注入个人词库 Engine owner

Status: implemented

## Problem

桥接进程已经把多个 Engine 能力注入 Go 路由，但没有接入 `PersonalDictionaryEngine`。个人词库的列表、编辑和重置请求因此仍会因适配器缺失回退 Rust。

## Decision

桥接进程复用同一个 `engine.Engine`，通过窄适配器在 `svc.PersonalDictionaryEntry` 和 Engine 的词条类型之间转换，并转发列表、编辑和重置操作，注入 `svc.PersonalDictionaryEngine`。未配置 Engine 时保持原有 fallback。

## Alternatives considered

继续调用 Rust 会保留桥接进程的 Engine 接线缺口。复制个人词库操作会绕过 Engine 的用户词库租约和规则，因此只做类型适配。

## Consequences

桥接进程加载 Engine 后，个人词库的 Engine-owned 操作走 Go 适配器并复用当前 Engine 资源。没有 Engine 的桥接启动路径不变。

## Verification

运行 `go test ./cmd/msime-core-bridge -count=1`、`go vet ./cmd/msime-core-bridge`、笔记门禁和差异检查。未启动完整 Rust/native 构建。

## iOS 宿主接线

iOS 的 `personal_dictionary_request` 和 `personal_dictionary_sync` 已分别通过 Go 路由接入完整宿主 ABI。请求仍由 `msime_client_personal_dictionary_request` 与 `msime_client_personal_dictionary_sync` 处理，移动端队列、维护租约和跨进程状态继续由 Rust Engine 持有。Go 不复制个人词库同步文件和重试规则，其他平台的 Engine 注入路径保持不变。
