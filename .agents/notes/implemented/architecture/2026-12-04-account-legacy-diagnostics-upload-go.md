# Agent Note: 账号旧目录诊断上传无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `diagnostics_upload` 已由 Go 负责诊断包读取、清洗、字段校验和账号上传。请求同时带 `legacy_directory` 且网络服务未注入时，入口没有执行这条 Go 校验路径，最终会把请求交给 Rust。合法和非法请求的错误边界因此取决于旧分派，而不是诊断上传本身的规则。

## Decision

带目录会话、没有 `session_store`、操作为 `diagnostics_upload` 的无网络请求，先复用 `accountPreparedDiagnosticUpload` 完成诊断元数据和本地来源校验。校验成功后按 `account.AdoptLegacyAccountSession` 的无覆盖规则接管旧目录会话并返回 `account_unavailable`。校验失败沿用 `accountDiagnosticsUploadError` 返回 `account_invalid` 或对应的诊断存储错误，两种结果都不调用 Rust。网络可用时继续由现有 `accountDiagnosticsUploadCall` 处理旧目录接管和上传。

## Alternatives considered

- **继续让旧目录无网络请求回退 Rust。** 能少改入口，但会让已经具备完整 Go 校验的诊断包路径在旧目录场景失效。
- **无网络时只返回不可用而跳过本地校验。** 会隐藏非法路径、TTL 和诊断来源错误，也无法保持当前目录和旧目录请求的错误边界一致。
- **为旧目录复制诊断包构建逻辑。** 会产生两套文件读取和脱敏实现，因此复用现有 Go 准备函数。

## Consequences

旧版本账号目录在网络不可用时也由 Go 决定诊断上传请求是否有效，合法请求会先完成旧会话接管但不会尝试网络上传。Rust 不再承载这一无网络旧目录分支。

诊断来源仍需在本地可读取且符合现有大小和字段约束。移动端注入存储和其他尚未迁移的账号操作边界保持不变。

## Verification

服务测试使用合成会话、合成诊断事件文件和禁止网络的请求，覆盖合法请求返回 `account_unavailable`、旧会话移动、源会话移除、非法 TTL 返回 `account_invalid` 以及 Rust caller 未被调用。
