# Agent Note: iOS 昵称规范化经 Go 接通原生边界

Status: implemented

## Problem

iOS 宿主库已经提供 `msime_client_account_name`，但 Go 的 `account_name` 路由仍单独调用共享账号包计算昵称。两个入口可能在校验和展示名规则演进时产生差异。

## Decision

Go 服务新增 `AccountNameEngine` 窄接口。注入该接口时，路由保留请求长度检查后把原始 JSON 交给宿主 ABI，并返回原生 envelope。iOS transport 提供该适配器，其他平台继续使用现有 Go 纯计算实现。

## Alternatives considered

继续让 iOS 使用 Go 的 `account.PresentName` 改动最小，但不能保证 iOS 设置进程和键盘扩展共享 Rust 的昵称字段规则。把昵称校验复制到每个平台会增加重复实现，因此没有采用。

## Consequences

iOS 的昵称草稿与原生宿主库共享同一个规范化边界，不读文件、不联网。桌面和测试 transport 的 Go 行为保持不变，整方法路由回退仍可用。

## Verification

新增测试确认注入原生边界后请求原样转发并返回 envelope。提交前运行 `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`npm run verify-notes` 和 `git diff --check`。未运行 iOS 真机或静态库链接验证。
