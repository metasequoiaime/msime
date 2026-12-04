# Agent Note: 云剪贴板 WebDAV E2E 移除 Rust 回退

Status: implemented

## Problem

`relay_cloud_clipboard` 的 WebDAV E2E 动作已经由 Go 读取本地密钥串、驱动 `E2ECodec` 并发送 WebDAV 请求，但缺少 `E2ECodec` 时仍把这条明确的 Go 路径交给 Rust。这样 Engine 接线错误会被旧实现掩盖，也让同一个 WebDAV 配置在两个 owner 之间切换。

## Decision

WebDAV E2E 请求缺少 `E2ECodec` 时直接返回 `engine_unavailable`。已有 Go codec、WebDAV 直连动作和旧 relay 配置的 Rust 兼容路径保持不变。

## Alternatives considered

- **继续回退 Rust。** 可以兼容旧宿主，但会让已由 Go 编排的密钥串和 E2E 状态由另一套实现接管，因此没有采用。
- **复制 Rust E2E 驱动到 Go。** Go 已经通过 `E2ECodec` 持有纯数据驱动边界，复制协议会产生第二个 owner，因此没有采用。

## Consequences

WebDAV E2E 缺少 Engine 时稳定返回 `engine_unavailable`，不会调用 Rust。旧 relay 配置和已有 WebDAV Go codec 路径不变。

## Verification

新增测试覆盖缺少 codec 的 WebDAV E2E 请求，断言返回 `engine_unavailable` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
