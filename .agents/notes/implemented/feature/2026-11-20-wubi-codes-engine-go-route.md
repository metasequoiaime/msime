# Agent Note: 五笔查码经 Engine ABI 接入 Go

Status: implemented

## Problem

设置页的 `settings_dictionary` 已经由 Go 路由承接，但 `wubi_codes` 仍把整个请求交给 Rust。五笔码表属于 Engine 的只读数据，Go 不能直接打开 Engine SQLite，也不能为了查码取得词库维护租约。

## Decision

Engine C ABI 新增 1.13 的 `msime_engine_wubi_codes`，输入现有四个运行时根目录和查码文本，返回与旧 `wubi_codes` 操作相同的 JSON。实现复用 Engine 的 `wubi_code_lookup` 和只读布局选项，保持 86、98、新世纪码表、整段词、去重字符和截断语义。

Go `engine` binding、设置服务和 settings-nsgo host-api 适配器接入这个函数。`settings_dictionary`、六平台 `dictionary` 以及 macOS 的 `dictionary.settings` 仅在请求是合法的 `wubi_codes` 且 Engine 适配器可用时由 Go 直接回答，列表、编辑、导入、重置、快照和其它动作继续调用 Rust。这样 Go 接管了真实的只读查码逻辑，Engine 仍是词库数据的唯一所有者。

既有查码行为和设置页协议见[五笔反查行为笔记](2026-10-11-wubi-reverse-lookup.md)。

## Alternatives considered

直接在 Go 中读取 `msime-wubi.db` 的实现最短，但会绕过 Engine 的资源代次选择、路径约束和唯一数据所有者边界，因此不采用。新增独立的 `msime_client_wubi_codes` C 入口可以减少请求分发，但会让各平台再接一套 JNI、NAPI 和原生桥，现有 `settings_dictionary` 已经覆盖设置页查码，因此不采用。

## Consequences

桌面设置应用的五笔查码不再经过 host-api Rust 分发，旧请求的其它词库动作没有改变。ABI 1.12 及更旧的 Engine 镜像不包含该函数，Go binding 会报告不支持并回退 Rust。新增 ABI 版本和生成头文件需要同步发布包版本元数据及 C 示例门禁。

## Verification

Go `core/svc`、`core/router`、`core/engine` 测试通过，并覆盖 macOS `dictionary.settings` 的入口。远端 macOS 的 Engine CAPI 构建、cbindgen 头文件生成、C/C++ 头文件编译、动态/静态/系统 SQLite 三种 C 示例通过，输出 ABI 1.13。完整 Go race、vet、全量测试和 PR 更新均已完成。settings-nsgo 的全量 shell 测试仍有既有 `host_paths_unavailable` 初始化夹具和 revision 夹具失败，受影响的 `internal/rust` 测试通过。
