# Agent Note: Engine 词库状态修订号 ABI

Status: implemented

## Problem

快照队列的本机版本仍通过 host-api Rust 导出计算词库日志修订号。Go 已经负责快照队列状态和桌面编排，但 Engine C ABI 没有提供这项只读能力，后续 Go 只能继续依赖 host-api 或复制 SQLite 扫描逻辑。

## Decision

在 Engine C ABI 追加 ABI 1.4 的 `msime_engine_dictionary_state_revision`，复用 `msime_engine::host::dictionary_state_revision` 的日志读取、上限校验和 SHA-256 framing。函数通过 `msime_engine_paths` 接收四个运行时根目录，返回库分配的十六进制修订号。Go binding 将它注册为独立 `dictionary_state` group，并由 `core/engine.Engine` 暴露窄包装。

ABI 1.1 的基础函数和 ABI 1.2、1.3 的 group 保持兼容。旧 ABI 1.3 库加载成功，但调用新 group 时返回 `StatusUnsupported`。

桌面 Go 快照适配器在 ABI 1.4 及以上持共享租约读取引擎修订号和激活回执。Go 以 `msime-host-dictionary-version-v1` 开头，依次将资源、用户数据、缓存、词库四个规范路径按「大端 u64 UTF-8 字节长度、路径字节」写入 SHA-256，再写入引擎返回的十六进制修订号文本。回执缺失时以 `legacy` 代替激活 UUID。路径规范化以 Rust `std::fs::canonicalize` 的字节为准，包括 macOS 卷上恢复的路径大小写和 Windows 的扩展路径前缀。

旧 Engine 由 host-api 返回原始摘要和代次，再由适配器构造队列标记。队列使用 `local-v1:<generation>:<digest>`，`snapshot_version` 接口依旧分别返回摘要和代次，见[快照版本移除 Rust 回退](2026-11-21-snapshot-version-fallback-removal.md)。

## Alternatives considered

- **继续从 host-api 读取修订号** — 可以避免 ABI 版本变更，但 Go 快照队列会长期依赖 host-api 私有入口，Engine 不能作为唯一词库数据所有者，因此没有采用。
- **在 Go 中直接打开 SQLite** — 会产生第二套 SQLite 连接和锁语义，违反 Go 不直接访问 Engine 数据文件的架构约束，因此没有采用。
- **一次性把完整 snapshot staging 和 activation 都塞进本次 ABI** — 需要同时冻结记录流、学习合并和目录交换协议，难以在没有设备验证时安全落地。本切片先追加可独立验证的只读函数。

## Consequences

- Go 现在有正式的 Engine 词库状态修订号入口，动态加载和静态 cgo binding 都已接线。
- ABI 1.4 起桌面进程加载时可省略 host-api 的快照版本符号。预览和持久版本每次各读一次 Engine 日志。此前 ABI 1.4 路径在 Rust 预览前也做了一次完整读取。
- Engine ABI 次版本升到 1.4，头文件和 pkg-config 版本同步更新。
- 初次远端同步曾因共享 Git 历史卡在 rsync，改用 `RBUILD_NO_GIT=1` 后已在 macOS 构建机通过 `cargo check -p msime-engine-capi` 和 `bash crates/engine-capi/tests/c-example.sh --update-header`。动态、静态、系统 SQLite 三种 C 示例均通过，cbindgen 生成头文件无漂移。实现中修正了 ABI crate 应调用根层 `msime_engine::dictionary_state_revision` 而非 host 门面的类型错误。
