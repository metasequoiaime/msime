# Agent Note: 移除背单词入口的 Rust handler 回退

Status: implemented

## Problem

`vocabulary_review` 的 Go handler 已实现 Rust `ReviewAction` 的全部合法操作，包括读取、设置、作答、导入、删除、移除个人词条和重置。未知操作仍被转发给 Rust，导致错误请求绕过 Go 的参数错误契约，也让 handler 保留了已经没有对应业务缺口的依赖。

## Decision

直接 `vocabulary_review` 和设置应用的 `vocabulary.review` 扩展共用不带 Rust fallback 的动作处理函数。全部合法操作继续由 Go 执行，未知操作统一返回 `dispatch_invalid_params`。Rust 仍可通过 `MSIME_CORE_ROUTE=vocabulary_review=rust` 选择整方法回滚，显式路由回滚不受影响。

## Alternatives considered

继续把未知操作交给 Rust可以兼容未来尚未记录的动作，但这会把未定义输入变成隐式跨语言扩展点，无法证明 Go 与 Rust 的动作集合一致。删除整个 Rust 路由回滚会减少更多代码，但会破坏现有逐方法回滚能力，因此只收窄 handler 内部回退。

## Consequences

未知操作的错误码和错误详情由 Go 稳定控制，两个入口不再需要注入 `Deps` 才能注册。合法动作的存储、词书和进度逻辑没有改变，整方法的显式 Rust 回滚仍可用于故障恢复。

验证新增未知动作返回 `dispatch_invalid_params` 的服务测试，并继续运行背单词服务和路由测试。
