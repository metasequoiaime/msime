# Agent Note: 账号头像读取会话存储请求迁到 Go

Status: implemented

## Problem

账号 `avatar` 的 `session_store` 请求仍由 Rust 处理。远端个人资料读取和头像图片获取已经由 Go 账号客户端提供。

## Decision

`session_store` 的头像读取由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，获取个人资料，校验头像 URL 后读取图片并返回数据 URL，沿用既有图片格式和媒体域名校验。

## Alternatives considered

继续由 Rust 处理会保留重复网络 owner。直接信任服务端头像 URL 会绕过客户端 URL 校验，因此复用 `account.FetchAvatar` 的边界。

## Consequences

移动宿主的头像读取与目录模式共享 Go 的会话生命周期、资料请求、URL 校验、图片格式校验和数据 URL 编码。

## Verification

新增合成 HTTPS 测试确认无头像的 `session_store` 读取由 Go 返回空值，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `account` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
