# Agent Note: 账号旧目录打字统计上传无网络边界接入 Go

Status: implemented

## Problem

目录模式的 `typing_upload_status`、`typing_upload_set` 和 `typing_upload` 已由 Go 负责本地统计状态读取、日期和平台校验以及网络上传。网络服务未注入且请求带 `legacy_directory` 时，入口没有复用这些 Go 边界，仍可能落到 Rust。

## Decision

三个操作的旧目录无网络请求先分别复用现有 Go action 校验。`typing_upload_status` 校验成功后接管旧目录会话，并使用无网络本地状态读取返回结果。`typing_upload_set` 和 `typing_upload` 校验成功后接管旧目录会话并返回 `account_unavailable`，非法 action 返回 `account_invalid`。所有分支都不调用 Rust。网络可用时继续由现有 Go 处理器完成状态更新和上传。

## Alternatives considered

- **继续让旧目录请求回退 Rust。** 会使 Go 的日期、平台和本地状态边界无法覆盖旧版本目录。
- **三个操作在无网络时统一直接返回不可用。** 会跳过状态查询本来可以完成的本地读取，也会隐藏非法请求。
- **复制旧目录的状态读写和上传校验。** 会产生不同的统计状态格式和日期规则，因此复用现有 Go 调用。

## Consequences

旧版本账号目录可以在无网络时读取打字统计上传状态，修改和上传操作会在校验与旧会话接管后明确返回不可用。网络可用时的统计文件和远端上传语义保持不变。

移动端注入存储和其他仍未迁移的账号操作继续保留原边界。

## Verification

服务测试使用合成旧目录会话、临时统计目录和 Rust recorder，覆盖三个操作的合法旧目录无网络结果、会话移动、旧文件移除，以及非法日期返回 `account_invalid`。
