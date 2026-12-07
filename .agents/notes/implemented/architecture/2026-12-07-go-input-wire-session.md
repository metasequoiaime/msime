# Agent Note: 桌面 Go core 输入会话 wire 接缝

Status: implemented

## Problem

`core/input.Registry` 已经统一了 Go 输入会话 owner，但 `msime-core` 的 wire 服务还没有实际入口。没有这一层，Registry 只在库内可用，桌面宿主仍不能通过 Go core 创建和驱动输入会话。

## Decision

桌面 `msime-core` 注册二十个 Go-only 方法，并通过 `input_session_nine_key` 传递九键的 `op`、`generation`、`index` 和 JSON 参数。新增 `input_session_candidate`、`input_session_candidates` 和 `input_session_select_edge` 读取或编辑候选，代次校验继续交给 Engine。`input_session_typing_effect` 直接调用 Go owner 的纯状态反馈入口，`input_session_set_tables` 交给 Engine 做 G5 严格解码和热替换，`input_session_reload` 交给 Engine 做偏好文档校验和目录重读。创建请求携带 `host_json`，会话编号由 `input.Registry` 管理，按键、命令、选择、模式和焦点结果由 Go 绑定类型投影为 wire JSON，视图、事件和 G2 结果沿用 Engine 返回的 JSON。Core 关闭时调用 `Registry.CloseAll`，关闭失败的会话保留在 Registry 中。

这些方法只在独立桌面 `msime-core` 注册，不加入跨平台 `core/svc` 或全局 router。`core/svc` 必须保持移动端不加载 `engine-go` 的依赖边界，桌面服务接线因此留在 `cmd/msime-core`。平台宿主接入和完整 G1/G2 wire 协议继续拆成后续切片。

## Alternatives considered

把输入方法注册进 `core/svc` 和全局 router 可以让所有 Go 服务共享协议，但会把 `engine-go` 和 native loader 带入 Android 等不支持该依赖的服务，违反现有平台边界，因此不采用。

让宿主继续直接调用 `engine-go.InputSession` 可以少写一层 wire，但会绕过会话编号、统一关闭和 Core 生命周期，不利于后续移除 Rust host-api，因此不采用。

## Consequences

桌面 Go core 已能通过会话编号完成创建、按键、视图读取和关闭，且 Core 关闭时会清理输入会话。当前协议只覆盖最小 G1 子集，候选、模式、焦点、G2 操作和真实平台宿主仍需后续接线。实际组字、候选算法和词库仍由 `libmsime_engine` 执行。
