# Agent Note: 词库更新本地状态与配置先迁到 NSGo

Status: implemented

## Problem

`dictionary` 请求中的 `updates` 同时承载本地状态读取、自动更新配置和联网更新。原实现把这些动作统一交给 Rust，导致设置宿主仍需经过 Rust 才能读写最小的本地状态契约，也使后续把联网任务迁到 NSGo 时缺少清晰的边界。

## Decision

NSGo 在 `core/svc/dictionary_updates_local.go` 接管 `updates` 的 `status` 与 `configure`。`dictionary` 和 `personal_dictionary` 两个宿主入口都调用这一份实现，避免移动端设置页继续绕过 Go 路由。它复用 `dictionaryHostOptions` 的严格 Host API 解码，要求绝对的 `preferences_directory`，把状态根固定为 `<preferences_directory>/dictionary-updates`，并通过 `storage` 完成符号链接拒绝、私有文件读取、私有目录创建和原子替换。

状态文件沿用 Rust 的 `UpdateStatus` 字段和 2 MiB 上限。缺少状态文件时返回随应用安装的版本和默认启用配置。配置文件沿用 `{enabled: bool}`，缺少或损坏时按 Rust 的默认配置启用自动更新。未知命令返回未处理，由现有 Rust 路由继续负责 `rollback`、`check` 和 `automatic`。

写入 JSON 使用 `core/base/sjson`，读取使用仓库的 serde 解码器和 `storage.OpenPrivateFile`。测试覆盖默认状态、配置持久化、相对路径、符号链接以及未知命令的 Rust 回退。

## Alternatives considered

继续把 `status` 和 `configure` 留在 Rust 的改动最少，但会让本地文件状态和联网任务保持一个不可拆分的边界，后续迁移难以逐步验证。一次性迁移 `rollback`、`check` 和 `automatic` 可以减少路由切换次数，但会同时复制资源选择校验、跨进程锁、后台任务和网络下载，无法在这一片中完成等价验证，因此保留 Rust 作为明确的后续切片。

## Consequences

设置页面读取和写入本地更新状态时不再依赖 Rust caller，Go 与 Rust 共用相同的状态文件格式和安全存储规则。联网检查、资源代次安装、回滚和旧代次回收仍由 Rust 执行，直到各自迁移并通过针对性的差分测试。分类清单只声明 `status/configure` 已迁移，没有把 `updates` 整体标为完成。

