# Agent Note: Android 云同步词库读写移除 JNI Rust 回退

Status: implemented

## Problem

Android 云同步和本地备份通过 `CloudSync.dictionaryValue` 导出词库快照、读取用户词数和恢复前状态。该 helper 已有 Go Core 的 `dictionary` 路由，但 Core 连接失败或响应不是完整信封时仍调用 `NativeClient.dictionary`，让同一份词库文件在两个 owner 间切换。

## Decision

词库快照和用户词数 helper 只接受 Go Core 的完整信封。Core 不可用时抛出 `IOException`，由现有云同步和本地备份错误处理接管。需要 Engine 的词库同步、快照激活和设备底层合同不在本片修改。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续导出或计数，但会掩盖 Go Core 接线问题并使读写锁跨 owner 竞争。把词库快照队列和 Engine 同步一起迁移会越过已有异步生命周期边界，因此不采用。

## Consequences

Android 云同步和本地备份的词库读取只有 Go Core 一个业务 owner。Core 失联时沿用调用方已有失败提示，不产生旧 Rust 结果。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
