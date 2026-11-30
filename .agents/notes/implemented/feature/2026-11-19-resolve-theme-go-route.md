# Agent Note: 全局主题与 catalog 皮肤条目解析入口迁到 Go

Status: implemented

## Problem

`resolve_theme` 已经有 Go 主题目录和应用主题实现，但候选区主题解析仍整条调用 Rust。没有外部皮肤包的请求只需要共享的内置调色板、自定义取色器和键盘设计规则，继续跨进程调用 Rust 会让这部分迁移无法进入 Go 核心。

## Decision

Go 处理没有 `skins_directory` 的 `resolve_theme` 请求，复用 `core/theme` 的内置调色板、`core/prefs.CustomTheme` 校验和键盘设计投影。`package` 请求严格读取 Linux `candidate_skin_catalog` 条目，校验外部皮肤 ID、基底、版式和候选配色，应用皮肤包颜色、选中标记与 `candidate_layout`。实现保留 `system`、`native`、五个内置主题、自定义主题基底、取色器派生选中文字和编号色、键盘设计以及 `touch_selected_text` 的响应契约。

请求带 `skins_directory` 时仍经 `Deps.Rust` 调用 Rust。皮肤根目录加载、manifest 校验、图片安全校验和 Windows 版式继承由 Rust 的完整 `client-services::skin::catalog` 持有，避免 Go 只迁移部分文件系统规则后改变已安装皮肤的行为。`MSIME_CORE_ROUTE=resolve_theme=rust` 仍可逐方法回退。

## Alternatives considered

把皮肤目录扫描和主题解析一次性全部移到 Go，能够消除该方法的 Rust 回退，但会同时复制 manifest schema、图片安全校验和 Windows 版式继承，验证范围超过当前可独立切片。只迁移内置主题又会让 catalog 条目继续走 Rust，因此先迁移无文件系统依赖的 catalog 条目，再按请求形状分流。

## Consequences

桌面和 Android 的主题及 catalog 条目请求默认由 Go 回答，带 `skins_directory` 的文件系统皮肤请求继续使用 Rust，旧宿主和 iOS 仍按路由范围使用 Rust。后续迁移皮肤目录加载器时可以复用本切片的 package 模型。新增测试覆盖内置、系统、自定义取色器、catalog 条目、文件系统皮肤回退和环境变量回退。

## Verification

- `go test ./core/theme/... ./core/svc/... ./core/router/...`
- `go test -race ./core/svc ./core/router`
- `go vet ./core/theme/... ./core/svc/... ./core/router/...`
- `git diff --check`
- `pnpm run verify-notes`
