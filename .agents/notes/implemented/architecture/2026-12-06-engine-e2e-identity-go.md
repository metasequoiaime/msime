# Agent Note: 引擎 E2E 身份检查迁到 Go

Status: implemented

## Problem

账号云剪贴板和自建中继的 Go 路由只需要检查不透明密钥串是否有效，以及保存新值时是否会覆盖另一台设备的身份。`core/engine.Engine` 原来把这两个无状态检查也转给 Rust 的 `msime_engine_e2e_keystore`，使不读文件、不联网的编码检查继续依赖 native engine。

## Decision

Go 在 `crates/engine-capi/go/e2e_identity.go` 中实现 clipboard 与 learning 两种密钥串的格式校验、密钥编号派生和设备身份比较。`core/engine` 与 iOS 传输都调用这个共享包级 API，保持 Rust 对无效存储身份、同一设备身份和不同设备身份的返回语义。解析只比较密钥串中的私钥材料，不为了检查身份生成公钥，因此不会把 X25519 库对特殊私钥字节的额外拒绝引入既有格式契约。

真正的端到端 sans-IO 驱动仍由 `E2EDrive` 调用 Rust。公共 C ABI 的 `msime_engine_e2e_keystore` 继续保留给外部嵌入者，`engine-go` 的同名 Library 方法也改为调用共享 Go 实现，内部 Go 路径不再使用 Rust 身份检查符号。

iOS 的静态宿主库仍只提供真正的 E2E 驱动，Go 账号路径的身份检查直接调用共享函数，宿主关闭时保持原有 `ErrClosed` 边界。

## Alternatives considered

- **继续让身份检查走 Rust**：改动最小，但无状态的密钥串检查仍阻断 Go 路由脱离 native engine，因此没有采用。
- **在 Go 中复制整个端到端驱动**：会复制密钥封装、设备批准和密文协议，形成第二个协议 owner。此次只迁移纯检查边界，驱动继续复用 Rust。
- **复用词库同步包的身份解析**：clipboard 与词库同步共用部分 `v1` 格式，但 learning 增加批准者和状态字段，且两种 key id 的 HKDF 标签不同。单独实现完整格式校验能避免把引擎协议耦合到词库同步服务包。

## Consequences

账号与自建中继的身份检查不再需要调用 Rust C ABI，Engine 对象即使没有加载库也能执行这两个纯数据方法。密钥串编码、冲突返回和错误域校验保持不变。端到端驱动、SQLite、资源数据库和平台宿主边界没有迁移，仍由 Rust 或宿主负责。

冻结的 `e2e-codec.json` 中 46 条非驱动身份用例由 Go 逐条回放，另有 clipboard、learning 的格式和冲突测试。未运行完整 Rust/native 构建，也未进行设备验收。

