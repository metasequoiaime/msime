# Agent Note: 移动端翻译与 AI 响应解析迁到 Go 路由

Status: implemented

## Problem

`format_translation_gloss`、`parse_ai_response`、`parse_ai_translation_response`、`parse_custom_translation_response`、`parse_niutrans_translation_response` 和 `parse_tencent_translation_response` 已有 Go handler，但 iOS 与 HarmonyOS 仍把这些无网络、无持久化的解析调用交给 Rust。移动端因此还不能使用已经在桌面和 Android 验证过的 Go 业务实现。

## Decision

这六个纯解析方法在 `core/router/routes.json` 中统一扩展到六个平台，生成表由 `go generate ./core/router` 更新。移动端默认调用 Go handler，`MSIME_CORE_ROUTE=<method>=rust` 仍按方法保留 Rust 回退。路由回归测试分别验证 iOS 与 HarmonyOS 的生成表、Go 响应和逐方法回退，测试输入全部使用合成响应。

解析规则和 wire 参数继续由既有 `core/providers/translation` 与 `core/svc` 持有，本片只扩大路由覆盖，不复制解析逻辑，也不改变响应格式、大小限制或错误行为。

## Alternatives considered

- **继续让 iOS 与 HarmonyOS 使用 Rust**：无需修改路由，但移动端仍保留不必要的 Rust dispatcher 依赖，无法推进同一组纯解析能力的统一迁移。
- **为移动端新增一套解析 handler**：可以按平台调整，但会复制现有 JSON 优先级、空值和错误边界，后续容易与桌面和 Android 漂移。

## Verification

- `go test ./core/router -count=1`。
- `go test -tags=ohos ./core/router -count=1`。
- `go test -tags=ios ./core/router -run TestIOSAndHarmonyMobileParserRoutesUseGoAndCanRollBack -count=1`。
- `go test ./core/svc ./core/providers/translation -count=1`。
- `npm run verify-notes`。
- `git diff --check`。

本机完整的 `go test -tags=ios ./core/router -count=1` 仍会在 Go 1.27.4 的 macOS runtime 进入 `signal 16 ... non-Go code disabled sigaltstack`，与本片无关。iOS 路由回归定向测试已通过。

## Consequences

移动端设置宿主通过 Go 路由完成这六个纯解析方法，Rust 仍可在单方法级别紧急回退。网络请求构造、凭据和移动端真实编辑器验收不在本片范围内，因为本片没有改动这些能力或平台界面。

## Existing notes audit

检索 `parse_ai_response`、`parse_ai_translation_response`、`parse_custom_translation_response`、`parse_niutrans_translation_response`、`parse_tencent_translation_response`、`format_translation_gloss` 与翻译 provider 笔记。已有 [翻译响应解析方法迁到 Go](2026-11-18-translation-response-parsers-go.md) 和 [腾讯翻译响应解析迁到 Go](2026-11-18-tencent-translation-parser-go-route.md) 已确定业务实现，本片只记录移动端路由扩展，没有发现需要翻转的旧决定。
