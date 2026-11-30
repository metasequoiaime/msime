# Agent Note: 设置词库入口迁到 Go 边界层

Status: implemented

## Problem

`settings_dictionary` 是桌面设置页提交词库操作的 host-api 入口，单次请求可携带接近 3 MiB 的导入文本。入口仍固定经过 Rust，Go router 没有覆盖请求大小和顶层文档边界。

## Decision

Go 在 macOS、Linux 和 Windows 接管 `settings_dictionary` 的边界层，校验请求大小和必需的 `options`、`action` 成员，再把经过边界校验的原始请求交给 Rust 的 Engine 词库维护实现。Android、iOS、HarmonyOS 保留 Rust 路由，`MSIME_CORE_ROUTE=settings_dictionary=rust` 继续提供逐方法回退。后续迁移具体 action 时可以复用同一个 Go 入口，不改变批量导入、维护租约和 Engine 锁语义。

## Alternatives considered

- 立即复制完整 `settings_dictionary` action、批量导入和 Engine 维护租约。会把多个词库协议、Engine 锁和宿主唤醒规则塞进一项改动，无法在当前切片里逐项验证。
- 只把路由表切到 Go 而不校验请求。会让 Go handler 与 Rust 的无效请求边界分叉。
- 继续所有平台走 Rust。桌面设置请求无法进入 Go，后续 action 迁移没有稳定的入口边界。

## Consequences

桌面请求现在经过 Go 的统一大小和字段检查，具体词库操作仍由 Rust 保证现有 Engine 行为。该切片减少了路由层的 Rust 直达范围，但业务实现和 Rust fallback 仍然存在，后续需要逐 action 替换。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 与 Android arm64 `GOOS=... go test -c ./core/svc`
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
