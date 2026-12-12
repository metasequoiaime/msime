# Agent Note: Android 账号对话移除 JNI Rust 回退

Status: implemented

## Problem

Android 流式账号对话已经通过 `CoreJobClient` 调用 Go 的 `account_chat_stream`，但 Core 连接、任务协议或轮询异常时仍把同一请求交给 `NativeClient.accountChatStream`。增量内容和取消状态因此可能在 Go job 与 Rust 流之间切换。

## Decision

Android `RustAccount.chatStream` 只接受 Go Core job 的结果和增量事件。Core 任务不可用时抛出既有 `account_unavailable`，由页面按原错误路径处理。任务取消把手、请求登记、增量回调和 `account_chat_cancel` 保持不变，Go 的 `session_store` 仍可通过现有宿主会话原语访问。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续生成回复，但会让同一对话在两个任务 owner 间切换，旧流也可能继续产生增量。把账号会话存储、网络传输和取消生命周期整体迁入 Android 超出本切片范围，因此只收口调用边界。

## Consequences

Android 真实账号对话的业务结果和增量来源固定为 Go Core。Core 失联时页面显示已有不可用错误，用户可以重新发起对话，不会静默切换到 Rust。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
