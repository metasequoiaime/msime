# Agent Note: 整合跨平台纯 Go 路由扩展

Status: implemented

## Problem

在 `bd9d36b67a`（#578）之后，仓库并行开出了一批针对 Windows、Android、iOS 和移动端的纯 Go 路由扩展 PR。它们都直接修改 `core/router/routes.json`、`core/router/routes_gen.go`、`core/router/hooks_test.go` 和 `core/router/router_test.go`，且 `hooks_test.go` 中的跨平台断言彼此互斥。逐个合并会导致连环冲突和测试回归；同时原批次里混杂了重复 PR、已被 #709/#710 取代的过时 PR、整方法透传回 Rust 的 Android 假迁移桥，以及当前没有 Go 宿主的 HarmonyOS 路由。

## Decision

只保留不引入原生透传胶水的纯 Go 路由扩展，并将它们基于最新 `main` 整合成统一改动：

- **Windows**：将 `default_preferences`、`text_trackpad_options`、`toggle_hotkey_chords`、`touch_quick_symbols` 路由扩展到 Go。
- **移动端共享**：将 `client_agent` 路由扩展到 `ios` 与 `ohos`（六个平台统一走 Go）。
- **Android**：将偏好读写与维护（`load_preferences`、`try_load_preferences`、`save_preferences`、`restore_default_preferences`、`repair_preferences`、`recover_preferences`、`export_settings`、`import_settings`）、遥测（`telemetry_begin`、`telemetry_clear`、`telemetry_consent`、`telemetry_end`、`telemetry_flush`、`telemetry_record_crash`）、辅助码（`helpcode_schemas`）、AI 与更新（`ai_test`、`providers.ai_test`、`providers.ai_models`、`update_check`、`ai_skin_plan`）、双拼表（`settings.builtin_shuangpin_table`、`settings.validate_shuangpin_custom_profile`）、应用信息（`support.app_info`）、账号聊天与访问令牌（`account_chat_cancel`、`account_chat_stream`、`account_access_token`）路由扩展到 Go。
- **iOS**：将 `account`、`account_access_token`、`account_chat_cancel`、`account_chat_stream`、`account_cloud_clipboard`（复用 #710 已迁到 Go 的 E2E 身份检查）、`ai_models`、`ai_skin_plan`、`ai_test`、`custom_translation_plan`、`keyboard_skin_trial`、`mobile_clipboard_history`、`providers.ai_models`、`providers.ai_test`、`providers.test_api_credential`、`settings.builtin_shuangpin_table`、`settings.validate_shuangpin_custom_profile`、`support.app_info`、`telemetry_begin`、`telemetry_clear`、`telemetry_end`、`telemetry_flush`、`telemetry_record_crash`、`test_api_credential`、`test_voice_credential`、`vocabulary.review`、`vocabulary_due_count`、`vocabulary_review` 路由扩展到 Go。
- **共享支撑**：拆出双拼表无宿主依赖注册（`core/svc/shuangpin.go`），在根包 `embed.go` 嵌入 Android/iOS 版本文件并在 `core/svc/support.go` 中读取。

重新运行 `go generate ./core/router` 生成路由表，保留对应的平台构建标签路由测试文件，并同步更新 `hooks_test.go`、`router_test.go` 与 `phase2_first_routes_test.go` 的平台矩阵断言。所有路由仍支持 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回退。

## Alternatives considered

- **逐个 rebase 并合并 50 个散装 PR** — 每个 PR 改同一批路由表与测试矩阵文件，需要解决数十轮冲突且易在中间状态破坏 `main` 测试，因此整合后一次验证合入。
- **一并合入 HarmonyOS 路由表与 Android hostchannel 透传桥 PR** — 当前 `apps/settings-nsgo` 与 `platforms/harmony` 没有鸿蒙 Go 宿主；Android hostchannel 桥大量把完整请求透传回 Rust 且在 `platforms/android/check-host.sh` 新增源码 grep，不符合迁移方向与仓库规范，因此全部关闭。

## Consequences

43 个 wire 方法在对应平台默认走既有纯 Go 实现并保留逐方法 Rust 回退；双拼表与应用信息不再依赖桌面宿主即可在 Android 与 iOS 注册。原 50 个散装纯 Go 路由 PR 及 #703 在本变更合入后关闭。
