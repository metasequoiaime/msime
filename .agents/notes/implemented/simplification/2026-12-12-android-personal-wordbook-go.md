# Agent Note: Android 候选生词本移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘候选菜单的 `personal_wordbook_add` 已经调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.personalWordbookAdd`。同一个候选写入因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go 路由接线问题也会被旧实现隐藏。

## Decision

候选加入生词本只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都按既有的 `无法加入生词本` 提示处理，不再调用 JNI Rust。异步队列、共享状态目录、候选释义与读音的请求形状以及成功提示保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续写入，但会让同一个词书目录的锁和合并规则在两个 owner 间切换并掩盖共享路由问题。把 Android 候选菜单、线程队列和提示展示一起迁入 Go 会跨越原生 View 与宿主生命周期边界，超出本片范围。

## Consequences

Android 候选生词本写入的业务来源固定为 Go Core。Core 不可用时不会从 Rust 继续写入，用户收到既有失败提示，之后可以重新打开菜单重试。无 `Context` 的其他宿主入口和词书文件格式保持不变。此前关于 Android 保留 JNI 回退的历史记录见 [`2026-11-19-personal-wordbook-add-go.md`](../feature/2026-11-19-personal-wordbook-add-go.md)，本片只收窄 Android 键盘入口。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
