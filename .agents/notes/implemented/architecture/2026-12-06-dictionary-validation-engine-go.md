# Agent Note: 个人词条规范化移出 Rust Engine

Status: implemented

## Problem

`dictionary_validate` 和普通词库导入的词条规范化原先经 `DictionaryValidationEngine` 调用 Rust C ABI。桌面、桥接和 iOS 的 Go 路由虽然已经接管了入口，真正的校验仍在 Rust，设置进程因此继续依赖 native engine。

此前的[词条校验 Go 路由笔记](2026-11-20-dictionary-validate-go-route.md)选择复用 Engine，理由是复制规则会和 Engine 漂移。本次“native engine 全部迁到 NSGo/Go”的目标把这项边界改为迁移工作，Go 必须拥有同一份无状态规范化规则。

## Decision

`core/dictionary` 的共享校验器执行个人新词规则，并由 `core/svc` 的 `dictionary_validate` 与标准词库导入共同调用。校验覆盖权重、UTF-8 和长度、控制字符、拼音完整音节与字数、三版五笔、快捷短语、英文和粤拼规范化。拼音音节集合复用 `core/shuangpin` 的固定 421 项表，粤拼按 Engine 的字母、声调和分隔符规则规范为空格分隔。

生产启动路径不再向 Go 路由注入 `DictionaryValidationEngine`，共享服务也不再保留这个 Rust 适配接口，所以这些请求不会再调用 Rust ABI。双拼表读取与校验继续复用现有 Go 实现，Engine facade 的同名辅助方法改为调用 Go 表并保留未知方案的错误状态。

## Alternatives considered

继续经 C ABI 复用 Rust 校验器能避免规则复制，但无法满足 native engine 迁移目标，并让相同的纯数据校验继续依赖动态库。只把设置路由改成 Go、保留导入和桥接的 native 注入，会留下多个入口的行为分叉，因此这次让设置校验和导入共用一个 Go 包。

## Consequences

无动态库的 Go core 也能校验个人词条和生成导入预览。规则现在由 Go 与 Rust 各自维护，新增词种类或校验规则时需要同步两边，并用 Rust golden 或 ABI 对照测试复核。数据库读写、个人词库维护租约和输入会话仍属于后续迁移切片，本次没有伪装成已经完成。
