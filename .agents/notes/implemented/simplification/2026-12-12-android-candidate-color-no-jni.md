# Agent Note: Android 候选颜色移除无上下文 JNI 入口

Status: implemented

## Problem

候选选中文字颜色补丁已经由带 `Context` 的 Go Core 路径计算，但 `CandidateSelectedTextUpdate` 仍保留无上下文重载和 `NativeClient.candidateColorUpdate` 分支。仓库内没有调用方，继续保留会让已迁移的主题规则暴露第二个业务 owner。

## Decision

删除无上下文 `apply` 重载和 JNI 分支。真实候选颜色页面继续传入 `Context`，Core 返回非信封或调用失败时沿用 `candidate_color_update_failed`。

## Alternatives considered

保留无上下文入口可以给未知外部调用方留兼容面，但仓库内没有调用方，且会让设备和页面行为绕过 Go Core。把协议规则复制到 Java 会产生新的实现 owner，因此不采用。

## Consequences

Android 候选颜色更新只有 Go Core 业务入口，候选皮肤重置、偏好 CAS 和颜色解析保持不变。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
