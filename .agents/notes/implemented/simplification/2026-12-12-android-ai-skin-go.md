# Agent Note: Android AI 皮肤生成移除 JNI Rust 回退

Status: implemented

## Problem

Android AI 皮肤生成已经通过 `CoreJobClient` 调用 Go 的 `ai_skin_generate`，但 Core 任务连接、协议或轮询异常时仍调用 `NativeClient.aiSkinGenerate`。生成结果和进度因此可能在 Go job 与 Rust 任务之间切换，取消把手也无法保证只取消当前实现。

## Decision

Android `RustAccount.aiSkinGenerate` 只接受 Go Core job 的结果和进度事件。Core 任务不可用时抛出既有 `account_unavailable`，匿名账号注册、账号重试、任务取消和页面进度回调仍由 Android 宿主持有。Go 任务内部继续负责账号令牌、插画任务和清理。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续生成，但会让同一生成请求在两个任务 owner 间切换，可能产生重复插画任务和难以取消的旧任务。把账号会话、网络和插画任务生命周期整体迁入 Android 超出本切片范围，因此只收口 CoreJob 边界。

## Consequences

Android AI 皮肤生成的提案和进度固定由 Go Core 提供。Core 失联时页面沿用已有不可用提示和重试行为，不再静默切换到 Rust。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
