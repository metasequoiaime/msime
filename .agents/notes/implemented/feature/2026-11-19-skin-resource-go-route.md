# Agent Note: 皮肤资源与工具栏样式读取入口迁到 Go

Status: implemented

## Problem

`skin_resource` 和 `skin_toolbar_stylesheet` 仍由 Rust host-api 读取候选皮肤的资源。Go 已有与共享 Rust 资源读取器对应的安全路径、内容类型、符号链接和大小限制实现，但基础清单的每次包校验和工具栏样式字段还没有接入 Go。

## Decision

Go 处理两个入口的请求校验和响应。`skin_resource` 支持 `image`/`font` 类型限制和可选 base64 编码，资源读取复用 `core/skin/catalog.ReadResource`。基础清单由 Go `LoadBasic` 再次校验，工具栏样式字段在同一条基础扫描路径中校验并读取。高级清单仍从 Rust `skin_package` 返回已校验 manifest 的 `toolbarStylesheet` 字段，再复用 `ReadStylesheet` 读取 CSS。两个入口每次都重新确认当前 manifest 仍是有效皮肤包。基础清单走 Go，高级清单走 Rust，因此不会把 Go 资源读取器变成绕过皮肤包校验的任意文件入口。

两个入口在 macOS、Linux、Windows、Android 默认路由到 Go，iOS 和 HarmonyOS 继续由各自 Rust 路由处理。`MSIME_CORE_ROUTE=skin_resource=rust,skin_toolbar_stylesheet=rust` 仍可逐方法回退。

## Alternatives considered

让 Go 直接接受目录和相对路径，不再调用 `skin_package`，实现最小，但会绕过当前 catalog 的 manifest 和图片检查。让所有包继续由 Rust 校验会保留已覆盖基础清单的跨语言入口，因此改为基础清单由 Go 校验，高级清单继续读取 Rust 已校验 manifest 的 stylesheet 字段，不复制完整 toolbar manifest 解析。

## Consequences

图片、字体和工具栏 CSS 读取进入 Go，旧的数组响应与 base64 响应以及无 stylesheet 时的 null 响应都保留。资源内容本身仍由宿主按 content type 隔离和解析，Go 不新增缓存或文件写入。高级皮肤包的 catalog Rust 依赖仍存在，后续扩展 Go manifest loader 时可复用当前 package check 边界。

## Verification

- `go test ./core/...`
- `go test -race ./core/svc ./core/router`
- `go vet ./core/theme/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `pnpm run verify-notes`
- `git diff --check`

## 本轮增量验证

- `GOTOOLCHAIN=go1.27.4 GOMAXPROCS=2 go test ./core/skin/catalog -count=1 -vet=off -p 1`（通过）
- `go test ./core/svc` 的定向运行受机器共享 Go 构建缓存被并发任务删除影响，未完成
- `pnpm run verify-notes`（通过）
- `git diff --check`（通过）
