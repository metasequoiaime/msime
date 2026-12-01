# Agent Note: 迁移词库同步初始状态生成

Status: implemented

## Problem

已有设备身份和派生密钥但缺少 `dictionary-sync-state` 时，Go 路由无法创建 Rust 兼容的初始状态，只能回退 Rust。

## Decision

增加 `NewStateBytes`，生成 format/device/keys 和空集合字段，密钥子字段按 Rust 的十六进制格式写入，并通过 Go loader 自校验。

## Alternatives considered

- **等待网络 pull 后再创建状态。** 没有本地状态就无法安全记录链位置和设备身份，因此没有采用。

## Consequences

首次接管可以在已有身份和派生密钥条件下先建立本地状态，后续网络轮次再从 WebDAV 定位共享日志。
