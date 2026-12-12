# Agent Note: Android 本地语音模型移除 JNI Rust 回退

Status: implemented

## Problem

Android 本地语音模型的目录读取、安装和删除已经有 Go Core 路由，但真实 `Context` 路径在 Core 失败时仍回退到 `NativeClient`。模型目录、下载发布和删除操作因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

真实 `Context` 路径的模型读取、安装和删除只接受 Go Core 响应。Core 连接、协议或业务失败统一返回 `local_model_unavailable`，保留既有安装队列、进度通知、取消和本地文件测试入口。取消正在运行的 Core 作业仍使用 `CoreJobClient.Call`，无 Core 作业时的兼容取消入口不在本片改变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续处理大文件，但会让模型校验、发布和目录锁在两个 owner 间漂移。把 Android 下载进度、SAF 导入和前台服务队列迁入 Go 会跨越 Android 生命周期和文件权限边界，超出本片。

## Consequences

Android 设置页的本地语音模型业务只有 Go Core 一个 owner。Core 不可用时模型操作明确失败，已下载文件和偏好不会被第二个实现接管。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
