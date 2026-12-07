# Agent Note: 接入已有 Go 输入会话 owner

Status: implemented

## Problem

`englishSession` 和 `urlSession` 已经实现了专用英文数字守卫与网址长度守卫，但输入注册表工厂仍只接入标点、Unicode、表达式、日期和固定表包装器。真实宿主创建的会话因此没有执行这两条已迁移的 Go 边界。

## Decision

两个输入注册表工厂统一使用同一层包装顺序，将 `urlSession` 和 `englishSession` 接入现有 Go 会话链。网址长度守卫在外层优先判断网址模式，专用英文数字守卫在其内层处理英文模式，其他事件继续沿链交给已有 owner 和底层会话。

## Alternatives considered

只在 Linux 宿主单独接入这两个 owner 可以缩小改动，但会让其他使用共享注册表的平台继续走 Rust 守卫，破坏共享输入边界，因此不采用。

把两个守卫合并进标点包装器可以减少一层构造，但会混淆标点、英文和网址的状态所有权，后续迁移和测试边界更难保持，因此不采用。

## Consequences

所有通过共享注册表创建的会话现在都执行 Go 英文和网址守卫，原有 Rust 候选、光标和提交路径保持。包装器链增加了两次委托层，失败时仍按各 owner 的回退规则调用底层。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
