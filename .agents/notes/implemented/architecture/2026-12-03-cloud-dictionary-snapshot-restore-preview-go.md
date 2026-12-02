# Agent Note: 云词库文本快照恢复预览迁到 Go

Status: implemented

## Problem

`cloud_dictionary` 的 `session_store` 文本 `snapshot_restore_preview` 仍在收到请求后回退 Rust。Go 账号层已经具备快照文件暂存、格式校验和读取云端当前 revision 的能力，恢复预览仍留在 Rust 会让同一会话模式继续分裂。

## Decision

`session_store` 的 `snapshot_restore_preview` 由 Go 严格校验文本并写入私有暂存文件，复用账号层的恢复预览流程读取元数据和云端 revision，返回页面需要的公开快照字段与 `expectedRevision`。预览完成后删除文本暂存文件。实际恢复提交、文件恢复、原生文件选择和本机快照队列继续沿用各自现有路径。

## Alternatives considered

继续回退 Rust 可以避免在 Go 边界写入暂存文件，但会保留重复的恢复预览 owner。把恢复提交与预览一起迁移会同时改变上传和 revision 冲突路径，增加本片的网络和并发验证范围，因此只迁移预览。

## Consequences

移动宿主通过 `session_store` 预览文本快照时不再调用 `cloud_dictionary` Rust 回退，校验和 revision 查询复用 Go 账号实现。预览文本只在私有暂存文件中短暂存在，处理结束后会被清理。恢复提交仍需要后续独立切片。

## Verification

新增 Go 定向测试覆盖 session store 会话、授权请求、云端 revision、公开摘要、暂存清理和 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。

本片承接[云词库文本快照导出迁到 Go](2026-12-03-cloud-dictionary-snapshot-export-go.md)，继续收窄 `session_store` 快照操作的 Rust 范围。
