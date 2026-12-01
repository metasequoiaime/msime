# Agent Note: 拒绝打字统计未知动作的 Rust 回退

Status: implemented

## Problem

Go 的 `typing_statistics` 已覆盖正式的读取、写入、汇总和上传状态动作，但未知 `operation` 仍被转给 Rust。这样未定义请求会绕过 Go 的入口边界，并保留一条没有业务价值的 Rust handler 回退。

## Decision

未知 `typing_statistics` 动作直接由 Go 返回 `invalid typing statistics request`，不调用 Rust。正式 action 的存储、统计和上传行为保持现状，显式路由回退仍可用于已知 action 的兼容场景。

## Alternatives considered

继续把未知动作交给 Rust可以兼容未来尚未接入 Go 的枚举，但未知动作不是已发布的协议能力，Rust 只会把它解析成无效请求。保留这条回退会让错误边界随实现漂移，因此没有采用。

## Consequences

打字统计入口的正式动作集合由 Go 独立拒绝未知值，减少一次 Rust dispatcher 调用和一条隐式实现分支。未来新增 action 需要先在 Go 中加入处理和测试。

## Verification

服务测试确认未知 action 返回 `invalid typing statistics request`，Rust caller 未被调用。现有打字统计读写、汇总、上传和状态测试继续覆盖正式动作。
