# Agent Note: Android 词库快照待合并记录移除 JNI Rust 回退

Status: implemented

## Problem

Android 空闲词库快照处理在 `merge_pending_learning` 上已经优先调用 Go Core 的 `dictionary` 路由，但 Core 连接失败或返回非信封时仍会调用 `NativeClient.dictionary`。本地备份恢复留下的输入记录因此可能由 Rust 继续处理，和快照队列的 Go owner 不一致。

## Decision

待合并记录只交给 Go Core。连接、协议或业务失败沿用现有“下次空闲再试”的行为，不调用 JNI Rust，也不改变快照激活、文件保留和重试时机。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续合并，但会让词库版本和待合并记录在两个 owner 间切换。把 Android 空闲调度与本地词库文件操作迁入 Go 会跨越键盘会话生命周期和宿主目录权限边界，超出本片。

## Consequences

Android 快照 worker 的待合并记录只有 Go Core 一个业务 owner。Core 不可用时记录留在原处，后续空闲周期继续尝试，快照激活路径不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
