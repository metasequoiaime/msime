# Agent Note: 迁移词库同步加密原语到 Go

Status: implemented

## Problem

Go 同步核心已有事件头和 payload 解析，但无法打开或生成 Rust 词库同步使用的 `v1.` XChaCha20-Poly1305 密文，完整远端事件流程因此没有密码学入口。

## Decision

增加 `DataKey`，按既有密钥串材料派生事件和检查点子密钥，使用固定 HKDF info、24 字节 nonce、AAD 和 base64url 无填充封装。引入设计已批准的 `golang.org/x/crypto`，版本固定为 `v0.59.0`。

## Alternatives considered

- **复制 Rust 密码实现或自写 XChaCha。** 会引入密码学实现风险，因此没有采用。
- **先接 WebDAV 再临时跳过解密。** 会让远端日志无法验证和应用，因此没有采用。

## Consequences

Go 同步包现在具备与 Rust 格式兼容的事件和检查点加解密基础，下一步可以接远端事件读取、AAD 校验和账本重放。
