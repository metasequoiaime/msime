# Agent Note: iOS 语音本地模型字段校验迁到 Go

Status: implemented

## Problem

`voice_model_setting_check` 的 Go handler 已复用 `core/prefs.ValidModelMirror` 与 `core/prefs.ValidModelPath`，桌面已由 Go 处理，但 iOS 仍经 Rust dispatcher。iOS 设置页因此无法和桌面共用同一条字段校验路由。

## Decision

iOS 将 `voice_model_setting_check` 默认切换到 Go，Android 继续使用 Rust。路由列表扩展到 `darwin`、`linux`、`windows`、`android`、`ios`，保留 `MSIME_CORE_ROUTE=voice_model_setting_check=rust` 的逐方法回退。Go 只校验请求中出现的本地模型镜像和绝对路径字段，不访问文件、网络或 Engine。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免调整路由表，但会让相同的字段校验在 iOS 与桌面由不同 dispatcher 处理。一次性把 Android 也切换到 Go 会扩大本次平台范围，因此保留 Android 的 Rust 路由。

## Consequences

iOS 与桌面设置共用 Go 的模型镜像和路径校验逻辑，非法相对路径和不受支持的镜像格式仍返回原有布尔结果。Android 和 HarmonyOS 的现有路由行为不变，发生回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSVoiceModelSettingCheckRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
