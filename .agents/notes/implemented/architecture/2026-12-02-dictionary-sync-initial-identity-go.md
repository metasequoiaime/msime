# Agent Note: 词库同步首次设备身份迁到 Go

Status: implemented

## Problem

除 `restart` 外，`devices` 在没有本机密钥串时仍由 Rust 负责生成身份、登记设备、生成第一把密钥和写入 WebDAV 缓存，导致首次进入设置页仍启动 Rust。

## Decision

Go 在 `create_identity` 未明确关闭、同步配置有效且本机没有可用密钥串时，持有 `dictionary-sync.lock`，创建 keyring genesis，追加本机 `register` 和首个 `rotate` 事件，用本机公钥封装第一把 key，最后原子保存密钥串和缓存。初始化失败时不写入部分本地身份并保留 Rust 回退。

## Alternatives considered

- **先保存本机密钥串，再异步登记 WebDAV。** 进程中断会留下远端未登记的身份，下一次设备管理无法判断是否已初始化，因此没有采用。
- **把首次登记交给已有云剪贴板账号驱动。** 词库使用独立 WebDAV 路径和独立密钥空间，复用会串入账号剪贴板状态，因此没有采用。

## Consequences

首次 `devices` 请求在 Go 中完成身份初始化并返回设备投影，`create_identity:false` 仍禁止生成身份并保持原有短路。后续仍可继续收窄无法读取远端 keyring 时的 Rust 回退。
