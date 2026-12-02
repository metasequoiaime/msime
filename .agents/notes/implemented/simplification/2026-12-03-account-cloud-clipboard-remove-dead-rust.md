# Agent Note: 删除账号云剪贴板直连动作的死 Rust 回退

Status: implemented

## Problem

`account_cloud_clipboard` 的 `session_store` 直连动作先经过固定动作校验和 `accountCloudClipboardDirectOperation` 分流。直连处理器仍保留一个处理未知动作的 Rust 分支，但未知动作在进入处理器前已经被拒绝，因此该分支不可达，保留它只会让已迁移的直连入口继续携带无效 Rust owner。

## Decision

删除直连处理器的 default Rust 分支和 `accountCloudClipboardRust` 辅助函数。动作白名单继续由入口统一维护，`delete`、`set_enabled`、`pin`、`set_retention`、`clear` 的 HTTP 行为不变。非直连 E2E 动作和显式整方法 Rust 路由不受影响。

## Alternatives considered

- **保留不可达分支作为未来动作保险。** 新动作必须先加入入口白名单和相应处理路径，隐藏回退会掩盖遗漏，因此没有采用。
- **在直连处理器内重新校验动作并保留 Rust。** 这会复制入口分流规则，增加两个动作表不一致的可能，因此没有采用。

## Consequences

当前账号云剪贴板直连动作的 Go owner 更明确，未知动作不能绕过入口进入 Rust。新增动作需要同时更新入口白名单和处理器，已有 E2E、网络缺失和 session_store 原语边界保持不变。
