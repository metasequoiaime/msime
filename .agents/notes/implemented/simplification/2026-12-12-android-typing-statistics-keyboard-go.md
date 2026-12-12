# Agent Note: Android 键盘打字统计移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入法进程的打字统计记录、刷新和开关读取已经调用 Go Core，但请求异常或返回非信封时仍调用 `NativeClient.typingStatistics` 和 `NativeClient.typingStatisticsEnabled`。同一份统计状态因此可能在 Go 和 Rust 两个业务 owner 之间切换，Core 接线问题也会被旧实现隐藏。

## Decision

输入法进程的打字统计请求只接受 Go Core 的结果。记录请求的非信封结果转换成 `typing_statistics_unavailable` 错误信封并按既有失败路径处理，刷新请求忽略 Core 错误，开关读取在异常或非信封时按关闭处理。JNI Rust 不再作为这些入口的运行时回退，统计队列、隐私门禁和目录选择保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续记录或展示旧统计，但会让同一目录的锁和统计文档在两个 owner 间切换并掩盖共享路由问题。把统计队列、隐私判断和文件写入一次迁入 Go 会跨越键盘生命周期与异步线程边界，超出本片范围。

## Consequences

Android 输入法进程的打字统计业务来源固定为 Go Core。Core 不可用时不会从 Rust 继续写入，统计开关保持关闭，已有计数不会因一次刷新错误被误报为成功；下一个编辑器或后续队列请求可以再次尝试。无 `Context` 的兼容入口和其他平台不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
