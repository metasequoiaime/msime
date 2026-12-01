# Agent Note: 词库 WebDAV 探测协议迁到 Go

Status: implemented

## Problem

`dictionary_sync` 的 `probe` 仍把网盘探测整体交给 Rust。云剪贴板已有 Go WebDAV 探测器，但直接复用它会把探测目录写到 `msime-clipboard/`，无法证明词库密钥串使用的独立远端根目录。

## Decision

Go 新增独立的 `ProbeDictionary`，在 `msime-dictionary/` 下创建并探测 `keyring/`，沿用现有 `netx.Service`、Basic 鉴权、请求超时、限流退避、独占创建、目录列举和错误分类。`dictionary_sync` 的 `probe` 动作在 Go 路由先严格解析并直接执行，其他同步动作继续交给 Rust。探测通过且 `trust_remote` 为真时，Go 在 `dictionary-sync.lock` 和 `cloud-clipboard-relay.lock` 下清除远端 ledger、待发送操作、应用游标、回退保护和旧 WebDAV 缓存，同时保留设备身份、密钥和调度字段。

## Alternatives considered

- **直接调用云剪贴板 `Probe`**。实现最短，但会探测错误的远端根目录，无法保证词库和云剪贴板的密钥串空间隔离，因此没有采用。
- **把完整词库 WebDAV 同步一起迁到 Go**。需要复制密钥串、事件日志、HLC、合并和 Engine 租约，超出探测动作的边界，因此没有采用。

## Consequences

词库探测请求不再因正常网络服务缺失而隐式调用 Rust，Go 与 Rust 使用相同的稳定错误码分类。探测失败不会修改本地同步状态，成功后的 `trust_remote` 状态清理只重置远端状态字段，不删除本机设备身份或密钥。合成 WebDAV 服务覆盖了 keyring 根目录和竞争创建路径，本地状态测试覆盖字段保留和缓存删除。

相关协议实现见[云剪贴板 WebDAV 探测实现](2026-11-20-cloud-clipboard-webdav-probe-go-implementation.md)和[剩余 Rust 路由边界](2026-11-21-final-rust-route-go-boundaries.md)。
