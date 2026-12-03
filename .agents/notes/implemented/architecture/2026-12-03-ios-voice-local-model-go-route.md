# Agent Note: iOS 本地语音模型入口迁到 Go

Status: implemented

## Problem

iOS 的本地语音模型清单、安装、取消和删除已经有 Go handler，且 iOS C ABI 复用相同的请求与取消协议，但 dispatcher 仍把这四个入口留在 Rust。iOS 设置页因此无法使用 Go 侧的目录校验、任务登记和本地模型生命周期。

## Decision

`voice_local_models`、`voice_local_model_install`、`voice_local_model_cancel` 和 `voice_local_model_remove` 在 iOS 默认由 Go 接管，HarmonyOS 继续使用 Rust。四个入口的路由表统一扩展到 `darwin`、`linux`、`windows`、`android`、`ios`，保留 `MSIME_CORE_ROUTE=<method>=rust` 的逐方法回退。安装入口通过 `job.start` 暴露现有的可取消 Go 任务，查询和删除继续复用现有的绝对路径与模型清单校验。

## Alternatives considered

继续让 iOS 走 Rust 可以避免调整路由表，但会使同一套 iOS C ABI 在查询、安装、取消和删除之间继续跨越两个实现，无法验证 Go handler 在 iOS 上的完整生命周期。一次性把 HarmonyOS 也切到 Go 会扩大宿主差异和设备验证范围，因此保留 HarmonyOS 的 Rust 路由。

## Consequences

iOS 的本地模型操作与 macOS、Linux、Windows、Android 共用 Go handler 和单方法回退开关。Go 路由测试覆盖 iOS 的四个入口、安装任务入口及逐方法 Rust 回退。HarmonyOS 的路由行为不变，后续迁移仍需单独补齐宿主验证。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSVoiceLocalModelRoutesUseGoAndCanRollBack -count=1 -v`
- `git diff --check`
- `npm run verify-notes`
