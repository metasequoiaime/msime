# Agent Note: 公告关闭状态迁到 Go

Status: implemented

## Problem

`notice_dismiss` 将用户关闭的公告 ID 写入私有缓存，要求绝对目录、合法公告 ID、跨进程锁和原子替换。这个本地持久化入口仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `notice_dismiss`，移动端继续由 Rust 处理。Go 复用 `core/base/storage` 的私有目录与原子写入、`core/base/filelock` 的跨语言排他锁和 serde 兼容 JSON，保留 64 字节 ID、200 条保留上限、4 MiB 缓存上限、损坏缓存回到空状态和重复关闭幂等。

## Alternatives considered

直接使用 `os.WriteFile` 会绕过 Rust/Go 共享目录的符号链接、权限、锁和原子发布边界，因此不采用。只把 ID 校验迁到 Go、继续从 Rust 写缓存也不会迁移持久化业务，因此不采用。

## Consequences

桌面公告关闭状态由 Go core 写入与 Rust 共用的 `notices.json` 和 `notices.lock`，不会联网，也不读取公告正文。移动端继续使用 Rust 的宿主存储路径。

## Verification

svc 测试覆盖相对目录错误、首次写入和重复关闭，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
