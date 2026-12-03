# Agent Note: iOS telemetry consent 路由迁到 Go

Status: implemented

## Problem

Go 已实现 `telemetry_consent` 的本地同意状态读取和写入，iOS 仍通过 Rust dispatcher 调用。该入口只依赖共享状态目录，不依赖桌面宿主能力。

## Decision

iOS 将 `telemetry_consent` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 继续使用 Rust。保留 `MSIME_CORE_ROUTE=telemetry_consent=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会让隐私同意状态在同一产品的不同平台使用两套实现。迁移其他 telemetry 入口会扩大范围，因此本切片只迁移用户同意状态入口。

## Consequences

iOS 的 telemetry consent 使用 Go 的本地状态存储。Android 和其他尚未迁移的 telemetry 入口行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestTelemetryConsentRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
