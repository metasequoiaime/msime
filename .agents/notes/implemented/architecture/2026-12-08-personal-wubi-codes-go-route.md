# Agent Note: 个人词库五笔查码走 Go

Status: implemented

## Problem

`personal_dictionary_request` 的 `wubi_codes` 已有共享 `WubiCodesEngine` Go 边界，但个人词库入口仍把请求交给完整 Rust ABI。iOS 因此在 `dictionary` 和个人词库两个入口保留了不同 owner。

## Decision

个人词库请求在动作和 HostOptions 完整时复用 `settingsDictionaryWubiCodes`，调用同一个 `WubiCodesEngine`。畸形请求继续使用完整个人词库 ABI 的原有校验路径，其他个人词库动作不变。

## Alternatives considered

继续让个人词库入口调用 Rust 会保留重复的查码边界。复制查码规则到个人词库服务会产生第二份 Engine 规则，因此复用已有 Go helper。

## Consequences

个人词库和普通词典入口的五笔查码共享 Go 校验和 Engine 适配，iOS 不再为合法 `wubi_codes` 请求调用完整个人词库 ABI。

## Verification

- `go test ./core/svc -run 'PersonalDictionary(WubiCodes|RequestUsesNativeEngine)' -count=1`
- `go vet ./core/svc`
- `git diff --check`
