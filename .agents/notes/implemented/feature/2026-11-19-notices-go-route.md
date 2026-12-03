# Agent Note: 公告读取入口迁到 Go

Status: implemented

## Problem

公告读取仍由 Rust 处理，而 Go 已经接管桌面与 Android 的账号 HTTP 客户端和公告关闭状态。继续让两种语言分别维护公告缓存会重复网络响应校验、刷新节流和 `notices.json` 的读写边界。

## Decision

桌面和 Android 的 `notices` 路由默认交给 Go。`core/account` 复用现有固定源站客户端，以匿名 GET 请求获取公告并按 Rust 的平台别名、条数、文本、列表和响应大小限制过滤条目。`core/notices` 使用已有私有目录、`notices.lock` 独占锁、4 MiB 缓存上限和原子替换，按 feed 与一分钟尝试时间复用缓存，刷新失败时继续显示旧缓存。`notice_dismiss` 改为调用同一 Go 缓存实现，保证关闭状态与公告读取共享格式。公告 HTML 继续调用 Rust 的 `markdown_to_html`，避免在没有等价 Markdown 渲染器时改变 HTML 字节结果。iOS、HarmonyOS 和其他未列出的平台仍由 Rust 路由处理。

## Alternatives considered

把公告读取暂时留在 Rust 可以减少本轮代码，但会让 Go 的账号网络拥有者无法覆盖公告消费者，也无法验证 Go 与 Rust 共享缓存的并发边界。把 Markdown 渲染器一起重写为 Go 可以移除这次跨语言调用，但现有实现明确依赖 `pulldown-cmark` 的 HTML 字节结果，本轮没有引入新依赖或扩大差分范围。

## Consequences

公告网络请求、缓存刷新、失败回退和关闭状态在 Go 中共用一套落盘边界，路由仍可用 `MSIME_CORE_ROUTE=notices=rust` 单独回退。Go core 依赖运行时仍在的 Rust Markdown 方法，因此这不是删除 Rust 公告模块的最后一步。当前只完成合成网络与缓存测试，没有在真机公告页面上验收。

## Verification

`go test ./core/account ./core/notices ./core/svc ./core/router` 和 `go test ./core/...` 的 Go 测试通过，覆盖平台别名、无授权请求、非法条目过滤、缓存节流、网络失败回退、关闭状态和逐方法 Rust 回退。未运行完整 Android APK 构建，也未完成 Windows 设置 UI 验收。

## 移动端路由扩展

本切片把 `notices` 与 `notice_dismiss` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用公告缓存、关闭状态和平台别名处理。移动交叉目标和真机验收未在本机启动。
