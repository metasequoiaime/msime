# Agent Note: vocabulary.review 扩展入口迁到 Go

Status: implemented

## Problem

Go 已经负责 `vocabulary_review` 的背单词状态、导入、删除、作答和进度写入，但设置应用使用的 `vocabulary.review` 扩展入口仍由 Rust 解析 `host_options`，再把资源目录和桌面插件目录交给同一套词书逻辑。这样同一功能还保留一份 Rust 路由边界，路由切换也没有覆盖设置应用实际调用的方法名。

## Decision

`vocabulary.review` 在 macOS、Linux、Windows 和 Android 默认由 Go 处理。Go 严格读取绝对的 `host_options` 文件，拒绝符号链接、非普通文件、超过 2 MiB 的文档和非对象 JSON，并删除宿主写入但扩展不接受的 `candidate_skin_catalog` 字段。文档中的 `resources` 必须是绝对路径，Go 使用它的父目录作为内置词书根，与 Rust 的 `bundled_resource_root` 一致。桌面平台把 `<directory>/plugins` 作为插件词书目录，Android 不读取插件目录。动作校验、错误码、状态组装和文件写入复用 `core/vocabulary` 与现有 `vocabulary_review` 服务，未知动作返回 `dispatch_invalid_params`。直接入口的 handler 回退清理见 [移除背单词入口的 Rust handler 回退](../simplification/2026-11-21-vocabulary-review-remove-rust-handler-fallback.md)。

## Alternatives considered

- 只把 `vocabulary.review` 路由改成 Go，并在新入口复制一套动作分发。这样可以少改现有服务，但会让参数校验、错误映射和背单词状态再次分叉，导入或进度修复后两条入口可能出现不同结果。
- 让扩展入口继续调用 Rust，只迁移 `host_options` 读取。这样改动更小，但设置应用实际使用的背单词动作仍没有进入 Go，无法完成这块核心迁移。
- 直接复用普通 `ReadHostOptions`。它的文件大小上限和对象校验与扩展入口不同，且会接受相对路径和符号链接，不能保持扩展的边界。

## Consequences

- 设置应用的背单词扩展入口与直接 `vocabulary_review` 入口共用 Go 状态和动作实现。

直接入口未知动作的回退清理见 [移除背单词入口的 Rust handler 回退](../simplification/2026-11-21-vocabulary-review-remove-rust-handler-fallback.md)。
- `host_options` 的资源目录解析、桌面插件目录选择和扩展错误边界由 Go 维护。
- 网络、引擎和输入法宿主没有新增依赖，原有 Rust 回退仍可通过路由环境开关保留。
- 本切片不涉及界面或设备行为，没有新增真机验收。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `go test -race ./core/svc ./core/router/...`
- `go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
