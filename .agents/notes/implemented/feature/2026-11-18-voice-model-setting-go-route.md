# Agent Note: 语音本地模型字段校验迁到 Go

Status: implemented

## Problem

设置页在编辑本地语音模型镜像和路径时调用 `voice_model_setting_check`。Rust 入口只做共享偏好校验，不访问模型目录，但桌面设置调用仍依赖 Rust dispatcher。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `voice_model_setting_check`。Go 直接复用 `core/prefs.ValidModelMirror` 与 `core/prefs.ValidModelPath`，只返回请求中出现的字段，保留 64 KiB 请求上限和原错误文本。移动端继续由 Rust 处理。

## Alternatives considered

在 svc 中重写 URL 和路径规则会复制偏好边界并可能随设置校验漂移，因此复用已有偏好函数。只切换路由并调用 Rust 不会减少业务对 Rust dispatcher 的依赖，因此不采用。

## Consequences

桌面本地模型字段校验进入 Go，设置页与偏好加载使用同一套规则，入口不访问文件、网络或 Engine。

## Verification

svc 测试覆盖合法镜像/绝对路径和非法 HTTP/相对路径，router 测试覆盖桌面默认 Go 与单方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
