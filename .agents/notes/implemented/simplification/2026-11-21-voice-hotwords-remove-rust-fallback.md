# Agent Note: 移除语音热词入口的 Rust 回退

Status: implemented

## Problem

`voice_hotwords` 已由 Go 负责请求校验、用户词库分页结果整理和热词生成，但入口仍在引擎缺失、选项解析失败或词库读取出错时调用 Rust。核心桥和 NSGo transport 都会注入 `VoiceHotwordsEngine`，这条回退让同一个入口保留两套业务错误路径，也使 Go 路由在引擎异常时无法稳定地表达自己的边界。

## Decision

`voice_hotwords` 始终由 Go 处理。没有注入 `VoiceHotwordsEngine` 时返回 `engine_unavailable`，无效的嵌套选项返回 `invalid dictionary options`，引擎读取失败返回 `dictionary maintenance busy`。请求大小、分页上限、权重排序、拼音筛选和热词规范化保持现有 Go 行为。Rust 仍可通过路由配置作为整个方法的显式回滚目标，但 Go handler 不再主动调用 Rust。

## Alternatives considered

继续保留 Rust 回退可以在宿主忘记注入引擎时维持旧行为，但实际启动入口都已提供同一进程的引擎适配器，继续保留会掩盖依赖注入错误，并让引擎错误分类随 Rust 实现变化。把词库读取复制到 Go 可以去掉 Engine 接口，但会重复锁协议、目录校验和词库格式，因此不采用。

## Consequences

热词入口的默认路由不再因为缺少引擎而绕过 Go，调用方能得到稳定的 `engine_unavailable` 或 `dictionary maintenance busy` 错误。直接调用 `voiceHotwordsRegister` 的测试和未完成注入的实验宿主需要提供 `VoiceHotwordsEngine`，否则必须处理 `engine_unavailable`。现有 Rust 方法仍保留在路由表中，显式回滚不受影响。

验证覆盖了无引擎和引擎读取失败时均不调用 Rust，以及正常分页排序和无效选项路径。
