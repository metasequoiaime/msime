# Agent Note: 桌面 Engine 查询移除 Rust 回退

Status: implemented

## Problem

桌面路由已经有 Go 的 Engine 适配器，读音、英文补全、中文拆词释义、汉字导入预览、手写识别和已学习释义仍在 Engine 缺失时把请求转给 Rust。这样旧 settings-host 过渡路径继续成为这些查询的实际业务所有者，也让 Go core 在没有 Rust caller 时无法明确暴露接线错误。

## Decision

七个桌面查询入口直接使用各自的 `Deps` Engine，其中手写识别包含面板和本地两种入口。请求边界校验仍在 Go，Engine 错误继续映射为各入口已有的 `engine_error` 或手写识别错误。Engine 未注入时统一返回 `engine_unavailable`，不再读取 `Deps.Rust`，也不复制 Engine 的数据库、模型和资源校验。

这些入口只在 macOS、Linux 和 Windows 的 Go 路由注册，host-api transport 已为它们提供同一进程的 Engine 适配器。旧 settings-host transport 不再为这些入口提供业务回退，迁移接线问题通过 `engine_unavailable` 暴露。

## Alternatives considered

- **继续保留旧 settings-host 的 Rust fallback** — 可以让过渡库继续工作，但会让桌面 Engine 查询长期依赖 Rust，并掩盖 host-api Engine 未接入的问题，因此没有采用。
- **在 Go 查询层重新打开 SQLite 或模型文件** — 会复制 Engine 的版本、资源替换和模型生命周期边界，因此没有采用。
- **把七个入口合并成一个通用查询适配器** — 各 Engine 的请求和错误契约不同，合并会隐藏 wire 边界并增加无效组合，因此保留每个入口自己的窄接口。

## Consequences

Go core 现在独立拥有这七个桌面查询入口，Rust fallback 审计范围减少。测试覆盖每个入口在 Engine 缺失时返回 `engine_unavailable` 且不会调用 Rust，既有注入 Engine 的成功测试继续验证请求转发。移动平台未受本切片影响，因为这些入口不在移动路由表中。
