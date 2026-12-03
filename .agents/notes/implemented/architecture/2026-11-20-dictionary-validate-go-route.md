# Agent Note: dictionary_validate 入口迁到 Go

Status: implemented

## Problem

`dictionary_validate` 只负责把一条新的个人词条交给 Engine 校验和规范化，但设置应用的 Go core 仍把它全部交给 Rust。Go 已经注入同一个进程唯一的 Engine 适配器，继续保留这条跨核心调用会让词条输入校验成为未迁移的桌面边界。

## Decision

`dictionary_validate` 在 macOS、Linux 和 Windows 默认由 Go 处理。Go 只负责请求大小、未知字段和 JSON 形状校验，然后经 `DictionaryValidationEngine` 调用既有 `msime_engine_user_dict_validate` 绑定，直接返回规范化后的 `kind`、`key`、`value`、`weight`。Engine 不可用时返回 `engine_unavailable`，Engine 拒绝或快捷短语规范不合格时返回 `invalid dictionary entry`，移动端保持 Rust 路由。设置应用和 bridge 的同一 Engine 适配器同时提供双拼、语音热词和词条校验能力，避免重复加载动态库。

## Alternatives considered

- 在 Go 里复制拼音、五笔和英文词条校验规则。这样会和 Engine 的真实规范化结果分叉，尤其是拼音分词、默认权重和版本新增词种类。
- 让 `dictionary_validate` 继续由 Rust 处理。实现风险最低，但桌面设置应用已经持有 Go 的同一 Engine，仍会为一次纯校验请求跨核心传输。
- 没有 Engine 时在 Go 中猜测或临时加载另一份库。这样会破坏进程唯一 Engine 约束，导致与设置应用现有绑定的词库版本不一致。

## Consequences

- 桌面词条校验与双拼、语音热词共用一个 Engine 句柄和适配边界。
- Go 不持有词库文件，也不复制 Engine 的规则，移动端和无引擎调用保持明确的 `engine_unavailable` 行为。
- 该入口不改变个人词库落盘、维护租约或同步协议。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 词典条目校验入口迁移](2026-12-03-ios-dictionary-validate-go-route.md)。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/... ./core/engine ./cmd/msime-core-bridge ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `GOTOOLCHAIN=go1.27.4 go test ./core/...`
- `pnpm run verify-notes`
- `git diff --check`
