# Agent Note: 恢复 Android 账号昵称 JNI 冒烟契约

Status: implemented

## Problem

移除无上下文账号昵称 JNI 入口时，只检索了产品 Java 调用方，遗漏了设备冒烟 `AccountNameChecks` 对 `NativeClient.accountName` 和 `accountNameRaw` 的反射验证。这样会让设备测试在运行时找不到方法。

## Decision

恢复 `AccountNamePolicy.present(String)`、`NativeClient.accountName` 和 `accountNameRaw`。带 `Context` 的产品路径仍继续使用 Go Core，JNI 入口保留为设备冒烟和底层合同验证使用。

## Alternatives considered

把设备冒烟改成 Go Core 只读测试可以消除这份 JNI 合同，但会扩大本次修复到设备测试和宿主启动路径，且底层 JNI 合同仍需要独立迁移设计。因此先恢复已删除的合同，后续单独处理测试和底层边界。

## Consequences

Android 账号昵称的产品调用仍由 Go Core 提供，设备冒烟继续能验证 Rust JNI 的底层合同，迁移不会以删除验证覆盖为代价。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、账号昵称路由静态检查、`python3 scripts/test-go-no-sqlite.py`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1` 和对应 `go vet`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
