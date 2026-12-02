# Agent Note: 收口插件 mentions 无效请求的 Rust 回退

Status: implemented

## Problem

插件 `load_mentions` 和 `save_mentions` 的有效操作已经由 Go 完成。动作字段解析失败时，入口仍把无效请求交给 Rust，导致 Go 已拥有的文件读写边界出现无意义的旧 owner 回退。

## Decision

两个 mentions 操作在动作无法按 Go 契约解析或操作名不匹配时直接返回 `invalid`。有效请求继续调用 Go 的 mentions 存储实现，其他插件操作的既有回退保持不变。

## Alternatives considered

继续回退 Rust 可以保留旧入口的宽松解析，但会让无效请求绕过 Go 的参数边界。把所有插件操作一起改成无回退会扩大范围，且脚本包仍有明确的 native 能力缺口，因此只收口 mentions 两个动作。

## Consequences

无效 mentions 请求不再触发 Rust，返回稳定的 `invalid` 错误。有效 mentions 文件读写行为保持不变，脚本和其他尚未迁移的插件路径继续按现状处理。

## Verification

新增测试覆盖两个 malformed mentions 动作，断言返回 `invalid` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/plugins`、笔记门禁和差异检查。
