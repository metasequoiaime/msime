# Agent Note: 账号打字统计上传无网络边界迁到 Go

Status: implemented

## Problem

账号 `typing_upload_status` 已经在无网络的目录请求中由 Go 返回本地状态，但 `typing_upload_set` 和 `typing_upload` 仍在网络服务缺失时回退 Rust。这样相同的账号入口会因操作不同而切换实现，也让无网络环境无法明确得到 Go 已实现的本地参数校验。

## Decision

无网络、目录会话、没有 `legacy_directory` 和 `session_store` 的 `typing_upload_set` 与 `typing_upload` 由 Go 校验请求并返回 `account_unavailable`，不调用 Rust。非法的统计目录、日期、平台或缺失的 `enabled` 仍返回 `account_invalid`。网络可用时的上传编排、带 `legacy_directory` 的旧目录接管和移动宿主的 `session_store` 请求保持原有边界。

## Alternatives considered

继续让无网络请求回退 Rust 可以保留旧宿主的错误形状，但会使已经迁到 Go 的账号入口继续依赖 Rust，并让相同操作的参数校验分裂。无网络时直接复用网络上传处理器会把不可用的网络错误伪装成未登录或本地状态变化，因此没有采用。

## Consequences

桌面目录账号在无网络时对打字统计上传操作得到稳定的 Go 校验和 `account_unavailable` 结果，Rust 回退不会再被这两条路径隐式触发。网络可用时的远端上传与删除行为不变，移动 `session_store` 仍需 Rust，后续迁移不能假定移动宿主已覆盖。

## Verification

账号服务测试覆盖无网络的打开和自动上传请求，确认返回 `account_unavailable` 且 Rust caller 未被调用。现有网络、未登录和旧目录测试继续覆盖 Go 上传状态与会话边界。

## Supersedes

这篇笔记部分取代[账号打字统计上传编排迁到 Go](./2026-11-30-account-typing-upload-go.md)和[账号打字统计上传状态迁到 Go](./2026-11-30-account-typing-upload-status-go.md)中“无网络请求仍保留 Rust 路径”的边界描述。
