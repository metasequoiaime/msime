# Agent Note: 剩余 Rust dispatcher 入口接入 Go 路由边界

Status: implemented

## Problem

路由表中最后一组 Rust 入口仍绕过 Go 核心，包括 AI 皮肤任务、云词库、社区、WebDAV 词库同步、自建云剪贴板中继和鸿蒙用户词条镜像。这样 Go dispatcher 的方法描述和请求边界无法覆盖这些宿主入口，显式回退也不能按方法统一验证。

## Decision

Go 注册并接管 `ai_skin_cancel`、`ai_skin_generate`、`ai_skin_job`、`cloud_dictionary`、`community`、`dictionary_sync`、`relay_cloud_clipboard`、`relay_cloud_clipboard_exchange` 和 `user_words_mirror`。每个入口保留 Rust dispatcher 的 wire shape、job、store、取消目标、请求大小上限和错误码边界。`user_words_mirror` 的寄存器、合并、持久化和 Engine 适配已迁入 `core/userwords` 与 `core/svc/user_words_mirror.go`，没有个人词库引擎时仍保留逐方法 Rust 回退；其余入口的业务网络、账号会话、WebDAV 调度和中继身份仍由现有 Rust 实现提供。

路由表把这些入口标为六平台 Go 路由，并保留 `MSIME_CORE_ROUTE=<method>=rust` 的逐方法回退。后续迁移实际业务时复用这些入口和测试，不再新增第二套路由边界。

## Alternatives considered

- **直接在 Go 中复制九个业务实现。** 这会同时复制账号会话、网络协议、Engine 租约、WebDAV 后台任务和中继密钥串，无法在同一片改动中证明存储与协议字节兼容，因此没有采用。
- **继续把入口固定在 Rust。** 这样 Go 核心仍不能完整描述和验证所有 dispatcher 入口，也无法逐方法回退，因此没有采用。

## Consequences

生产默认调用先经过 Go 路由，Rust 仍是剩余业务的 fallback owner。请求错误和缺少 fallback 的 Go envelope 已有合成测试，方法描述和六平台路由表同步更新。`dictionary_sync` 的必填字段、绝对账号目录、action 枚举、动作字段和请求大小边界也在 Go 路由先行校验，再交给 Rust 的 WebDAV 业务实现。完整 Rust 业务删除、dictionary_sync、community、Engine 其他迁移和真实网络或设备验收仍属于后续工作。
