# Agent Note: 账号 Google 浏览器登录接入 Go

Status: implemented

## Problem

桌面账号页的 `google_login` 仍由 Rust 负责监听回环地址、校验 Google 授权链接、接收回调并写入会话。Go 账号会话已经实现同一套流程，但 `account` 分发器没有把浏览器打开能力接到 Go，因此桌面登录仍跨越两套核心。

## Decision

目录模式且没有 `session_store` 的 `google_login` 由 Go 处理。服务层复用 `account.Session.SignInGoogleWithBrowser`，把已经由 Go 校验过的授权地址交给 wire host RPC 的 `open_url`。Go 会话继续负责回环监听、状态匹配、回调大小限制、取消上下文、验证码交换和会话写入。带 `legacy_directory` 的请求先按现有无覆盖规则接管旧会话。移动宿主的 `session_store`、`purpose` 扩展和无 `open_url` 宿主仍回到 Rust 或返回账号不可用。

## Alternatives considered

- **继续让 `google_login` 走 Rust。** 可以避免 host RPC 接线，但桌面 Google 登录会继续使用第二套账号会话实现。
- **在 Go 服务里直接调用系统浏览器。** 会绕过设置应用声明的 `open_url` 能力，也无法保留移动和测试宿主的统一 host 合同。
- **把浏览器打开作为新的 Go 依赖注入接口。** 现有 wire host RPC 已经提供相同的异步能力和超时语义，新增接口会重复宿主通道。

## Consequences

桌面 Google 浏览器登录现在共享 Go 的账号验证、回调和会话生命周期，并保留 host RPC 的宿主能力边界。没有浏览器宿主时请求明确返回账号不可用，移动 `session_store` 继续由 Rust owner 处理。

验证使用合成 HTTPS 账号服务和 wire `open_url` host 回调，覆盖 challenge、回环回调、登录会话写入以及 Rust caller 未被调用。
