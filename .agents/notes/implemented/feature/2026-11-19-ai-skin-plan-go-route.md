# Agent Note: AI 皮肤计划迁到 Go

Status: implemented

## Problem

`ai_skin_plan` 为无法直接访问网络的宿主拼装 AI 皮肤对话请求，并校验模型返回的三套方案和插画头。它不读取账号、不执行网络请求，但桌面仍通过 Rust dispatcher 运行，导致皮肤方案的业务判断没有进入 Go core。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `ai_skin_plan`，移动端继续由 Rust 处理。Go provider 保留提示词和模型边界、固定对话请求体、三套方案的字段与颜色校验、形状/材质/场景差异、对比度修复、方案去重以及 PNG/JPEG 实际文件头校验。svc 只负责按 `compose`、`parse`、`artwork` 分派并保持 Rust 的错误码边界。

## Alternatives considered

只把路由切换到 Go、再从 Go 调 Rust 不会迁移方案解析和插画校验业务，因此不采用。只验证颜色和 MIME 会放过低对比度方案和声明类型与实际文件头不一致的图片，因此保留完整的共享规则。

## Consequences

桌面宿主可以在不经过 Rust dispatcher 的情况下构造和校验 AI 皮肤计划，移动端接口与错误码保持原样。目录和 `session_store` 模式的 AI 皮肤生成、任务轮询、进度和插画清理由 Go 处理，`session_store` 的宿主存储读写仍由 Rust 的账号令牌桥接持有。

## Verification

provider 测试覆盖提示词边界、三套方案差异、对比度校验和真实图片头，svc 测试覆盖三个操作及错误码，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
