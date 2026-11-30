# Agent Note: 本地语音模型清单入口迁到 Go

Status: implemented

## Problem

`voice_local_models` 只读本地模型目录和内嵌的固定清单，却仍由 Rust host-api 处理。设置页无法在 Go 核心中独立读取模型状态，模型下载、安装和删除入口也因此无法按查询入口逐步迁移。

## Decision

Go 内嵌仓库已有的 `resources/local-asr-models.json`，按 Rust 的字段映射生成模型状态、默认模型、内存估算和本地导入文件列表。根目录只接受绝对路径并检查符号链接，模型目录必须是真目录，`msime-model.json` 必须是普通文件才标记为已安装。下载、校验、解压、锁和取消流程继续留在 Rust，`MSIME_CORE_ROUTE=voice_local_models=rust` 继续支持逐方法回退。

## Alternatives considered

让 Go 直接调用 Rust 的完整模型模块可以避免复制清单映射，但会保留查询入口对 Rust 的依赖。读取模型目录中的任意文件推断状态会绕过固定清单并可能接受未审计模型，因此只使用编译期内嵌清单和固定标记文件。

## Consequences

模型清单查询和安装状态判断进入 Go，Rust 仍是安装状态发布和下载流程的唯一拥有者。Go 二进制增加一份现有清单副本，清单变更必须同步资源文件并通过 Go/Rust 差分验证。当前路由对四个平台开放，未注入 Go 核心的旧宿主仍可通过现有 Rust 路径运行。

## Verification

新增模型清单、默认模型、内存换算、导入文件、已安装标记和符号链接根目录测试，Go provider、svc、router 测试已通过。尚未运行完整 Rust/Go 模型清单差分，Android 真机仍未连接，也未启动完整 Cargo 或 APK 构建。
