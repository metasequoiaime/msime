# Agent Note: 设置偏好保存切到 Go 路由

Status: implemented

## Problem

`core/svc` 已经实现 `settings.save_preferences` 的完整快照校验、比较并交换保存和 Linux runtime-options 发布，但路由表仍把设置宿主的保存入口交给 Rust。继续保留 Rust 路由会使桌面设置进程无法使用已经完成的 Go 保存逻辑。

## Decision

在 macOS、Linux 和 Windows 上把 `settings.save_preferences` 路由到 Go。macOS 和 Windows 复用 `prefs_settings_save` area，Linux 复用带 runtime-options 发布与 post-hook 的 `linux_runtime` area。Android 和 iOS 保留 Rust 路由，直到对应宿主的偏好保存入口完成迁移。保留 `MSIME_CORE_ROUTE=settings.save_preferences=rust` 逐方法回滚开关。

路由切换同步生成 `routes_gen.go`，并新增真实 `router.New` 入口测试。测试使用相对目录参数覆盖 Go 的 `dispatch_invalid_params` 响应，再通过环境变量验证能够回滚到 Rust fallback。既有 `core/svc` 保存测试继续覆盖完整 CAS、快照和 Linux 发布行为。

## Alternatives considered

继续保留 Rust 路由可以避免桌面入口切换，但会让已经实现的 Go 保存逻辑无法使用。只在 macOS 和 Linux 切换会让 Windows 宿主继续走旧实现，现有 Go handler 与 wire 描述已经具备跨桌面平台条件，因此本切片一并切换三个桌面 GOOS。把 Android 和 iOS 同时切换会越过它们尚未完成的宿主迁移，故保留 Rust。

## Consequences

三个桌面设置宿主的偏好保存请求进入 Go，Linux 保存成功后继续同步 runtime-options，保存失败仍沿用原有错误和 CAS 语义。移动端继续使用 Rust。差分回放仍需在当前 Rust bridge oracle 重建后运行，Windows 真机验收仍是后续验证项。

## Verification

运行设置保存的 svc 测试、真实 Router 入口测试、路由生成测试、Go vet、race 和 Linux/Windows 交叉 vet。完整 Rust/Go 差分回放与 Windows 真机验收未在本切片完成。
