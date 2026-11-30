# Agent Note: 云端设置文档替换接入 Go

Status: implemented

## Problem

目录模式的 `preferences_put` 仍经 Rust 替换云端文档。Go 已提供文档类型、比较并交换请求和登录代次检查，账号路由没有接线。

## Decision

目录模式的 `preferences_put` 严格解析 `document`、`revision` 和可选的 `user_id`，然后调用 `Session.PutPreferencesChecked`。文档只写入登录账号，绑错账号时在联网前返回 `account_cancelled`。服务端根据修订号拒绝旧文档时返回 `account_conflict`，成功时交回服务端的修订号和文档。旧目录按无覆盖规则接管，注入会话存储或显式选择 Rust 时沿用原路由。

## Alternatives considered

- **复用 `preferences_upload`。** 两条路径都能写云端，但上传会从本机偏好重新提取和合并字段，不能表达宿主给出的完整文档和原修订号。

## Consequences

目录宿主可以经 Go 提交云端文档 CAS，文件中的本机偏好与出厂值没有写入。桌面偏好的提取和应用见[账号设置同步接入 Go](2026-11-20-account-settings-sync-go-route.md)。

本地 HTTPS 测试验证账号不匹配时从未联网、正常写入传送原修订号、同修订再次提交返回冲突，以及 Rust 没有处理这些请求。
