# Agent Note: Android OCR 模块校验移除 JNI Rust 回退

Status: implemented

## Problem

Android OCR 运行库打开前已经优先调用 Go Core 的 `resource_pack_verify`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.resourcePackVerify`。OCR 模块路径、摘要和只读校验因此可能由两个 owner 提供。

## Decision

OCR 模块校验只接受 Go Core 的完整信封。Core 连接、协议或业务失败统一按 `ocr_module_unavailable` 终止打开，不加载未经共享层校验的模块，也不调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续打开模块，但会绕过共享资源包 owner 的路径和摘要边界。把模块下载、校验和动态加载一并迁入 Go 会跨越 Android `DexClassLoader`、ABI 和只读文件限制，超出本片。

## Consequences

Android OCR 模块的校验只有 Go Core 一个业务 owner。Core 不可用时 OCR 面板保持不可用，模块加载和宿主文件安全检查不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
