# Agent Note: 邮箱验证码登录无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `login` 已由 Go 负责验证码、challenge 和绑定用途校验，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下登录完成请求的字段边界没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `login` 复用 Go 账户层的 challenge、六位数字验证码和已支持的 `purpose` 校验。登录用途和邮箱绑定用途的合法请求在网络服务缺失时返回 `account_unavailable`，非法凭据返回 `account_invalid`，不调用 Rust。未知用途继续沿用公共入口的 Rust 回退边界。网络可用时的会话写入、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络邮箱验证码登录回退 Rust可以保留旧宿主认证实现，但会让验证码和绑定用途校验分裂。无网络时伪造登录成功会写入错误会话，因此没有采用。

## Consequences

桌面目录账号在无网络时能区分合法登录或邮箱绑定完成请求和非法字段，网络恢复后仍由现有 Go 登录流程完成认证。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖登录用途、显式登录用途、邮箱绑定用途、空 challenge、短验证码和未知用途，确认合法请求返回 `account_unavailable`、非法请求返回 `account_invalid` 且 Rust caller 未被调用。
