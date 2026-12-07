# Agent Note: 本地翻译接入窄引擎边界

Status: implemented

## Problem

`local_translation`、批次、查询和取消虽然已经由 Go 做输入校验，但任务仍通过通用 `Deps.Rust` caller 转发。这样本地翻译区域无法声明自己的宿主能力，设置应用、iOS 和独立 bridge 只能依赖总 Rust 路由存在。

## Decision

新增 `LocalTranslationEngine` 窄接口。Go 本地翻译区域只调用这个接口，桌面 host-api、旧 settings-host、iOS dispatch transport 和独立 core bridge 分别注入自己的适配器。适配器继续调用宿主已经提供的本地翻译 ABI，任务校验、取消入口和错误边界由 Go 持有。

## Alternatives considered

直接删除本地翻译的 Rust 调用会让模型推理消失，导致已安装模型也无法工作。把任务继续挂在通用 `Deps.Rust` 上虽然改动较小，但保留了区域对总 Rust caller 的隐式依赖，因此不采用。

## Consequences

本地翻译区域不再依赖 `Deps.Rust` 或 `localTranslationRustBoundary`。宿主仍负责实际模型推理，后续可以替换 `LocalTranslationEngine` 的实现而不改 Go 请求校验和调度代码。
