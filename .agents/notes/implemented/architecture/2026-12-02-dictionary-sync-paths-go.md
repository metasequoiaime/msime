# Agent Note: 词库同步远端路径规则迁到 Go

Status: implemented

## Problem

同步远端目录、事件文件和检查点文件的命名规则仍只有 Rust 实现。Go 同步主流程若重新拼接路径，会在固定宽度、目录前缀和文件名解析上出现不一致。

## Decision

`core/dictionary/sync` 提供远端根目录常量、epoch/event/checkpoint 路径生成，以及固定数字宽度的 epoch 和 event 文件名解析。实现保持 Rust 的最小宽度格式化和严格文件名解析语义。

## Alternatives considered

- **继续在未来 Go 同步流程里直接拼接字符串。** 代码短，但容易漏掉固定宽度或目录前缀，因此没有采用。
- **把远端存储接口一起迁到共享包。** 会引入 WebDAV、额度和网络错误边界，超出路径规则的独立验证范围，因此没有采用。

## Consequences

Go 同步包具备可独立测试的远端布局契约。网盘列举、文件读写、事件加密和检查点解密仍由现有 Rust/服务流程负责。
