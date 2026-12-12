# Agent Note: Android 键盘按键音加载移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入法实际加载按键音包已经有 Go Core 的 `key_sound_pack` 路由，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

键盘按键音包加载只接受 Go Core 的完整信封。Core 不可用时放弃本次加载，保留当前无声或旧音效状态。设置页路径已在独立切片收口。

## Alternatives considered

保留回退会让设置页与输入法播放不同来源的样本路径。把音频资源校验复制到 Java 会产生第二个 owner，因此不采用。

## Consequences

Android 键盘实际播放的音包统一由 Go Core 选择，Core 失联时不会加载旧 Rust 路径。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
