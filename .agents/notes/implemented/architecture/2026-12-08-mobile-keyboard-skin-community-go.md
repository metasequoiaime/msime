# Agent Note: 移动端键盘皮肤社区服务迁到 Go

Status: implemented

## Problem

移动端键盘皮肤社区的列表、详情、下载、安装、评分、发布、分类和下架仍经 Rust 的完整社区 ABI。Go 已有账号会话、键盘皮肤设计校验、命名皮肤库和可撤销试用，但注入式 `session_store` 请求与目录会话的远程路径没有统一的 Go 实现。

## Decision

Go 账号客户端持有键盘皮肤社区的请求模型、分页和条目校验、分类规范化、设计校验、来源筛选和服务端能力头检查。目录会话使用登录会话和同目录匿名会话，下载与安装在没有登录账号时创建或复用匿名会话，评分、发布、分类和下架只允许登录账号。`session_store` 复用宿主会话存储的登录与匿名槽位，公开浏览不强制登录，下载和安装允许匿名账号，写操作拒绝匿名账号。

安装复用 Go 的试用记录和命名皮肤库事务。下载成功后先开始试用，再按稳定社区 UUID 导入，导入失败走同一恢复路径。`keyboard_skin_install` 只在 Go 中接触 `state_root`，账号会话仍由目录或 `session_store` 明确提供。

## Alternatives considered

继续把移动端操作交给 Rust 可以复用原有服务对象，但会让已经迁移的 Go 试用和命名库与网络请求跨越两个边界，`session_store` 还需要保留完整 Rust 社区 Engine。只迁目录会话会使移动端注入存储继续走另一条实现，因此同时覆盖两种会话来源。

## Consequences

移动端键盘皮肤社区的网络协议和本地安装编排由 Go 持有，Rust 社区 ABI 不再是这些操作的默认实现。请求仍保留按方法选择的路由机制，其他社区操作不受影响。HTTP 测试和设备验收仍需补充真实服务端响应与 Android/iOS 宿主会话存储组合。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/account ./core/svc -count=1`、`GOTOOLCHAIN=go1.27.4 go test ./core/router ./apps/settings-nsgo/internal/rust`、`GOTOOLCHAIN=go1.27.4 go vet ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。会话存储队列回归测试补上显式 `SessionStoreEngine` 注入，继续验证生产路径不依赖 `Deps.Rust`。
