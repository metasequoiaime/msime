# Agent Note: iOS 常用语经 Go 接通原生边界

Status: implemented

## Problem

iOS 已有 `msime_client_common_phrases` 原生存储入口，但 Go `common_phrases` 路由仍直接操作自己的常用语文件。iOS 设置进程和键盘扩展因此可能使用不同的锁、格式和错误码实现。

## Decision

Go 服务新增 `CommonPhrasesEngine` 窄接口。注入该接口时，路由保留请求大小检查后把完整请求交给宿主 ABI，并返回原生 envelope。iOS transport 提供 `msime_client_common_phrases` 适配器，其他平台继续使用现有 Go 存储实现。

## Alternatives considered

继续让 iOS 走 Go 文件存储可以减少接口改动，但会复制原生锁和格式语义。把常用语文件事务完整复制进每个平台会增加跨进程一致性风险，因此没有采用。

## Consequences

iOS 设置进程和键盘扩展共用宿主的常用语存储边界，Go 仍保留其他平台实现和整方法回退。原生调用失败映射为 `common_phrases_io`，请求字节不被 Go 重建。

## Verification

新增测试确认注入原生边界后请求原样转发并返回 envelope。提交前运行 `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`npm run verify-notes` 和 `git diff --check`。未运行 iOS 真机或静态库链接验证。
