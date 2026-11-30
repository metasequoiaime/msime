# Agent Note: macOS 应用信息查询切到 Go 路由

Status: implemented

## Problem

Go 已经移植 macOS `application_info` 和 `application_names`，包括 bundle 标识、显示名、数量和长度边界，并通过合成 bundle 与查找器测试覆盖行为，但路由表仍把两个方法交给 Rust。

## Decision

在 macOS 上把 `macos.application_info` 和 `macos.application_names` 路由到 Go。真实 Router 入口测试只发送相对路径和错误类型参数，确认默认 Go 路由和逐方法 Rust fallback，不读取真实应用目录或应用名称。其它 macOS 方法仍保留 Rust，直到各自的系统输入源、defaults 或 System Settings 边界完成切换。

## Alternatives considered

继续保留 Rust 会让已有 Go bundle 适配器闲置。用真实应用路径作为 Router 测试会依赖机器安装的软件并暴露环境差异，因此采用参数拒绝路径，合成 bundle 行为继续由 svc/platform 测试覆盖。

## Consequences

macOS 设置进程的应用规则查询由 Go 处理，真实 bundle 查找仍封装在现有平台适配器中，问题时可逐方法回退 Rust。

## Verification

运行 macOS svc/platform 相关测试、core/router 的 Go vet/race、路由生成测试及 Linux/Windows 交叉 vet。真实应用查找未在 Router 入口测试中执行。
