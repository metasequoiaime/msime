# Agent Note: Android 按键音包移除 JNI Rust 回退

Status: implemented

## Problem

Android 按键音包目录和试听已经有 Go Core 的 `plugins`、`key_sound_pack` 路由，但页面在 Core 返回无效结果时仍调用 JNI Rust。

## Decision

按键音包目录和试听只接受 Go Core 的完整信封。Core 不可用时分别返回空列表或不播放，沿用现有页面容错。

## Alternatives considered

保留回退会让设置页和键盘可能看到不同的音包目录或样本路径。把资源校验复制到 Java 会产生第二个 owner，因此不采用。

## Consequences

Android 按键音包查询统一由 Go Core 提供，Core 失联时不会加载旧 Rust 返回的路径。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
