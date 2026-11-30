# Agent Note: Go 脚本管理共用 Engine 模块校验

Status: implemented

## Problem

Go 已持有脚本清单、哈希、设置及授权文档，但 Engine ABI 只有会话脚本绑定，缺少管理包时独立校验模块的接口。授权、导入与目录扫描因此仍需 Rust 服务。不能通过建立输入会话模拟校验，也不能另写一个接受集合不同的 Wasm 校验器。

## Decision

ABI 1.15 追加无句柄的 `msime_engine_script_validate`，输入同一份 Wasm 字节与声明对象，调用运行时的 `scripts::validate`。只检查模块、不实例化、不执行、不读写文件。通过返回 JSON `null`，模块不合规返回 `{reason,detail}`；参数错误与不支持脚本分别使用 ABI 状态码，输出指针保持原值。Go 绑定独立注册此版本的符号组，经进程唯一 Engine 调用。NSGo 设置传输将同一 Engine 注入 `ScriptModuleValidator`，Go 授权事务在写入前调用此边界，详见[插件来源与授权](2026-11-22-plugin-source-import-go.md)。

声明输入限 16 KiB，字段为 `permissions`、`hooks` 和可选 `memory_pages`，拒绝非对象、重复字段、未知字段、未知或重复枚举项；模块仍使用运行时 256 KiB 上限。模块错误保留运行时原始详情给插件作者，但不写进 ABI 的线程错误或日志。未编入脚本的库返回 `UNSUPPORTED`，旧 ABI 库不因缺少新符号而无法打开。

## ABI 1.16 构建信息

`msime_engine_build_info` 无句柄返回 `{debug_assertions,scripts}`，不执行脚本、不读写文件。`scripts` 表示当前目标编入桌面解释器，不代表运行时开关；编译期条件与独立模块校验一致。任意线程可调用，成功输出用 `msime_engine_string_free` 释放；NULL 输出返回 NULL 状态，失败不发布输出。

Go 动静态绑定以独立 1.16 符号组注册，不提高旧方法最低版本。`core/engine.ScriptImportWithoutPage` 把旧 ABI 的 Unsupported 转为未知，其他故障保留为错误。Go 的无授权页本地脚本导入因此保留原 Rust 的开发构建例外：模块已校验通过而构建信息未知时，在写入前回退，已知发布构建拒绝，查询故障返回 `engine_error`，不能重放事务。普通脚本模块问题仍先诊断。不把 Go 的编译参数当成 Rust 的构建信息，也不改变默认开关。

## 相关决定与检索

- [Go 核心迁移](../../proposed/architecture/2026-11-15-nsgo-go-core.md)部分重叠：保留 Engine 的解释器、计量与沙箱，管理事务迁到 Go。
- [插件来源与脚本声明](2026-11-22-plugin-source-import-go.md)部分重叠：持有声明、哈希、文件与授权事务规则，本篇建立模块校验边界。
- [脚本能力与设置](2026-10-26-script-plugin-capabilities-v2.md)保留产品权限与 ABI 决定，本篇不改变任何能力、默认值或资源预算。

## Alternatives considered

- 调用现有会话绑定接口，可以复用已公开符号，但会建立会话状态、触及存储回调及旧实例写回，不符合管理动作只校验的语义。
- Go 独立校验 Wasm 可以去掉一次本地函数调用，但必须重复 wasmi 的提案开关、模块 ABI 与资源限制；接受集合漂移会使管理端授权的包无法运行。

## Verification

- 默认特性与桌面脚本特性的 `script_validation_abi` 测试验证参数、输出不变、错误和成功结果；成功测试包含会陷入的初始化代码，证明不调用初始化。
- 14 类模块与声明组合直接对照运行时校验，结果完整相同；生成 C 头通过 C11 与 C++17 编译。
- Go 的真实动态库测试覆盖成功、空模块、WAT 拒绝、过大模块、内存边界、未知能力及并发调用，旧版本符号组测试明确拒绝校验而不误报成功。
- `msime_engine_static` 的 Go 测试链接同一份真实 Rust 静态库并通过；另以旧 ABI 1.14 的 Host API 打开动态绑定，确认新符号组不可用而旧库正常打开。
- `cargo test -p msime-engine-capi --lib library_version_follows_the_abi` 核对 ABI、库与 pkg-config 版本一致。
- `cargo clippy -p msime-engine-capi --features scripts --test script_validation_abi -- -D warnings` 和不启用 `scripts` 的同命令通过；同时补齐同 crate 三个既有 unsafe 导出的 Safety 文档，未屏蔽检查。

- ABI 1.16 的 `build_info_abi` 在默认特性和 `scripts` 下核对实际编译期条件及 NULL 输出。Go 真实动态与静态绑定核对构建位，实际打开旧 ABI Host API 确认构建信息为 Unsupported；导入行为覆盖已知允许、已知拒绝、未知及查询故障。

## Consequences

管理端不再需要建立会话或复制 Wasm 判定规则，原有 wasmi 接受集合和模块错误详情保持。代价是新增一个兼容 ABI 版本，同时维护生成头、版本元数据、Go 动静态符号表及测试。模块问题与 ABI 调用错误是两种不同返回，Go 不能把不支持或调用失败当作校验通过。真实桌面与设备端授权验收仍未完成，独立校验通过不能声称完整迁移完成。
