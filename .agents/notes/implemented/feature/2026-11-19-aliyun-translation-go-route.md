# Agent Note: 阿里云翻译请求迁到 Go

Status: implemented

## Problem

`aliyun_translation` 同时承担阿里云翻译目录、配置校验、ACS3 请求签名和响应解析。桌面调用仍由 Rust dispatcher 执行，移动端还需要保留宿主边界和 Rust 存储契约。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `aliyun_translation`，移动端继续由 Rust 处理。Go provider 复用已有阿里云偏好校验和翻译文本规则，保留地域与版本目录、通用版和专业版请求形状、表单编码、ACS3-HMAC-SHA256 签名、响应上限和合法空回答语义。宿主仍负责网络收发。

## Alternatives considered

只迁移阿里云目录或参数校验会让实际签名和响应解析继续依赖 Rust，不能完成这条业务路由的迁移。让宿主自行签名会把密钥处理和请求格式分散到各平台，因此不采用。

## Consequences

桌面 Go core 可以离线生成阿里云请求描述符并解析响应，移动端继续走 Rust。测试使用合成凭据、文本、时间和响应，不联网、不记录真实密钥。

## Verification

provider、svc 和 router 测试覆盖目录、配置校验、通用与专业请求、固定 ACS3 签名、表单编码、响应错误和合法空回答。提交前运行 Go 普通/race/vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
