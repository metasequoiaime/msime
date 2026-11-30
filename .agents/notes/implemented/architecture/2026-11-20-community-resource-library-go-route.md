# Agent Note: 社区资源接口和本地回复库使用 Go

Status: implemented

## Problem

`community_resource_library` 保存设置页明确收藏的社区回复模板，设置应用和 Android 输入法共享同一个有锁 JSON 文件。此前入口虽然已接入 Go 路由，注册函数仍携带无效的 Rust 依赖，容易让后续维护误以为这条本地存储边界仍需要回退。

## Decision

Go 在 macOS、Linux、Windows 和 Android 接管本地回复库。实现复用 `core/base/storage` 和 `core/base/filelock`，保持 `CommunityLibrary.json`、同名 `.lock`、4,000,000 字节文件上限、50 项上限、按 UUID 替换、删除幂等和原子写入。读取和保存只接受 `reply` 资源，共用社区模型的名称、作者、描述、评分元数据及回复正文校验。回复正文与 Rust 一样按 Unicode 字符计数，审核状态按原接口读写字符串，旧 Go 文件里的对象状态读作未知。未知操作、坏请求和 UUID 错误沿用原有 `community_invalid`，文件损坏和资源校验失败返回 `community_resource_library_format`，文件系统失败返回 `community_storage`。

`community` 的目录型会话中，词库、短语包和回复模板的列表、详情、发布、收藏、评分、下架及云词库应用由 Go 执行。公开列表和详情可供访客浏览，个人列表与写操作要求登录。资源正文按类型检查。词条用种类、编码和文本去重，短语按 UTF-16 单元计数，回复保留字符数限制。宿主命令与页面组装继续使用[现有桥接](../../implemented/simplification/2026-10-14-community-resource-bridge.md)。

应用社区词库先读取账号目录的词库修订号，再在同一次认证请求中带修订号提交。原 Rust 的修订号投影拒绝目录接口同时返回的 `entries`、`normalized` 等字段。Go 从有界目录响应取必需的 `revision`，随后核对资源修订号、导入数量和词库修订号增量。收到 401 后刷新同一登录并重新读取修订号。

## Alternatives considered

- 继续让设置页自己读写 JSON。会让设置应用和键盘进程各自解释收藏格式，锁和校验容易分叉。
- 直接使用 `os.ReadFile` 与 `os.WriteFile`。无法复用 Rust/Go 共享的符号链接拒绝、独占锁和暂存替换规则。
- 把字典、短语和回复三种社区资源都放进本地库。当前文件契约只允许用户收藏的回复模板，扩展资源类型会改变键盘读取边界。
- 让目录型会话继续把应用动作交给 Rust，能少移植一次认证流程，但会保留目录响应的解析错误。Go 复用已有账号令牌刷新和 HTTP 边界，可以完整执行修订号校验。

## Consequences

桌面和 Android 的回复收藏读写与目录型会话的资源网络请求共用模型。Go 与 Rust 共用锁文件和 JSON 字段，坏库会被拒绝而不覆盖，资源保存前会完整校验。注入式会话仍使用 Rust。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/community/resource ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/community/resource ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/community/resource ./core/svc ./core/router/...`
- Windows 与 Android arm64 `GOOS=... go test -c ./core/svc`
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`

本轮补充验证 Go handler 在注入 Rust caller 时仍不会调用回退。
