# Agent Note: Linux credentials area 切到 Go 路由

Status: implemented

## Problem

`core/svc/linux_credentials.go` 已经实现 Linux AI、腾讯和语音凭据的状态、保存和清理逻辑，使用统一文件模块、权限和错误码，并保证响应不包含 secret，但路由表仍把该 area 交给 Rust。

## Decision

在 Linux 上把 `linux.provider_credentials_status`、三个保存方法和三个清理方法一起路由到 Go。Go 复用现有 credentials 文件模块和 systemctl 注入边界，Windows、macOS 与移动平台不适用这些方法，继续保持各自状态。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。

真实 Router 入口测试只发送未知字段，确认默认 Go 路由和逐方法 Rust fallback，不读取用户真实配置目录，也不处理真实 secret。凭据文件、权限、错误码和 secret 不回显行为继续由 `core/svc` 的合成 `XDG_CONFIG_HOME` 测试覆盖。

## Alternatives considered

只切换状态方法会让同一凭据 area 的保存和清理继续由 Rust，产生两个文件实现和不一致的回滚边界。继续保留 Rust 会让现有 Go 文件模块闲置。用无参数状态调用作为 Router 入口会读真实用户配置，因此测试改用参数拒绝路径。

## Consequences

Linux 设置进程现在由 Go 负责凭据状态、保存和清理，响应继续只返回绑定状态和错误码。系统服务启用仍由已有 Go `systemctl` 适配器负责，问题时可以逐方法退回 Rust。

## Verification

运行 Linux credentials、core/svc、core/router 的 Go vet、race 测试，路由生成测试及 Linux/Windows 交叉 vet。真实 Linux 凭据文件和 systemd 环境不在本切片的 Router 入口测试中触碰。
