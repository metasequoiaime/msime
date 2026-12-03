# Agent Note: Engine 只读词库列表接入 Go 路由

Status: implemented

## Problem

`dictionary` 的 `list` 由 Rust host-api 直接调用 Engine，并根据启用方案决定主词库是否存在，再持有只读词库租约。现有 `msime_engine_user_dict_list` 固定按完整主词库读取，无法复现精简 edition 或没有主词库的代次。直接复用它会改变可见词条范围。

## Decision

Engine C ABI 追加 1.14 的 `msime_engine_dictionary_request`。请求携带四个运行时根目录和启用方案，Engine 构造与 HostOptions 方案集合一致的 `EngineOptions`，取得共享 `DictionaryAccess` 租约后调用 `dictionary_entries` 或 `dictionary_entries_for_kind`。当前 ABI 首个切片支持 `list` 的空查询分页和可选 `kind`，筛选、`user_only` 和其他操作返回 `UNSUPPORTED`。

Go binding、`core/engine.Engine` 和 `core/svc` 复用同一边界。`dictionary` 仅在完整 edition、无筛选且注入了该 Engine 能力时由 Go 回答，其他 edition、移动宿主、筛选和 Engine 错误继续回退 Rust。这样保持了启用方案、维护忙和词库排序由 Engine 负责。

## Alternatives considered

- **直接复用 `msime_engine_user_dict_list`。** 接口改动最小，但它固定主词库可用，无法表达 HostOptions 的启用方案和代次语义，精简版本会显示本不应出现的词条。
- **在 Go 中读取 Engine SQLite。** 可以避免新增 ABI，但会绕过 Engine 的租约、日志解析和排序，违反词库数据只由 Engine 持有的边界。
- **一次实现所有 dictionary 操作。** 覆盖面更大，但导入、快照、资源浏览和同步各自需要不同的 Engine 与网络边界，无法在同一切片中验证完整契约。

## Consequences

ABI 1.14 的动态和静态 Go binding 具备正式函数分组，C 头文件、pkg-config 版本和 C 示例已同步到 1.14。桌面完整 edition 的无筛选词库列表减少一条 Rust host-api 路径，其他操作仍保留逐请求回退。后续 G8 可在同一请求边界上增加查询筛选、count、export、resource browse 和编辑操作。

2026-11-21 起，已符合当前 G8 列表契约的请求在 `DictionaryRequestEngine` 缺失或调用失败时不再隐式回退 Rust，详见[词库列表移除 Rust 回退](2026-11-21-dictionary-list-fallback-removal.md)。筛选、其他操作和非完整 edition 的过渡边界仍按本篇记录保留。

[个人分页契约修正](2026-11-22-dictionary-personal-page-go-contract.md)进一步覆盖各 edition 和空查询 `user_only`：Go 严格校验完整 HostOptions，为个人行补来源，并封闭底层错误。普通快捷短语列表含内置行，不能由本篇的个人页原语回答，继续保留 Rust 边界；ABI 1.14 原语本身不变。

[ABI 1.19 读取编排](2026-11-22-dictionary-read-go-orchestration.md)补齐内置页、资源页和导出页，Go 接管完整列表的分流与扫描、浏览和导出文本。这些入口不再使用本篇的 Go 适配器，原 ABI 1.14 符号继续兼容旧调用方。

## iOS 宿主接线

iOS 的 `dictionary` 路由已经默认由 Go 分发，但移动宿主没有桌面进程里的 `query.Engine` 对象。新增 `DictionaryRequestJSONEngine` 窄边界，保留完整 `{options, action}` JSON，直接调用 `msime_client_dictionary`，因此列表、浏览、导出和计数沿用 Engine 的 HostOptions、词库租约和错误契约。Go 不重建移动宿主选项，也不复制 Engine 的读取规则；写入、学习和快照动作继续按原有分流处理。

该接线只扩展 iOS，桌面仍使用进程内 `query.Engine`，Android 不改变现有路由。ABI 返回空指针时 Go 报 `engine_unavailable`，返回的 Host API envelope 原样交给 Go 路由调用方。
