# Agent Note: 自定义翻译候选计划迁到 Go

Status: implemented

## Problem

`custom_translation_plan` 在发起翻译请求前筛选可见候选，判断目标语言、候选来源、文本类型并去重。它是无网络、无凭据的纯逻辑，但桌面仍通过 Rust dispatcher 运行。

## Decision

macOS、Linux、Windows、Android 和 HarmonyOS 默认由 Go 处理。Go provider 复用支持语言、256 字符文本上限、英文和中文可翻译谓词、候选来源白名单以及请求项去重规则。iOS 继续由 Rust 处理，因为当前 iOS 原生桥没有 `custom_translation_plan` 入口。

## Alternatives considered

只在 svc 中写一套字符串判断会让翻译响应解析和候选计划使用不同规则，因此把谓词与计划模型放进已有 `core/providers/translation`。只切换路由并调用 Rust 不会迁移候选筛选业务，因此不采用。

## Consequences

桌面、Android 和 HarmonyOS 候选翻译计划进入 Go，不执行网络请求，也不接触凭据。候选项的来源语言、目标语言和大小写归一化保持原协议。

## Verification

provider、svc、router 测试覆盖语言边界、英文/中文混合文本、emoji 拒绝、来源白名单、去重和逐方法 Rust 回退，HarmonyOS 构建标签另有默认 Go 与 Rust 回退测试。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
