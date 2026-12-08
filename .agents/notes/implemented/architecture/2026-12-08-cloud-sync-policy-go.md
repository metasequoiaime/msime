# Agent Note: 云同步纯策略切片接入 Go

Status: implemented

## Problem

云同步 `run/commit` 仍由 Rust 编排，但 Go 入口已经复制了触发器和回答值的合法性判断。节流、首次/增量模式、云端清空和词库保护等无副作用规则仍只有 Rust policy，后续 Go 编排若继续各自复制会产生规则分叉。

## Decision

新增 `core/cloudsync` 纯策略包，承载首次/增量模式、节流、提示时间、云端修订变化、云端清空、词库首次同步和上传阻塞判断，并由 `cloud_sync` 请求校验复用触发器与回答值。策略包不读写文件、不联网、不调用宿主 Engine。

## Alternatives considered

- 继续把合法性和节流常量留在 `svc`。改动小，但会让后续状态机迁移继续产生第二份规则。
- 直接把完整云同步状态机一次迁到 Go。它还依赖网络会话、宿主写回、快照队列和提交租约，切片无法独立验证。

## Consequences

Go 已拥有可复用且有单元测试的云同步纯策略，当前 Rust `run/commit` 的网络和提交 owner 保持不变。皮肤库的预算、数组格式判断、按更新时间裁剪和按 `id` 合并，状态行优先级和相对时间格式，个人词条的词种归一化、分批去重、导入权重边界和身份编码，网络、服务端和本地失败文案，设置本地键剔除、字段表过滤和类型检查，常用语合并结果清理，同步一轮的节流、退避、租约和关闭同步门槛，探针完成后的分类模式决策，以及提交标记和冲突重试门槛，也由同一策略包持有。依赖 Engine 的词码规范化继续留在引擎边界。后续状态机切片可以直接复用这些模式和时间规则。

## Verification

- `go test ./core/cloudsync ./core/svc -count=1`
- `go vet ./core/cloudsync ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
