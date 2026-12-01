# Agent Note: 词库同步缺少设备身份时迁到 Go

Status: implemented

## Problem

输入法后台以 `create_identity:false` 调用词库同步时，设置应用尚未生成本机密钥串的常见路径只需要读取偏好和本机同步目录。此前这条不会联网的结果仍经 Rust fallback，后台同步因此依赖 Rust 才能报告 `clipboard_identity_missing`。

## Decision

Go 在偏好已配置、本机同步状态和中继密钥串都不存在、且请求明确要求不创建身份时直接返回 `network:false`、`clipboard_identity_missing`、30 分钟的 `next_check_ms` 和空状态。已有本机状态、密钥串、无效触发器或其它配置仍交给 Rust，避免复制同步协议和状态格式。

## Alternatives considered

- **让后台请求继续走完整 Rust 同步。** 这会让无身份的本地短路路径继续依赖 Rust，不能收口 Go 的后台边界，因此没有采用。
- **在 Go 中生成或解析密钥串。** 后台路径不应登记设备，解析密钥串也会把端到端协议带进本片，因此没有采用。

## Consequences

输入法尚未完成首次设置时，后台周期和本地改动同步由 Go 直接返回稳定结果，不创建目录、不联网。已有同步状态和设置应用的设备身份继续沿用 Rust，后续完整 WebDAV 迁移仍可在这个边界上展开。
