# Agent Note: 个人词库学习记录计数走 Go

Status: implemented

## Problem

`personal_dictionary_request` 的 `learning_count` 已有 Go 处理器和 `DictionaryLearningCountEngine` 接口，但 iOS 同时注入完整 `PersonalDictionaryRequestEngine` 后，合法请求在进入 Go 处理器前就被 Rust 回退截走。

## Decision

iOS transport 通过已有 `msime_client_dictionary` 注入 `DictionaryLearningCountEngine`。Go 负责个人词库请求的动作和路径校验、结果包装与错误边界，Rust Engine 继续计算学习记录和习惯计数。`learning_count` 在存在该窄 Engine 时优先走 Go，其他学习快照和习惯动作保持原边界。

## Alternatives considered

继续让 `learning_count` 走完整个人词库 ABI 会让已有 Go 处理器在 iOS 不生效。复制日志扫描和习惯统计规则到 Go 会产生第二份 Engine owner，因此只增加计数窄适配。

## Consequences

iOS 个人词库学习计数复用 Go 请求路由，底层统计口径仍由 Rust Engine 保持。完整个人词库请求继续承载未迁移的快照与习惯动作。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `git diff --check`
