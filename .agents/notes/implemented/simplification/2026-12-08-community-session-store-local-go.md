# Agent Note: 社区注入会话的本地打包预检走 Go

Status: implemented

## Problem

社区请求使用 `session_store` 时，本地候选皮肤打包预览、补预览图、补许可和插件打包预览没有访问账号或网络，却在请求分派中落入原生完整社区边界。这样会让纯本地操作依赖 Rust 社区服务，也使注入会话和目录会话的本地行为不一致。

## Decision

四个本地操作统一通过 `communityLocalCall` 处理。`session_store` 只作为账号会话字段存在时也直接使用 `skins_directory` 或 `state_root`，复用已有 Go 皮肤编辑器和插件打包器。目录校验、插件脚本引擎缺失和现有错误码保持在 Go 边界内。

## Alternatives considered

继续让 `session_store` 请求经过完整社区 Engine 可以覆盖尚未迁移的远程键盘皮肤服务，但本地打包操作不需要会话、网络或远程服务，保留这条路径会扩大 Rust 边界，因此不采用。

## Consequences

移动宿主可以在不调用社区 Rust ABI 的情况下完成本地打包预览和皮肤修复。候选皮肤与插件的远程操作、键盘皮肤社区服务和宿主注入会话存储仍保留各自现有边界。
