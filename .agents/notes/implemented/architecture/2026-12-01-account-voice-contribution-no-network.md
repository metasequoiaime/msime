# Agent Note: 语音贡献无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `voice_contribution` 已经由 Go 校验匿名样本和 WAV 内容，但网络服务未注入时入口仍把请求交给 Rust。无网络请求因此无法复用同一套 Base64、音频格式和文字边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `voice_contribution` 请求先复用 Go 的完整匿名语音贡献校验，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。非法音频、字段或文字继续返回 Go 的既有错误。网络可用时的匿名会话令牌和 multipart 上传行为保持不变。

## Alternatives considered

继续让无网络语音贡献回退 Rust 可以兼容旧宿主，但会让 WAV 校验和字段规则分裂。无网络时跳过音频校验直接返回不可用，会让坏样本绕过 Go 已有的本地边界，因此没有采用。

## Consequences

桌面目录语音贡献在无网络时不再隐式调用 Rust，合法请求得到稳定的 `account_unavailable`，非法请求仍得到具体的本地错误。网络可用时的匿名账号和音频上传行为不变，移动会话存储仍按原有 Rust 路径处理。

## Verification

服务测试覆盖无网络合法样本和坏音频，确认分别返回 `account_unavailable`、`account_invalid` 且 Rust caller 未被调用。现有匿名会话、WAV 时长和 multipart 上传测试继续覆盖网络路径。
