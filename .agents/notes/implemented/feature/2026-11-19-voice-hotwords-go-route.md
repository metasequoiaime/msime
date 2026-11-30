# Agent Note: 用户词库语音热词入口迁到 Go

Status: implemented

## Problem

`voice_hotwords` 仍由 Rust host-api 通过词库分页读取用户拼音词条，再交给语音层生成离线识别热词。相邻的 `voice_hotword_correct` 已迁到 Go，但热词列表入口仍把业务路由和 Rust 词库读取绑在一起。

## Decision

Go 负责请求校验、分页边界、权重排序、拼音词条筛选和热词规范化。用户词库的目录、锁、格式和分页读取继续由 Rust 引擎 C ABI 的 `msime_engine_user_dict_list` 持有，Go 通过窄的 `VoiceHotwordsEngine` 接口读取记录，不复制词库存储实现。没有注入引擎时，`RouterOptions` 将该方法保持在 Rust，避免设置宿主或移动调用方缺少引擎时改变可用性。注入引擎的 macOS、Linux、Windows 和 Android 路由使用 Go，`MSIME_CORE_ROUTE=voice_hotwords=rust` 仍可逐方法回退。

## Alternatives considered

直接在 Go 中解析用户词库数据库可以让路由完全不依赖 C ABI，但会复制引擎的锁协议、代次路径和文件格式，破坏引擎作为词库唯一拥有者的边界。把完整请求转发给 Rust 再在 Go 中改写响应不能迁移读取业务，也无法让 Go 处理词库维护忙状态，因此采用窄引擎接口。

## Consequences

语音热词列表的请求编排和业务筛选进入 Go，Rust 只保留词库读取和并发访问控制。引擎未注入或读取失败时，设置桥接进程继续把请求交给 Rust，以保留既有错误分类；没有 Rust 回退的单元测试环境才返回 `dictionary maintenance busy`。

后续的回退清理见 [移除语音热词入口的 Rust 回退](../simplification/2026-11-21-voice-hotwords-remove-rust-fallback.md)。

## Verification

Go 语音、svc、router、engine 和 `msime-core-bridge` 测试通过，新增假引擎测试覆盖权重排序、非拼音词过滤、选项校验和 Rust 回退。尚未运行 Linux Rust/Go 词库差分语料，也未完成 Android 真机验收，因为 Pixel 3 XL 当前未连接。没有启动完整 Cargo 或 APK 构建。
