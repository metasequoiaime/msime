# Agent Note: 词库同步密钥环远端刷新迁到 Go

Status: implemented

## Problem

`dictionary_sync` 的 `devices` 状态此前只能读取本机 WebDAV 缓存。缓存缺失或过期时仍启动 Rust 刷新密钥环，Go 已有的 WebDAV 原语没有覆盖这条设备状态路径。

## Decision

Go 从 `msime-dictionary/keyring/v1/` 读取最新 epoch 的 snapshot，并按序读取事件文件。读取时校验 format、snapshot 结构、事件序号、前驱哈希、封口事件和设备公钥与编号的关系，再把得到的密钥环状态写入现有 `cloud-clipboard-webdav-state` 私有文件。旧版本的嵌套 `msime-clipboard/v1/` 路径继续作为空扁平目录时的读取回退。

刷新和缓存写回持有 `dictionary-sync.lock`，缓存不完整、远端日志为空或读取失败时继续交给 Rust，避免把网络错误投影成空设备列表。

## Alternatives considered

- **只读取 snapshot，不重放事件。** 未封口的 epoch 可能只有 snapshot 之后的设备登记或批准事件，设备列表会丢失，因此没有采用。
- **直接复用云剪贴板缓存刷新器。** 词库密钥环使用独立路径前缀和独立本地缓存，复用会读写 `msime-clipboard/`，破坏两个空间的隔离，因此没有采用。

## Consequences

已有身份的 `devices` 请求在远端日志可读时可以由 Go 刷新并投影。首次登记和设备写操作仍保留 Rust，事件应用目前只维护设备、密钥和开关相关状态，密文条目只保留结构占位以维持事件顺序；后续写操作迁移需要把同一状态机扩展为完整请求计划和独占事件写入。
