# Agent Note: 删除云剪贴板中继的无调用 Rust helper

Status: implemented

## Problem

`relay_cloud_clipboard` 仍保留一个 Rust helper，但动作校验后的操作集合已经完整覆盖直连 HTTP 和 Go E2E 两条分支。该 helper 没有可达业务输入，保留它会让代码表面上继续拥有一个不存在的 Rust owner。

## Decision

删除 `relayCloudClipboardRust` 及其调用。WebDAV 和 HTTP relay 分支遇到未覆盖操作时返回 `invalid_cloud_clipboard`，现有合法操作在进入该分支前都已被 Go handler 处理。缺少 `Network` 或 `E2ECodec` 的合法操作仍由对应 Go 分支返回明确的不可用错误。

## Alternatives considered

- **继续保留 helper 作为显式回退。** 这会掩盖动作枚举与处理分支失配，且当前校验器已经不允许合法操作落到这里。
- **让未覆盖操作重新调用 Rust。** 会恢复已收口的业务回退，无法证明 Go 的动作集合是闭合的，因此不采用。

## Consequences

中继入口不再携带无调用的 Rust 业务 helper。路由仍保留显式 Rust 选择能力的兼容层，但默认 Go handler 对所有合法动作拥有完整分派边界。
