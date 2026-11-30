# Agent Note: 豆包认证头生成迁到 Go

Status: implemented

## Problem

桌面设置页和语音服务会通过 `doubao_auth_headers` 生成豆包认证头。这个入口只做参数校验和头部拼装，但敏感凭据仍由 Rust dispatcher 处理，Go core 的语音凭据域没有覆盖完整的鉴权模式。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `doubao_auth_headers`。Go 复用已有 ASCII 和单行字段校验，保留空模式按 `api_key`、`legacy` 需要 `app_id`、每次生成随机 `x-api-request-id` 以及无效配置不回显密钥的契约。移动端继续由 Rust 处理。

## Alternatives considered

只切换路由并在 Go handler 中调用 Rust 会保留敏感业务在 Rust，不能完成业务迁移，因此不采用。把认证头生成下沉到平台宿主会让 Android、iOS、桌面分别维护字段校验和头部顺序，容易出现请求差异，因此复用共享 Go provider。

## Consequences

桌面豆包认证请求头的生成逻辑进入 Go provider，调用方仍必须把结果当作敏感数据处理。随机请求 ID 使整个响应不能按静态字节比较，测试只校验 UUID 格式、头部选择和错误不泄露。移动端存储与 Rust dispatcher 边界保持不变。

## Verification

定向 provider、svc、router 普通和 race 测试覆盖 API key、legacy、空模式、修剪、非 ASCII、控制字符、占位符和长度边界，并保留单方法 Rust 回退测试。提交前运行 Go vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
