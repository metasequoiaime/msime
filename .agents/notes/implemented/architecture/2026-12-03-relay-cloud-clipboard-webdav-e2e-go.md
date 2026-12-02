# Agent Note: 云剪贴板 WebDAV 端到端驱动迁到 Go

Status: implemented

## Problem

WebDAV 配置下，直连动作已经由 Go 处理，但列表、添加和设备管理仍整条进入 Rust。Go 进程已经注入与账号路径相同的 `E2ECodec`，继续让 WebDAV 独占 Rust 驱动会使同一个端到端协议在 Go 和 Rust 之间分裂。

## Decision

Go 复用现有 `E2ECodec` 的 sans-IO 驱动，通过 WebDAV `DictionaryStore.Exchange` 发送驱动生成的请求。`relay_cloud_clipboard` 在 WebDAV 配置下接管 `list`、`add`、`devices`、`approve`、`reject`、`remove` 和 `reset`，并在 `cloud-clipboard-relay.lock` 内完成密钥串读取、每步保存、请求发送和驱动恢复。密钥串仍保存为 `cloud-clipboard-relay-keystore`，`create_identity:false` 在没有本机身份或密钥串无法由 Engine 验证时返回 `clipboard_identity_missing`。

HTTP relay 继续使用原有 Bearer 传输，WebDAV 继续使用 Basic 鉴权和路径前缀。端到端驱动只处理协议状态，Go 不解释密文或设备密钥。直连动作、端到端动作和 Rust 显式回退共用同一把本机锁。

## Alternatives considered

- **继续让 WebDAV 端到端动作交给 Rust**：会让 Go 已有的 E2ECodec 和 WebDAV transport 只服务于账号路径，WebDAV 宿主仍依赖 Rust，因此没有采用。
- **在 Go 中复制端到端密码学协议**：会产生第二套加密实现，破坏 Engine 作为协议 owner 的边界，因此直接复用 `E2ECodec`。
- **不在整个驱动循环内持锁**：驱动会在多次请求间保存密钥串，释放锁会让另一个进程插入并覆盖身份或状态，因此锁覆盖完整驱动循环。

## Consequences

WebDAV 的云剪贴板端到端动作现在可以由 Go 完整运行，Rust 只在没有 Go `E2ECodec` 或显式回退时处理。Go 需要保持驱动 step 文档、密钥串文件名和 WebDAV transport 契约与账号路径一致。未改变 HTTP relay 或账号会话的凭据刷新逻辑。

验证覆盖合成 E2E codec 的启动、WebDAV 请求、恢复、密钥串落盘、现有直连动作和 Rust 回退边界。未运行完整 Rust/原生构建，未进行设备验收。

