# Agent Note: Android 输入方案插件目录移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入方案页的插件目录、导入和删除动作已经优先调用 Go Core 的 `plugins` 路由，但 Core 连接失败或返回非信封时仍调用 `NativeClient.plugins`。辅助码插件的目录和文件操作因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

输入方案页的 `plugins` 请求只接受 Go Core 的完整信封。Core 连接、协议或业务失败转为既有 JSON 异常，由调用方按原有空列表或失败提示处理，不再调用 JNI Rust。`host_capabilities` 的兼容读取不在本片中改变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续管理辅助码插件，但会掩盖 Go Core 接线问题并让目录、导入和删除的锁与校验跨 owner。把宿主文件选择器和 UTF-8 解码迁入 Go 会跨越 Android SAF 边界，超出本片。

## Consequences

Android 输入方案页的插件目录和操作只有 Go Core 一个业务 owner。Core 不可用时目录保持空、导入或删除沿用既有失败处理，宿主文件选择器和偏好写入不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
