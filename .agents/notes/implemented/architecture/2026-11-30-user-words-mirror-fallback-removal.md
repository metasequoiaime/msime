# Agent Note: 移除用户词条镜像的 Engine 缺失 Rust 回退

Status: implemented

## Problem

`user_words_mirror` 已经在 Go 中完成状态文件、双侧合并、待应用变更和 Engine 适配，但缺少 `PersonalDictionaryEngine` 时，合法请求仍被静默转给 Rust。这样会掩盖 Go 宿主接线缺失，并让同一个镜像请求在两个实现之间切换。

## Decision

请求完成入口字段和 HostOptions 路径校验后，若缺少 `PersonalDictionaryEngine`，Go 直接返回 `engine_unavailable`，不调用 Rust。路径或顶层请求无法解析时仍保留原 `invalid_user_words_mirror` Rust 边界，便于继续兼容未迁移的请求形状。

## Alternatives considered

- 继续回退 Rust。可以兼容旧宿主，但会隐藏 Go Engine 注入错误，并保留两份镜像状态实现。
- 在 Go 里复制词库查询与写入。会绕过 Engine 的维护租约、排序和事务边界，因此不采用。

## Consequences

合法镜像请求的 Engine 接线缺失会明确暴露为 `engine_unavailable`，Rust 不再作为第二实现。非法请求和路径解析失败仍保留原有边界，后续完整迁移 Rust 镜像实现时可复用当前入口。

## Verification

- `go test ./core/svc -run '^TestUserWordsMirrorReportsMissingEngineWithoutRustFallback$'`
- `go test -race ./core/svc -run '^TestUserWordsMirrorReportsMissingEngineWithoutRustFallback$'`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`

## iOS 宿主接线

iOS 的 `user_words_mirror` 通过 `UserWordsMirrorEngine` 接入 `msime_client_user_words_mirror`，Go 路由保留边界而不复制个人词条寄存器、发布文件和维护租约语义。桌面和其他平台继续使用已有的 Go Engine 适配器。
