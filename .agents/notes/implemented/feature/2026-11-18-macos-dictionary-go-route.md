# Agent Note: macOS 词库设置入口切到 Go 路由

Status: implemented

## Problem

macOS 的 `macos_hooks` area 已经实现 `dictionary.settings` 和 `dictionary.sync` 的 Go 包装。包装会把业务调用交给 Rust dictionary 方法，同时监视 quiesce lease 并在需要时通知输入法，但路由表仍把两个入口标成 Rust，Go 包装无法在生产路由中生效。

## Decision

把 `dictionary.settings` 和 `dictionary.sync` 标记为 macOS 专属 Go 路由。Go handler 继续通过 `Deps.Rust` 调用原有 dictionary 实现，保留 quiesce 监听和通知逻辑。Linux、Windows、Android 和 iOS 继续使用 Rust 路由。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。

新增真实 `router.New` 入口测试，使用数组参数验证默认 Go 路由在参数解码阶段返回 `dispatch_invalid_params`，再逐方法验证环境变量回滚到 Rust fallback。既有 `core/svc/macos_hooks_darwin_test.go` 继续覆盖 Rust 转发、通知和 lease 生命周期。

## Alternatives considered

继续使用 Rust 路由会绕过已经实现的 Go quiesce 包装。把两个方法切到所有桌面平台会让没有对应 macOS 通知语义的平台注册空 area，因此只覆盖 macOS。重写 dictionary 业务到 Go 会扩大本切片范围，现有包装已经保持 Rust dictionary 作为业务 owner，所以继续复用它。

## Consequences

macOS 设置进程进入 Go router 后，词库设置和同步入口先经过 Go 的参数与 quiesce 通知包装，再调用 Rust dictionary 实现。其它平台行为不变。完整 Rust/Go 差分回放仍需在 bridge oracle 重建后重跑。

## Verification

运行 macOS router/svc 测试、路由生成测试、Go vet、race 和 Linux/Windows 交叉 vet。真实 macOS 输入法通知只在已打包应用中启用，测试不触发系统通知。
