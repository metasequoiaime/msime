# Agent Note: 双拼设置在 host-api Engine 注入后覆盖 Windows

Status: implemented

## Problem

设置应用 transport 现在能从 `libmsime_host_api` 注入唯一 Engine，但双拼路由表仍只覆盖 macOS 和 Linux，Windows 的 Go Engine adapter 没有生产入口。

## Decision

把 `settings.builtin_shuangpin_table` 和 `settings.validate_shuangpin_custom_profile` 的 Go 路由范围扩展到 Windows。无 Engine 的合成 fixture 和旧 settings-host transport 仍由 `RouterOptions` 逐方法回退 Rust，加载 host-api 的桌面设置应用使用 Go。路由回滚环境变量保持有效。

## Alternatives considered

继续只覆盖 macOS 和 Linux 会让 Windows 的 host-api Engine 注入闲置。删除无 Engine 回退会让旧 settings-host 过渡启动返回 `engine_unavailable`，因此保留运行时门控。等待 Windows 真机后再改路由会延迟已经可由目标库证明的能力，真机缺口继续单独记录。

## Consequences

三种桌面 host-api 设置应用都能通过 Go 校验和读取双拼表，旧 Rust fallback 不受影响。Windows 真机验收仍未完成。

## Verification

路由生成、Linux/macOS router/svc 测试、Windows 目标编译和交叉 vet 需通过。真实 macOS host-api smoke 已验证双拼表调用。
