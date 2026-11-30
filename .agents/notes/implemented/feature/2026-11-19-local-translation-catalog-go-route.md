# Agent Note: 本地翻译模型目录迁到 Go

Status: implemented

## Problem

`local_translation_catalog` 向桌面设置和宿主返回本地翻译模型的固定来源、许可、资源包、模型名称、大小和支持语言。目录本身不执行推理，也不读取模型文件，但桌面调用仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 返回完整目录，保留固定资源包标识、PLaMo 来源与许可、模型大小和 53 个语言项。模型下载、摘要校验、推理和移动端宿主边界继续由现有 Rust/宿主逻辑负责。

## Alternatives considered

让宿主各自拼接模型元数据会使设置页、macOS、Linux 和 Windows 出现漂移。直接迁移模型推理会越过本切片的目录边界，因此不采用。

## Consequences

Go core 可以独立回答本地翻译目录查询，资源安装和推理仍沿原边界运行。测试只使用编译期固定元数据，不访问网络或真实模型。

## Verification

svc 测试覆盖模型合同和完整语言数量，router 测试覆盖桌面默认 Go 与 Rust 回退。提交前运行 Go 普通/race/vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
