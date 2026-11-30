# Agent Note: 移除双导出验证原型

Status: implemented

## Problem

WP0-D 验证了同一个库能够同时导出宿主和引擎接口。正式的 `msime-host-api` 已使用双导出，临时 crate 仍位于 Cargo workspace，容易被当成还需迁移的产品代码。与此同时，GitHub 的语言配置把包括 `.go` 在内的未显式列出扩展名归入 Rust，无法用页面统计跟踪源文件构成。

## Decision

从 workspace 及锁文件移除 `crates/spike-dual-export`，连同只用于该原型的往返驱动和构建脚本删除。正式产物仍经 `scripts/test-dual-export.sh` 验证。历史测量记录保留原始命令，可在 `d5370113` 对应的源码树复核。

GitHub 对未显式列出的扩展名使用默认语言识别。原有的明确扩展名映射和逐字节检出的规则继续适用。

## Alternatives considered

- 只增加 `*.go linguist-language=Go`。这会补回 Go 一栏，其他未列出的文件依然会被算成 Rust。
- 在 workspace 保留原型以便重复历史实验。已有固定提交和测量记录，日常检出无需维护一套额外的 workspace 成员和驱动。

## Consequences

正式双导出的回归应运行在产品库上。复跑早期实验需要复用历史检出。GitHub 的字节统计解释源码构成，产品迁移仍以实际调用链和可删除的实现为准。
