# Agent Note: Android 字体目录与字体族解析迁到 Go

Status: implemented

## Problem

`list_font_families` 和 `resolve_font_families` 在 Android 的 Rust `system_fonts` 实现不访问系统字体目录。前者固定返回 `unsupported`，后者校验字体族数组后原样返回。Android 路由仍经过 Rust dispatcher，Go core 尚未覆盖这两个可独立验证的入口。

## Decision

新增 Android 专属 Go svc area。`list_font_families` 对空参数返回 `unsupported`，`resolve_font_families` 复刻 32 KiB 请求上限、最多 33 个字体族、每个名称非空且不超过 128 个 UTF-8 字节并拒绝控制字符的边界，合法数组原样返回。路由表只把 Android 的两个方法切到 Go，桌面端继续使用各自的 CoreText、DirectWrite 和 fontconfig 实现，`MSIME_CORE_ROUTE` 仍可逐方法回退。

## Alternatives considered

把桌面字体目录也迁到 Go 会扩大到 CoreText、DirectWrite 和 Linux `fc-list` 的系统 API 适配，无法由 Android 真机证据覆盖。让 Android 继续经过 Rust 没有迁移收益，因此没有采用。

## Consequences

Android 设置或预览调用这两个方法时由 Go 完成固定不支持结果、纯校验和数组回传，字体名字不会被改写，也不会触碰系统字体 API。桌面平台的字体族别名解析和字体目录读取保持原 Rust 行为。

验证覆盖 Go race 测试、Android arm64 交叉编译、Android 目标 vet、路由生成、`git diff --check`、真机 Pixel 3 XL（serial `8AFY0K0SC`，API 31）上的 svc 边界测试和路由回退测试。
