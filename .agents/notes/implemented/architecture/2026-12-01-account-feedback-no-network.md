# Agent Note: 账号反馈无网络边界迁到 Go

Status: implemented

## Problem

账号反馈的目录请求已经由 Go 完成反馈内容清洗、截图读取和账号令牌选择，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下同一账号操作因此依赖隐式的第二套实现，Go 的反馈请求校验也没有被统一执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `feedback` 请求先复用 Go 的完整反馈输入与附件校验，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。非法内容、截图路径或图片数据继续返回 Go 的既有错误。网络可用时的匿名或实名账号令牌选择和上传请求保持不变。

## Alternatives considered

继续让无网络反馈回退 Rust可以保留旧宿主的内部网络实现，但会让反馈清洗和附件边界分裂。无网络时跳过反馈校验直接返回不可用，会让非法请求绕过 Go 已有的本地文件和字段检查，因此没有采用。

## Consequences

桌面目录反馈在无网络时不再隐式调用 Rust，合法请求得到稳定的 `account_unavailable`，非法请求仍得到具体的本地错误。网络可用时的反馈表单、截图处理和账号认证行为不变，移动会话存储仍按原有 Rust 路径处理。

## Verification

服务测试覆盖无网络合法反馈和无效内容，确认分别返回 `account_unavailable`、`account_invalid` 且 Rust caller 未被调用。现有反馈 HTTP、匿名令牌和截图回归继续覆盖网络路径。
