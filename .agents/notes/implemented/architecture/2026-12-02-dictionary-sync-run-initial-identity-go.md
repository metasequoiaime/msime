# Agent Note: 词库同步网络运行首次身份迁到 Go

Status: implemented

## Problem

首次身份初始化已经在 `devices` 路由由 Go 完成，但后台或手动 `run` 在本地没有密钥串时仍会落到 Rust。这样不经过设置页的首次同步无法复用同一套 keyring genesis 和本地缓存写入。

## Decision

网络 `run` 在同步锁内发现状态缺失且允许创建身份时，复用 Go 的首次 keyring 初始化，写入本机密钥串和缓存，再用已批准身份创建初始同步状态。`create_identity:false` 不生成身份，继续走缺少身份或存储错误边界。`devices` 与 `run` 共用不持锁的初始化原语，由各自入口负责同步锁。

## Alternatives considered

- **让网络 `run` 继续回退 Rust 首次登记。** 这样设备页和后台同步会有两套 keyring genesis，可能生成不同设备或重复远端事件，因此没有采用。
- **在 `run` 中调用带锁的 `devices` 路由。** 两个入口共享同一把同步锁，嵌套调用会自锁，无法作为并发安全的复用方式，因此提取不持锁的初始化原语。

## Consequences

允许创建身份的首次网络同步现在可以在 Go 内完成身份、缓存和初始状态准备，后续沿用 Go 网络运行。只用已有身份的宿主不会创建新密钥，仍能报告身份缺失并等待用户登记。
