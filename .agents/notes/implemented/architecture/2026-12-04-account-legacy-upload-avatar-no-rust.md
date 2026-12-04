# Agent Note: 账号旧目录头像上传无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `upload_avatar` 已由 Go 负责头像文件路径、大小和格式读取。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用本地校验，旧目录请求会回退 Rust。

## Decision

带目录会话、没有 `session_store`、操作为 `upload_avatar` 的无网络请求先校验 action 并调用 `account.ReadAvatarUpload` 读取本地头像。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。非法路径或文件返回现有 Go 错误，所有结果都不调用 Rust。网络可用时继续使用现有 Go 上传路径。

## Alternatives considered

- **继续让旧目录头像上传回退 Rust。** 会使 Go 文件读取边界只覆盖当前目录。
- **无网络时跳过文件读取直接返回不可用。** 会让非法路径和过大文件绕过本地校验。
- **复制旧目录头像读取。** 会重复文件大小和格式规则，因此复用统一读取函数。

## Consequences

旧版本账号目录的头像上传在无网络时由 Go 进行本地校验并接管旧会话，但不会写远端头像。网络可用时的上传和资料刷新行为保持不变。

## Verification

服务测试使用合成 PNG、旧目录会话和 Rust recorder，覆盖合法文件返回 `account_unavailable`、会话移动、旧文件移除、相对路径返回 `account_invalid` 以及 Rust caller 未被调用。
