# Agent Note: 社区候选皮肤移除原生回退

Status: implemented

## Problem

候选皮肤编辑器、发布预检和同步已经由 Go 持有清单与图片校验，但 `community` 的本地补预览、补许可证以及远程安装、发布、同步仍把 `editor.ErrNeedsNative` 交给 Rust。这样同一种 Go 无法处理的图片错误会绕过社区服务的错误契约，并在移动宿主缺少社区原生桥时变成另一套行为。

## Decision

社区候选皮肤路径遇到 `editor.ErrNeedsNative` 直接返回 `engine_unavailable`。本地补图和补许可证沿用候选皮肤编辑器的错误映射，远程候选皮肤操作沿用社区失败响应的错误映射，两个路径都不再调用 `communityRustBoundary`。插件、资源和其他仍未迁移的社区操作保持各自已有边界。

## Alternatives considered

- **继续把整次社区请求交给 Rust。** 可以复用旧图片解码器，但会让 Go 已经持有的社区事务在错误时切换 owner，也无法保证移动宿主一定接入对应原生桥，因此没有采用。
- **把不支持的图片当作普通图片错误。** 这会丢失当前确实需要引擎能力的诊断，调用方无法区分素材无效和能力缺失，因此没有采用。

## Consequences

社区候选皮肤的 owner 在 Go 路径上保持稳定，缺少原生图片能力时返回稳定的 `engine_unavailable`，不会重复网络请求、写入皮肤目录或调用 Rust。仍不支持的图片需要宿主补齐对应 Engine 适配器后再处理。同步内部继续按当前包记录 `engine_unavailable` 并跳过，不改变其他包的处理。

## Verification

新增合成 12 位 JPEG 用例，覆盖本地社区补预览路径返回 `engine_unavailable` 且 Rust 调用次数为零，并覆盖远程候选皮肤错误映射。运行定向 Go 测试、`git diff --check` 和 `pnpm run verify-notes`。
