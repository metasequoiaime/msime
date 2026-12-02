# Agent Note: 清理已迁移入口的死 Rust 辅助函数

Status: implemented

## Problem

账号聊天流、AI 皮肤任务和本地语音模型安装已经由 Go handler 完整处理，但三个文件仍保留只供 Rust 转发的辅助函数。仓库中没有调用方，这些函数和相关导入只增加迁移后的 owner 噪声。

## Decision

删除 `accountChatStreamRust`、`aiSkinJobRust` 和 `voiceLocalModelInstallRust` 及其专用导入。保留仍被实际调用的取消、脚本、Engine 和显式边界回退函数。

## Alternatives considered

- **保留辅助函数作为未来回退入口。** 没有调用方的函数不能提供显式路由回退，反而会让后续维护者误判当前 owner，因此没有采用。
- **顺手删除所有带 Rust 名称的函数。** 其中一部分仍承载取消、原生能力或 Engine 缺失时的兼容语义，会扩大行为变化范围，因此没有采用。

## Consequences

三条已迁移入口不再携带无调用的 Rust 转发代码，实际仍需兼容的 Rust 路径保持不变。以后删除某个 fallback 前仍需先确认仓库内没有调用方，并保留对应行为测试。
