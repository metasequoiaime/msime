# Agent Note: 图片工具栏布局入口迁到 Go

Status: implemented

## Problem

`skin_toolbar_image_layout` 是一个无磁盘 I/O 的纯布局入口，但仍由 Rust host-api 回答。Go 已有对应的 toolbar image 结构类型，宿主设置请求仍不能在 Go 核心完成按钮过滤和 flow 排布。

## Decision

Go 复刻 toolbar image 的边界校验、已知按钮和状态表、资源路径格式、按钮默认尺寸、固定坐标优先级、flow 自动排布、隐藏按钮和重复按钮过滤，以及 `0.82` 短边图标尺寸规则。请求和返回字段继续使用 camelCase，未知按钮不占用自动排布位置。

`skin_toolbar_image_layout` 在 macOS、Linux、Windows、Android 默认路由到 Go，iOS 和 HarmonyOS 继续由 Rust 路由处理。`MSIME_CORE_ROUTE=skin_toolbar_image_layout=rust` 仍可逐方法回退。

## Alternatives considered

让宿主自己排布按钮会复制皮肤的默认值和状态过滤规则，容易让不同宿主产生不同命中区域。继续调用 Rust 虽然改动最小，但会让已经移植到 Go 的纯 toolbar 类型仍跨核心边界，因此采用共享 Go handler。

## Consequences

布局计算进入 Go，不读取文件、不解码图片，也不改变皮肤包扫描和图片资源读取。图片是否存在和能否解码仍由皮肤 catalog 与宿主资源读取入口负责。

## Verification

- `go test ./core/...`
- `go test -race ./core/svc ./core/router`
- `go vet ./core/theme/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `pnpm run verify-notes`
- `git diff --check`
