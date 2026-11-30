# Agent Note: 调试取消探针迁到 Go 路由

Status: implemented

## Problem

`debug.cancel_probe` 是调试 dispatcher 用来验证任务取消生命周期的最后一个入口。它的 `job.start` 结果会按请求模式报告可取消性，`job.cancel` 还要区分 cooperative、detached 和 unconfirmed 三种确认方式，不能只把探针函数搬到 Go 后复用固定的取消返回值。

## Decision

Go wire job 为方法保留按请求参数选择的取消策略。普通 Go job 通过 `JobOf` 取得当前任务，使自定义 job-required handler 能发送进度事件。取消策略在任务入队时确定，`detached` 立即返回未确认，`cooperative` 立即确认，`unconfirmed` 发送取消后最多等待一秒确认任务结束。`debug.cancel_probe` 按 Rust 的 `action`、`detached`、`unconfirmed` 和 `stubborn` 模式选择策略，保留参数上限、进度事件、超时和返回 envelope。

## Alternatives considered

- **所有模式都按 cooperative 返回** — 会把 detached 和 unconfirmed 的协议差异隐藏掉，调试任务无法继续验证取消边界，因此没有采用。
- **只迁移探针函数，不扩展 wire job** — `job.start.cancellable` 和 `job.cancel` 会继续使用固定策略，无法与 Rust dispatcher 的按请求行为一致，因此没有采用。

## Consequences

- 六个平台的 `debug.cancel_probe` 默认走 Go，`MSIME_CORE_ROUTE=debug.cancel_probe=rust` 仍可逐方法回退。
- wire 层新增了按参数选择取消确认方式的内部策略，既有 cooperative 和 detached job 的默认行为保持不变。
- 新增 svc、wire 和 router 合成测试，覆盖四种探针模式、确认窗口、任务结果和路由回退，没有触及界面、文件或真实输入。

## Verification

- `go test ./core/wire ./core/svc ./core/router`
- `go test -race ./core/wire ./core/svc ./core/router`
- `go test ./core/...`
- `go generate ./core/router`
- `pnpm run verify-notes`
