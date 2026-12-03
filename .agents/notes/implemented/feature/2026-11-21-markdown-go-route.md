# Agent Note: 公告 Markdown 渲染迁到 Go

Status: implemented

## Problem

`core/router/routes.json` 已将 `markdown_to_html` 选择为 Go 路由，但 `core/svc/markdown.go` 仍把正文交给 Rust 的 `pulldown-cmark`。公告请求因此仍依赖 Rust，NSGo 核心无法在这条路径上独立运行。原 Rust 入口还负责转义原始 HTML、限制链接协议并把图片改成链接，渲染器的安全边界必须保留。

## Decision

Go 核心新增 `core/markdown`，直接渲染公告使用的 Markdown 子集。渲染器覆盖标题、段落、无序和有序列表、引用、代码块、行内代码、粗体、斜体和删除线。原始 HTML 始终作为文本转义，链接只接受带主机的 `http`、`https` 和非空 `mailto`，图片沿用安全链接并输出为普通链接。`markdown_to_html` 和公告列表都调用这一实现，不再通过 `router.Caller` 回退 Rust。

渲染结果保留现有 Rust 入口的 HTML 标签和换行形状。请求边界、JSON 信封和错误码仍由 `core/svc` 负责，渲染器不读文件、不联网，也不加载图片。

## Alternatives considered

- 继续调用 Rust `pulldown-cmark`。改动最小，但 Go 路由仍然依赖 Rust，无法满足核心迁移的目标。
- 引入新的 Go Markdown 依赖。通用解析器覆盖面更广，但会新增依赖并带来与既有 `pulldown-cmark` 输出和安全过滤规则的差异。本次只迁移公告实际使用的子集，避免改变依赖集合。

## Consequences

公告和 `markdown_to_html` 的 Go 路由可以在没有 Rust 服务回退的情况下工作，原始 HTML 和不安全链接不会进入富文本视图。Markdown 语法超出公告子集时不会获得完整 CommonMark 扩展，后续若公告开始使用新的语法，需要先补 Go 渲染器和对应的 Rust 对照用例，再扩展输入范围。

验证覆盖 Go 渲染器、dispatcher 信封、非法输入、超长输入、安全链接、图片和原始 HTML。Rust 原实现仍保留给其他未迁移的调用方。

与全平台 Go 核心设计中将 `markdown_to_html` 暂缓到后续阶段的提案相互参照，见[NSGo Go 核心设计](../../../proposed/architecture/2026-11-15-nsgo-go-core.md)。本次实现收窄了该提案的边界，只处理公告渲染器，不改变输入引擎和其他 Rust ABI 的归属。


## 移动端路由扩展

本切片把 `markdown_to_html` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用同一安全 Markdown 子集和链接协议校验，不访问平台 API。
