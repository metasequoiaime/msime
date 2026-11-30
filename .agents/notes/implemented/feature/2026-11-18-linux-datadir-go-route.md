# Agent Note: Linux data-directory area 切到 Go 路由

Status: implemented

## Problem

Go 已经移植 Linux 数据目录状态查询和迁移 job，包括目录安全校验、租约持有、复制发布、失败回滚和重启顺序，但路由表仍把两个方法交给 Rust。

## Decision

在 Linux 上把 `linux.data_directory_status` 和 `linux.data_directory_move` 一起路由到 Go。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。真实 Router 入口测试只使用无配置目录和缺少 job 的路径，不复制文件、不取得真实维护租约、不重启输入法。

## Alternatives considered

只迁移状态查询会留下迁移 job 的双实现，继续保留 Rust 则使 Go 的目录安全实现无法服务设置页。用真实迁移作为 Router 测试会改变目录和输入法状态，因此入口测试锁住前置条件，完整迁移行为继续由 platform 和 svc 注入式测试覆盖。

## Consequences

Linux 设置进程的目录状态和迁移编排由 Go 处理，租约、复制与重启边界沿用现有依赖注入。迁移失败时可逐方法退回 Rust，其他平台路由不变。

## Verification

运行 Linux data-directory、platform、core/svc 和 core/router 的 Go vet、race 测试、路由生成测试及 Linux/Windows 交叉 vet。真实 Linux 目录迁移和输入法重启未在 Router 入口测试中执行。
