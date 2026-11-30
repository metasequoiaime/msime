# Agent Note: 打字统计上传状态迁到 Go

Status: implemented

## Problem

`typing_statistics` 的统计读写入口已经由 Go 承担大部分本地动作，但 `upload_status` 和 `set_upload_enabled` 仍因上传子系统未整体迁移而回退 Rust。两个操作只读写统计目录下的小型状态文件，可以独立遵守现有的私有目录和锁契约。

已有统计入口的迁移边界见[打字统计读写入口迁到 Go](../feature/2026-11-19-typing-statistics-go-route.md)。

## Decision

Go 在 `typing_statistics` 中接管 `upload_status`、`set_upload_enabled`、`upload_request` 和 `upload_succeeded`。状态文件固定为统计目录下的 `typing-statistics-upload.json`，与 `typing-statistics.json` 共用 `typing-statistics.lock`，读取限制为 4 KiB。新状态默认关闭且没有 `lastUploadMs`，首次打开时生成不带连字符的 UUID 设备标识，关闭时清零上次上传时间。响应只返回 `{enabled,lastUploadMs}`，不暴露设备标识。`upload_request` 在本地读取统计后生成 Rust 相同的 `PUT` 描述、最近七个有字数的日期和候选位次，`upload_succeeded` 只在设备标识仍匹配且开关打开时写入成功时间。`status:true` 仍只允许统计设置页的四个统计操作，上传动作直接返回原有错误。

上传网络发送仍由宿主负责，Go 不执行 HTTP 请求。`MSIME_CORE_ROUTE=typing_statistics=rust` 仍可作为整方法回滚。

## Alternatives considered

继续把两个状态动作交给 Rust 可以暂时避免新增状态文件读写代码，但会让同一个统计目录的锁和错误边界分裂。一次性把上传请求、节流、数据裁剪和网络发送全部复制到 Go 会扩大切片并引入未验证的网络契约，因此先只迁移本地状态子集。

## Consequences

设置页的上传开关和状态读取不再依赖 Rust，设备标识仍只存储在本地私有文件中。上传网络路径和 `upload_request`、`upload_succeeded` 仍是后续迁移范围，未知操作仍保留 Rust fallback。

验证覆盖新目录的默认状态、首次打开生成设备标识、关闭时状态清零、重载状态和 `status:true` 错误边界。
