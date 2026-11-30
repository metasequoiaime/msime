# Agent Note: Linux shell area 切到 Go 路由

Status: implemented

## Problem

Go 已经实现 Linux 打开目录、打开外部 HTTPS URL 和朗读文本的安全校验与平台调用适配，并通过注入式测试覆盖路径、URL、英文提取和失败码，但路由表仍把三个方法交给 Rust。

## Decision

在 Linux 上把 `linux.open_directory`、`linux.open_url` 和 `linux.read_aloud` 路由到 Go。真实 Router 入口测试只使用相对路径、不安全 URL 和非英文文本，确认 Go 响应与逐方法 Rust fallback，不执行 `xdg-open` 或 `spd-say`。保留 `MSIME_CORE_ROUTE=<method>=rust` 回滚开关。

## Alternatives considered

继续保留 Rust 会让已有 Go 安全校验闲置。用合法参数做 Router 测试会启动用户桌面程序或朗读进程，因此入口测试采用前置拒绝路径，具体系统调用继续由已有注入式 platform 测试覆盖。

## Consequences

Linux 设置进程的目录、URL 和朗读入口由 Go 负责，系统程序启动仍集中在 Go platform 适配器，异常时可逐方法回退 Rust。

## Verification

运行 Linux shell、platform、core/svc 和 core/router 的 Go vet、race 测试、路由生成测试及 Linux/Windows 交叉 vet。真实桌面程序启动未在 Router 入口测试中执行。
