# Agent Note: iOS 语音热词复用个人词库 Go Engine

Status: implemented

## Problem

iOS 的 `voice_hotwords` 已经走 Go 路由，但 `VoiceHotwordsEngine` 仍调用专用的 `msime_client_voice_hotwords`。这条 ABI 在 Rust 中先生成热词并丢失真实词条权重，Go 只能重新构造一个顺序权重，个人词库读取和热词业务因此存在两套边界。

## Decision

iOS `VoiceHotwordsEngine` 复用个人词库的 `msime_client_dictionary` 窄适配，按分页读取真实用户词条和权重。Go `voice_hotwords` 继续负责拼音筛选、最大行数、权重排序和热词转换。专用 `msime_client_voice_hotwords` 不再由 iOS transport 调用。

## Alternatives considered

继续调用专用热词 ABI 可以保持一次请求，但会让 Go 无法使用真实词条权重。把 Rust 热词筛选规则复制到 Go 会产生第二份业务规则，因此只复用个人词库 Engine 的分页读取。

## Consequences

iOS 和桌面共用 Go 的热词业务边界，词库格式和目录访问仍由 Rust Engine 负责。专用热词 C ABI 仍可由其他宿主使用，iOS 不再依赖它。

## Verification

- `go test ./core/svc ./apps/settings-nsgo/internal/rust -count=1`
- `go vet ./core/svc ./apps/settings-nsgo/internal/rust`
- `python3 scripts/test-go-no-sqlite.py`
- `pnpm run verify-notes`
- `git diff --check`
