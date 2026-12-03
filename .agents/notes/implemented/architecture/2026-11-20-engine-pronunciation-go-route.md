# Agent Note: Engine 读音查询接入 Go

Status: implemented

## Problem

`pronunciation_request` 仍由 host-api Rust 解析释义行、选择资源旁的读音数据库并返回结果。桌面 Go 路由已经接管相邻的英文补全和表情目录，读音入口继续停在 Rust 会让同一类离线资源查询保留两套边界。

## Decision

Engine ABI 增加 1.8 的 `msime_engine_pronunciation`。Engine 负责读音数据库校验、英文释义拆词、目标语言首项抽取和按请求顺序组装结果，Go 负责 wire 参数边界、路由和响应信封。桌面默认走 Go，移动宿主保留 Rust 路径。

## Alternatives considered

- **让 Go 直接读取读音 SQLite 文件** — 会复制 Engine 的版本、kind、无跟随符号链接和数据库错误规则，因此没有采用。
- **只迁移英文读音，目标语言继续走 Rust** — 会让同一个请求按语言拆成两套实现，响应顺序和缺表语义容易漂移，因此没有采用。

## Consequences

- Engine 保持读音数据库唯一所有者，Go 路由只处理请求编排。
- ABI 次版本升到 1.8，旧库按 group 版本报告不支持并保留 Rust fallback。

桌面旧库的 fallback 现由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，ABI 和 Engine 所有权决定仍然有效。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 发音查询入口迁移](2026-12-03-ios-pronunciation-go-route.md)。
