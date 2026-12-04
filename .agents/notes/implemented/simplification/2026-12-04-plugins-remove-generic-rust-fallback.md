# Agent Note: 插件入口移除通用 Rust 回退

Status: implemented

## Problem

插件 `catalog` 和 `import` 的 Go 处理已经覆盖普通包及已接线脚本校验，但 `ErrNeedsNative` 或旧库能力未知时仍由顶层 `pluginsRust` 重放整个请求。这样已迁移入口仍隐式依赖 Rust。

## Decision

目录扫描、导入解析或脚本构建策略无法由当前 Go 能力完成时，统一返回 `engine_unavailable`。Go 已处理的普通包和脚本校验器可用路径保持不变，插件命令、授权和显式外部路由边界不变。

## Alternatives considered

- **保留通用 Rust 回退。** 会让入口 owner 随包内容变化，继续掩盖 Go 能力清单缺口，因此没有采用。
- **把未知能力当作普通插件错误。** 会丢失 Engine 未接线的诊断信息，因此没有采用。

## Consequences

插件目录和导入请求不会因 Go 未支持的包形状重放 Rust，缺少能力时返回稳定的 `engine_unavailable`。新增插件类型必须先加入 Go Reader 和测试。

## Verification

更新普通导入、脚本策略和目录测试，运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
