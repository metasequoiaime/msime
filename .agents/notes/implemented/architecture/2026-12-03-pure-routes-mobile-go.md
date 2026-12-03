# Agent Note: 移动端纯逻辑入口切到 Go

Status: implemented

## Problem

纯参数校验入口已经由 Go 实现，但 iOS 和 HarmonyOS 仍把 `host_capabilities`、`parse_surface_route`、`read_aloud_text`、翻译端点和语音参数校验交给 Rust。它们不读文件、不联网，也不调用平台 API，保留移动端 Rust owner 没有必要。

## Decision

这 8 个纯逻辑方法的默认 Go 路由扩展到 iOS 和 HarmonyOS，显式 `MSIME_CORE_ROUTE=<method>=rust` 回退保持不变。Host API 注册本身是全平台的，Go handler 只复用共享解析与校验代码，不增加移动平台实现。

## Alternatives considered

- **继续让移动端使用 Rust。** 会让相同请求在六个平台保留两套 owner，增加参数校验漂移，因此没有采用。
- **只扩展 `parse_surface_route`。** 其他 7 个方法同样无平台依赖，只切一个会保留不一致的移动边界，因此没有采用。
- **在 iOS/HarmonyOS 宿主中复制校验逻辑。** 这会把共享纯逻辑拆到原生宿主，扩大维护面，因此没有采用。

## Consequences

六个平台的纯逻辑入口默认统一由 Go 处理，仍可按方法显式回退 Rust。当前完成了路由表和主机端回归校验，未运行 iOS 真机、HarmonyOS 真机或移动原生宿主验收。

## 后续切片：偏好纯计算入口扩展到移动端

`default_preferences`、`text_trackpad_options`、`toggle_hotkey_chords` 和 `touch_quick_symbols` 已有完整的共享 Go 实现，输入只经过偏好类型、快捷键解析和符号归一化，不读文件、不联网、不调用平台 API。它们原先只在 macOS、Linux 和 Android 默认走 Go，iOS 与 HarmonyOS 仍回退 Rust；本切片把这四个入口扩展到 iOS 与 HarmonyOS，并保留逐方法 `MSIME_CORE_ROUTE=<method>=rust` 回退。`check_toggle_hotkey` 与上一切片一并纳入六平台路由断言。

`DefaultPreferences` 的平台差异已经由 `runtime.GOOS` 映射覆盖 Windows、macOS、Android、iOS 和 HarmonyOS，移动端扩展不改变默认值。新增移动目标路由回归和现有路由矩阵断言，桌面与 Android 的既有路径保持不变。

本机普通 `go test ./core/router ./core/svc` 通过。iOS 交叉测试需要外部 cgo 链接，本轮在本机未启动，随后一次 Linux 交叉构建因磁盘仅剩 357 MiB 失败；清理 Go 构建缓存后剩余约 17 GiB，仍低于仓库规定的新构建门槛，因此未把移动交叉构建写成通过。


## 后续切片：语音热词纯校正入口扩展

`voice_hotword_correct` 复用 `core/svc/pure.go` 的无状态 Go handler，只做请求大小、文本、热词条目和拼音边界校验，再调用共享 `core/providers/voice` 的纠错函数。它原先只在桌面和 Android 默认走 Go，本切片扩展到 iOS 与 HarmonyOS，保留逐方法 Rust 回退。

## 后续切片：语音热词纯校正入口扩展

`voice_hotword_correct` 复用 `core/svc/pure.go` 的无状态 Go handler，只做请求大小、文本、热词条目和拼音边界校验，再调用共享 `core/providers/voice` 的纠错函数。它原先只在桌面和 Android 默认走 Go，本切片扩展到 iOS 与 HarmonyOS，保留逐方法 Rust 回退。

本轮 `GOTOOLCHAIN=local go test ./core/router ./core/svc` 通过，移动交叉目标未在本机启动。
