# Agent Note: 删除 local translation batch 的 Rust 导出

Status: implemented

## Problem

批量本地翻译的 Go 路由已接管业务入口，Host API 仍暴露没有真实调用方的 `msime_client_local_translation_batch` Rust C 导出。批处理内部仍被 Rust 的 `local_translation_query` 适配复用，不能误删内部 `translate` 逻辑。

## Decision

删除批量翻译的 Rust C 导出、头文件声明和 dispatch 行，保留 `batch::translate` 及 `local_translation_query` 的内部复用。重新生成 Host API 导出清单。

## Alternatives considered

- 删除整个 batch 模块。`local_translation_query` 仍通过它执行多个候选的共享推理，删除会破坏尚未迁移的 Rust query 适配，因此不采用。
- 保留 C 导出以兼容未知宿主。导出清单没有真实调用方，Go 已是该方法的 owner，因此不采用。

## Consequences

Host API 不再声明或导出批量本地翻译 C 函数，Rust 内部批处理代码仍服务于剩余 query 适配。Go 路由和本地翻译测试继续覆盖批量结果与错误边界。
