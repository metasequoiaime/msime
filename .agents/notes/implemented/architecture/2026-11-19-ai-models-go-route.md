# Agent Note: AI 模型列表入口迁到 Go

Status: implemented

## Problem

`ai_models` 访问用户配置的 OpenAI 兼容接口，生成对应的 `/models` 地址并携带 Token。响应来自外部服务，必须保持端点校验、超时、重定向、响应大小和模型 ID 筛选规则，错误码不能泄露 Token 或服务响应。

## Decision

Go 在 macOS 和 Windows 默认接管 `ai_models`，复用 `core/providers/credentials` 的 AI 端点检查和 `core/netx` 的代理、TLS 与连接池。请求使用 5 秒建连、15 秒总时限、不跟随重定向和 1 MiB 响应上限。Go 生成模型列表地址时保留接口路径前缀，去掉查询参数及已知的对话或语音路径后缀，按服务端顺序保留最多 128 个合法模型 ID。Linux 和 Android 保留 Rust 路由，Rust 回退仍可由环境变量强制启用。

## Alternatives considered

直接在 `core/svc` 里复制 URL 校验会让凭据文件和模型列表接受不同的端点集合。复用现有凭据校验和 `netx` 能保持 Token 发送前后的端点边界一致。

## Consequences

桌面设置页的模型列表读取进入 Go，错误只返回稳定的 `ai_invalid`、`ai_models_unavailable` 或 `ai_models_invalid`。真实接口网络请求仍通过注入的网络服务，测试使用本地合成 HTTP 服务。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/ai ./core/svc ./core/router`
- `go test -race ./core/providers/ai ./core/svc ./core/router`
- `go vet ./core/providers/ai ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
