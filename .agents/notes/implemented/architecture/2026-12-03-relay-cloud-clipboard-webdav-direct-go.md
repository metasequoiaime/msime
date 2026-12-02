# Agent Note: 云剪贴板 WebDAV 直连动作迁到 Go

Status: implemented

## Problem

WebDAV 配置下，`relay_cloud_clipboard` 的 `set_enabled`、`delete`、`pin`、`set_retention` 和 `clear` 仍把整次请求交给 Rust。它们只是固定路径的直连 HTTP 动作，不需要端到端驱动，但会让设置页的简单操作继续依赖 Rust。

## Decision

Go 在 WebDAV 配置有效且动作属于直连集合时，复用 `core/clipboard/webdav.DictionaryStore.Exchange` 发起请求，并在 `cloud-clipboard-relay.lock` 下执行。HTTP 状态和稳定错误码沿用 relay exchange，成功时保留原有动作返回值。列表、添加和设备管理仍由 Rust 端到端驱动处理。

WebDAV 直连与驱动共用同一把本机锁，避免直连动作和驱动同时访问密文日志或密钥串。Go 不读取、写入或解释 WebDAV 日志，完整虚拟中继状态仍由 Rust 持有。

## Alternatives considered

- **继续把所有 WebDAV 动作交给 Rust**：能保持旧边界，但固定直连动作无需驱动，设置页仍依赖 Rust 网络出口，因此没有采用。
- **把列表、添加和设备管理一起迁到 Go**：这些动作需要本机密钥串和端到端协议，当前 Go 没有等价的中继驱动 owner，因此保留 Rust。
- **不持有本机 relay 锁**：会让直连请求与驱动并发访问同一份 WebDAV 虚拟中继状态，可能破坏日志和身份一致性，因此复用现有锁。

## Consequences

WebDAV 的五个固定直连动作默认经 Go 网络出口完成，端到端动作后来由[云剪贴板 WebDAV 端到端驱动迁到 Go](2026-12-03-relay-cloud-clipboard-webdav-e2e-go.md)接管。完整日志协议仍由共享的驱动状态与 WebDAV transport 负责。后续迁移更多 WebDAV 动作时必须继续区分无状态直连与需要密钥串的驱动路径。

验证覆盖 WebDAV 直连清空、HTTP 请求路径、缺少 Network、既有 HTTP relay 动作和端到端动作回退。未运行完整 Rust/原生构建，未进行设备验收。

