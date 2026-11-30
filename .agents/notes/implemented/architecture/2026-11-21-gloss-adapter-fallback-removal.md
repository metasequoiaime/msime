# Agent Note: 桌面释义适配器移除 Rust 回退

Status: implemented

## Problem

桌面 `candidate_gloss_request` 和 `translation_gloss_save` 已经有 host-api transport 的 Go 适配器，但 Go 路由在适配器未注入时仍把请求交给 `Deps.Rust`。这让已迁移的桌面入口继续依赖旧 settings-host 路径，也无法在启动接线缺失时区分适配器错误和 Rust 业务处理。

## Decision

两个桌面释义入口只使用各自的 Go 依赖。请求和资源边界仍在 Go 校验，适配器继续返回 host-api 的完整 envelope，Rust Engine 仍拥有词库读取、目录租约、过滤、格式化和原子写入。适配器未注入时统一返回 `engine_unavailable`，不读取 `Deps.Rust`。

## Alternatives considered

- **继续保留 Rust fallback** — 可以兼容没有 host-api 适配器的旧设置进程，但会掩盖桌面启动接线缺失，并使迁移入口长期依赖旧路由，因此没有采用。
- **在 Go 中复制释义存储和词库实现** — 可以移除 host-api 调用，但会复制 Engine 的缓存、词库优先级和持久化规则，因此没有采用。
- **扩展 Engine ABI 后再改路由** — 现有适配器已经覆盖桌面入口的完整批量契约，新增 ABI 不会改善此处的接线边界，因此没有采用。

## Consequences

桌面释义入口在 Go core 中拥有明确的适配器依赖，缺失接线会直接暴露为 `engine_unavailable`。移动宿主和没有注册这些桌面区域的调用方不受影响。回归测试确认两个入口在 Engine 缺失时不会调用 Rust，已有适配器测试继续验证 host-api 转发。
