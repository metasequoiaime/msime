# Agent Note: 候选皮肤删除动作迁到 Go

Status: implemented

## Problem

`skin_delete` 在 Go 已经具备偏好槽位检查、同步状态读取和目录原子删除，但只要目录里出现 Go 扫描器暂未覆盖的高级清单，就把整个删除请求交给 Rust。这样高级清单无法使用 Go 的删除实现，Rust 不可用时也无法区分删除动作和目录扫描动作。

## Decision

`skin_delete` 由 Go 执行偏好槽位检查、同步状态读取和目录删除，随后调用 `catalog.Scan` 返回包含 `directory`、`packages`、`issues` 和 `synced` 的结果。目录扫描已覆盖高级清单和旧图片，删除不再经 Rust 预检或回读目录。

## Alternatives considered

删除完成后请求 Rust 目录可以在迁移早期保全高级清单的条目。Go 扫描覆盖这些包后，保留两次外部调用会使删除仍受 Rust 动态库的可用性影响。

## Consequences

旧预览包可由 Go 删除，响应包含尚存的旧预览包和目录问题。偏好读取失败及正在使用的皮肤依然在目录修改前拒绝。测试使用会 panic 的 Rust caller 守住正常删除路径的依赖边界。
