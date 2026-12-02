# Agent Note: 宿主会话存储的数据导出迁到 Go

Status: implemented

## Problem

`session_store` 模式的 `account.data_export` 仍由 Rust 处理，目录模式已经具备 Go 的流式 ZIP 下载、目标文件原子替换、令牌刷新和代次校验能力。移动宿主因此继续依赖 Rust 的账号网络实现。

## Decision

Go 通过 `HostSessionStorage` 和 `session_store` wire 原语创建登录会话，复用 `Session.DataExport` 完成导出。请求仍校验绝对目标路径和 ZIP 内容，下载成功且中央目录可读后才发布目标文件，令牌刷新、会话退出和详细错误沿用目录模式实现。匿名会话不参与导出，未迁移操作和显式 Rust 回退保持原有边界。

## Alternatives considered

继续让 Rust 处理移动导出可以避免接入宿主存储，但会保留重复的导出网络和文件安全实现。直接调用底层客户端并自行写文件会绕过 `Session.DataExport` 的刷新代次和原子发布逻辑，因此采用会话方法复用。

## Consequences

目录和宿主会话存储的数据导出共用同一套 Go 实现，目标文件的截断、ZIP 校验和账号状态变化具有一致语义。移动宿主不再因导出操作切换到 Rust。

## Verification

新增合成宿主会话存储和 HTTPS 测试，确认 Go 使用登录令牌下载 ZIP、原子写出目标文件，并且只调用 `session_store` Rust 原语。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
