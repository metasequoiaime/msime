# Agent Note: 诊断快照上传无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `diagnostics_upload` 已经由 Go 读取、清洗和裁剪本机诊断材料，但网络服务未注入时入口仍把请求交给 Rust。无网络请求因此无法复用 Go 的本地诊断校验。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `diagnostics_upload` 请求先复用 Go 的诊断文件读取、云端字段重建和体积限制校验，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。诊断材料、元数据或附件无效时仍返回 Go 的既有错误。网络可用时的共享令牌、上传回执和旧目录接管保持不变。

## Alternatives considered

继续让无网络诊断上传回退 Rust 可以保留旧宿主的内部网络实现，但会让本机材料清洗和错误边界分裂。无网络时只做元数据校验而跳过诊断文件读取，会使坏材料绕过 Go 已有的本地隐私过滤和体积限制，因此没有采用。

## Consequences

桌面目录诊断上传在无网络时得到稳定的 Go 错误，合法请求返回 `account_unavailable`，Rust 不再作为隐式网络后端。网络可用时的诊断清洗、账号选择和回执行为不变，移动会话存储仍需 Rust。

## Verification

服务测试覆盖无网络的合法诊断材料，确认返回 `account_unavailable` 且 Rust caller 未被调用。现有诊断上传测试继续覆盖本地清洗、云端体积限制、匿名或登录账号和详细错误。
