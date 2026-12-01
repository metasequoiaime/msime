# Agent Note: 词库同步设备身份缓存解析迁到 Go

Status: implemented

## Problem

同步状态查询已经把密钥串身份派生迁到 Go，但仍在服务路由中解析 WebDAV 身份缓存、校验配置空间并搜索设备登记。后续同步主流程若重新读取缓存，会复制嵌套 JSON 和空间绑定规则。

## Decision

`core/dictionary/sync.CacheHasDevice` 负责验证缓存的 relay、space、ledger/state 结构和设备登记。路由继续负责私有文件读取、配置 URL 规范化和空间摘要计算，只把缓存字节交给共享解析函数。

## Alternatives considered

- **继续在路由中保留缓存解析。** 可以少建一个 API，但会让状态页与同步主流程各自维护缓存契约，因此没有采用。
- **把整个私有目录身份流程迁到共享包。** 会混入文件权限、锁和配置存储，超过纯缓存解析边界，因此没有采用。

## Consequences

设备登记缓存的结构和空间绑定有独立 Go 测试，服务路由的文件安全边界保持不变。缓存写入、设备批准和网络请求仍由现有宿主/Rust 流程负责。
