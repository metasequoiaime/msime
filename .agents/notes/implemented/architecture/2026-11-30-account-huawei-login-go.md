# Agent Note: 鸿蒙华为账号登录接入 Go

Status: implemented

## Problem

鸿蒙设置应用通过 `huawei_challenge` 和 `huawei_login` 使用 Account Kit 登录。Rust 账号服务已经有 challenge、ID token 形状校验和会话写入，但 Go 账号入口仍只覆盖桌面平台，鸿蒙这条实际调用继续绕回 Rust。

本篇部分取代[账号平台登录接入 Go](2026-11-20-account-platform-login-go-route.md)中“华为登录继续保留 Rust”的范围判断。移动 `session_store` 和需要宿主存储回调的账号动作仍按原笔记保留 Rust。

## Decision

Go 账号会话复用 `nonceChallenge` 请求 `huawei` challenge，并复用 Google ID token 的三段非空 base64url 校验完成 `huawei_login`。服务层把 challenge 投影成鸿蒙宿主使用的 `challengeId`、`expiresIn` 和 `nonce`，登录成功后用同一份 `account.Session` 写入目录会话并返回账号页状态。

`account` 路由的 Go 范围扩展到 `ohos`。鸿蒙仍由宿主负责 Account Kit 授权页、nonce 传递、state 校验和 ID token 交回，Go 不接管 ArkTS 或 Account Kit。目录会话和网络服务可用时走 Go，注入会话、旧宿主存储边界和显式 `MSIME_CORE_ROUTE=account=rust` 回退保持不变。带 `legacy_directory` 的两个华为动作先按现有无覆盖规则接管旧会话。

## Alternatives considered

- **继续让鸿蒙华为登录走 Rust。** 可以保持现有平台路由，但 Go 账号层已经能完成同样的 HTTP 和会话事务，鸿蒙设置应用会继续保留不必要的 Rust 业务入口，因此没有采用。
- **把 Account Kit 授权流程移进 Go。** Go 核心没有 HarmonyOS UI 或 Account Kit 运行时，直接接管会破坏宿主权限与授权页边界，因此只迁移宿主交回的两个账号动作。
- **为华为 ID token 复制一套 JWT 规则。** 华为和 Google 都由服务端验证签名、受众和 nonce，客户端只需要相同的三段 base64url 形状约束，复制校验会造成漂移，因此复用现有 Google ID token 校验。

## Consequences

鸿蒙华为登录的网络请求、错误映射、会话代次和文件写入进入 Go，旧目录接管也能覆盖这两个动作。宿主仍控制真实授权 UI，移动注入存储、Account Kit 真机授权和其它平台专属流程仍不属于 Go 路径。

## Verification

- `go test ./core/svc ./core/router -run 'Huawei|HarmonyAccountRoute' -count=1`
- `go generate ./core/router`
- `go vet ./core/account ./core/svc ./core/router`
- `go test -race ./core/account ./core/svc ./core/router -run 'Huawei|HarmonyAccountRoute' -count=1`
- `pnpm run verify-notes`
- `git diff --check`

测试使用合成 HTTPS 服务、合成 challenge 和合成 JWT 形状，不拉起 Account Kit，不读取真实账号或凭据。鸿蒙真机授权和服务端真实华为 ID token 未在本切片验证。
