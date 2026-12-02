# Agent Note: Android 云同步旧状态导入迁到 Go

Status: implemented

## Problem

`cloud_sync.import_legacy` 的 Android 分支仍由 Rust 解析旧版 `SharedPreferences`。Go 已经负责 iOS 旧状态导入和云同步状态文件落盘，Android 升级路径仍跨越两套状态格式和导入接受规则。

## Decision

Go 解析 Android `msime_sync_v1` 与 `msime_cloud_sync_status` 的合成对象，读取开关、登录类型、账号、各分区游标、代次、清理代次、常用语未持有摘要和时间字段。只有两份状态的 `binding_generation` 相同，才采纳状态辅助时间和皮肤裁剪提示。词库存在游标时读取快照队列，若存在同账号尚未应用的请求则记录 `activation`，无法证明队列状态时清除词库游标，避免首次同步覆盖云端。最终复用现有状态导入接受、加代次和 `import_closed` 写入逻辑。Android 与 iOS 同时存在、格式无法解析或缺少必要对象时继续保留 Rust 边界。

## Alternatives considered

继续让 Android 导入走 Rust 可以避免复制旧字段映射，但会让 Go 云同步状态文件无法统一接管升级入口。导入词库游标时忽略快照队列更简单，却可能把未激活的云端快照误判成已同步，因此保留队列证明检查。

## Consequences

Android 升级后的旧云同步状态可由 Go 直接写入统一状态文件，Android 与 iOS 的导入接受规则一致。完整同步运行、提交和快照激活仍由 Rust 负责。

## Verification

新增 Go 单测覆盖 Android 状态字段、绑定代次、常用语摘要和快照激活标记，新增 svc 测试确认有效 Android `import_legacy` 不调用 Rust。提交前运行定向 cloudsync/svc 测试、竞态测试、`go vet ./core/cloudsync ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
