# Agent Note: 设置杂项方法切到 Go 路由

Status: implemented

## Problem

`core/svc/settings_misc.go` 已经实现 `settings.restored_draft`、`settings.read_skin_stylesheet`、`settings.export_personal_vocabulary` 和 `settings.oobe_status`，但路由表仍把四个方法交给 Rust。它们共享目录边界、偏好读取和设置宿主的只读状态查询，继续保留 Rust 路由会让这部分已完成的 Go 业务逻辑无法进入桌面设置进程。

## Decision

在 macOS 和 Linux 上把四个 `settings.*` 杂项方法一起路由到 Go。Go 复用既有 `settings_misc` area 和 Rust `skin_package` 检查回调，Windows 保留 Rust 路由，直到真实 Windows 环境完成验证。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。

路由切换同步生成 `routes_gen.go`，并新增真实 `router.New` 入口测试。测试覆盖四个默认 Go 响应、皮肤读取所需的 Rust 包检查回调，以及每个方法单独回滚到 Rust fallback。设置方法的 wire 描述继续由既有 `core/svc` 描述测试和路由生成门禁校验。

## Alternatives considered

逐个切换四个方法可以缩小每次变更，但会把共享 settings area 拆成混合实现，增加回滚组合和描述验证的复杂度。继续保留 Rust 路由会让现有 Go 实现闲置。把 Windows 同时切到 Go 会缺少真实 Windows 验证，因此本切片只覆盖 macOS 和 Linux。

## Consequences

桌面设置进程在 macOS 和 Linux 上直接从 Go 读取恢复默认草稿、皮肤样式表、个人词库导出和首次运行状态。`settings.read_skin_stylesheet` 的基础清单包完整性检查进入 Go，高级清单仍通过 Rust fallback。Windows 继续使用 Rust fallback。

## Verification

运行 `core/svc` 设置杂项测试、真实 Router 入口测试、路由生成测试、Go vet、race 和 Linux/Windows 交叉 vet。完整 Rust/Go 差分回放需在当前 Rust bridge oracle 重建后继续运行。

## 本轮增量验证

- 基础清单的 `settings.read_skin_stylesheet` 测试确认不调用 Rust 包校验。
- `pnpm run verify-notes`
- `git diff --check`
