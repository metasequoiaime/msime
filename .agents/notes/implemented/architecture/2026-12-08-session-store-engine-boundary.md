# Agent Note: 会话存储接入窄引擎边界

Status: implemented

## Problem

账号、云同步和云剪贴板区域直接把 `Deps.Rust` 作为 `session_store` 的调用者。宿主注入存储的读写、删除和跨进程锁其实是独立 ABI，继续依赖总 Rust caller 会让这些业务区域无法声明和替换自己的存储能力。

## Decision

新增 `SessionStoreEngine` 窄接口，并让宿主 transport 和独立 core bridge 注入该接口。会话存储后端集中通过它发送原始 `session_store` 请求，保留现有编码、错误映射、布局、锁顺序和共享会话语义。测试兼容适配只留在后端构造函数，便于现有 wire fake 覆盖协议细节。

## Alternatives considered

把 `session_store` 的 JSON、锁和错误处理复制到每个账号区域会扩大重复代码并破坏同一 store 的锁不变量。继续让每个区域调用 `Deps.Rust` 改动更小，但无法形成可替换宿主边界，因此不采用。

## Consequences

账号和云同步业务通过显式会话存储能力运行，桌面、iOS、旧 settings-host 和 bridge 都有对应适配器。后续可以在不修改业务区域的情况下替换宿主存储实现，现有 Rust caller 仅作为测试兼容输入保留。
