# Agent Note: 删除词库导入预览的 iOS Rust 原生回退

Status: implemented

## Problem

词库导入预览的文本解析、格式转换和导入报告已经由 Go 实现，iOS 设置应用仍注入 `msime_client_dictionary_import_entries`，使完整导入预览绕过 Go。

## Decision

移除 `DictionaryImportEntriesEngine` 依赖、iOS cgo 适配和设置 transport 注入字段。普通格式导入统一由 Go 解析并校验，`hans` 格式继续通过窄的 `DictionaryHansEngine` 获取引擎预览，显式方法级 Rust 回退机制保留。

## Alternatives considered

继续调用原生完整导入入口可以保留 Rust 的整包响应，但会让 iOS 与其他平台的文本导入校验分裂。把汉字引擎解析复制进 Go 会越过引擎边界，因此只保留已有的只读汉字预览接口。

## Consequences

iOS 与其他平台共用 Go 的普通导入报告和错误码，汉字导入继续依赖注入的共享引擎能力。键盘输入引擎本身不受改动。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。
