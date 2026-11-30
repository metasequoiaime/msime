# Agent Note: 将用户词条镜像业务迁移到 Go

Status: implemented

## Problem

`user_words_mirror` 已经经过 Go dispatcher，但实际的寄存器状态、混合逻辑时钟、批量合并、墓碑回收和共享发布文件仍全部回退 Rust。HarmonyOS 的设置应用与键盘因此仍依赖 Rust 业务，Go 核心没有覆盖这条跨沙箱数据边界。

## Decision

Go 新增 `core/userwords`，按现有 `msime-user-words` v1 格式实现词条身份校验、HLC、首次并集、最后写入者胜、键盘大批删除保护、批量应用、忙时延期、墓碑回收和确定性 JSON 编解码。`core/svc/user_words_mirror.go` 用已有 `PersonalDictionaryEngine` 和维护租约适配 Engine 词库，读取时保留每条词的权重，删除请求的 `Previous` 必须带回该权重，新增请求的零值仍交给 Engine 使用默认权重。settings-nsgo 的 purego transport 也提供同一份个人词库适配器和维护租约，`user_words_mirror` 默认执行 Go 业务；没有 Go 引擎时仍按方法回退到 Rust。

发布文件保持原有数组元组格式、字段顺序、大小限制和 `0640` 权限。收到的发布记录必须使用规范化编码，状态文件损坏时从空状态开始，第一次运行不删除本机词条。每个应用批次最多 128 条，输入法侧的大批删除继续保留原有保护阈值。成功删除后立即把本机状态标为已无此词，已确认的墓碑可在本轮回收。没有对方确认时，不在本机的墓碑按时间戳及词条顺序保留最新的 20,000 条，独立于寄存器总数上限。

## Alternatives considered

- **继续把完整调用留在 Rust，只在 Go 做形状校验。** 这保留了原行为，但 Go 仍没有接管 HarmonyOS 的词条状态和持久化业务，不能满足逐入口迁移，因此没有采用。
- **在 Go 中重新设计一套状态文件格式。** 这会让两个进程和旧版 Rust 之间无法共享发布文件，升级时还会把墓碑解释成新增词，因此沿用 Rust 已发布的 v1 格式。

## Consequences

Go 核心现在可以在不启动 Rust dispatcher 的情况下完成用户词条镜像，定向测试覆盖首次并集和键盘大批删除保护。Engine 的个人词库 API 目前按条编辑，批次在同一维护租约内顺序提交，底层 API 不提供事务式批量写入时仍可能在中途失败，状态会保存已经确认的结果并把剩余改动留到下一轮。`dictionary_sync`、社区和 AI 业务仍由各自的 Rust fallback 提供，后续切片继续复用同一 dispatcher 边界。
