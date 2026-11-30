# Agent Note: 移除待复习计数的 HostOptions handler 回退

Status: implemented

## Problem

`vocabulary_due_count` 的 Go 实现已经覆盖直接资源、可解析的 HostOptions 资源根和插件词书。请求同时提供 `resources` 与 `host_options`、HostOptions 不是有效 JSON 或资源根不是绝对路径时，handler 仍把请求转给 Rust。这样未定义或无效输入会绕过 Go 的 `invalid` 错误边界，也让正常桌面路由保留一条不必要的隐式跨语言路径。

## Decision

Go 直接拒绝所有不满足“恰好提供 `resources` 或有效 `host_options`”条件的请求，返回 `invalid`。HostOptions 解析、edition 资源更新记录和资源根校验继续复用现有 Go 实现。Rust 只保留 `MSIME_CORE_ROUTE=vocabulary_due_count=rust` 这条整方法显式回滚，不再由 `vocabulary_due_count` handler 按输入形状隐式调用。

## Alternatives considered

- **继续把无效 HostOptions 交给 Rust**：可以保留旧 dispatcher 的返回值，但会让 Go 路由对同一类错误保留第二套 owner，也无法确认无效请求不会进入后续资源读取。
- **删除整方法 Rust 回滚**：可以进一步缩短依赖，但会破坏迁移期间已有的逐方法恢复入口，因此不采用。

## Consequences

有效请求继续使用同一套 Go 进度、词书和资源根逻辑。歧义或不可解析 HostOptions 统一在 Go 返回 `invalid`，不再依赖 Rust caller。插件安装、删除和背单词写入动作的 Rust 边界不受这次收窄影响。

## Verification

服务测试覆盖同时提供两个资源来源、相对 HostOptions 资源根时返回 `invalid`，并用会 panic 的 Rust caller 证明 handler 不再隐式回退。现有直接资源、插件词书和 HostOptions 正常路径测试继续运行。

相关阶段性边界见[待复习计数入口迁到 Go](../feature/2026-11-19-vocabulary-due-count-go-route.md)和[插件词书读侧迁到 Go](../feature/2026-11-19-vocabulary-plugin-wordbook-go.md)。
