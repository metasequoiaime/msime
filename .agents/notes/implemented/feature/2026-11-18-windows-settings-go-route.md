# Agent Note: Windows 设置查询切到 Go 路由

Status: implemented

## Problem

Go 已经实现 Windows 设置宿主的路径解析、能力查询、皮肤与个人词库只读查询、草稿状态和首次运行状态，路由表仍把这些入口交给 Rust。Windows 设置进程因此没有使用已完成的 Go 业务逻辑。

## Decision

把 `settings.host_paths`、`settings.host_capabilities`、`settings.restored_draft`、`settings.read_skin_stylesheet`、`settings.export_personal_vocabulary`、`settings.oobe_status` 和 `support.app_info` 的 Go 路由范围扩展到 Windows。macOS 和 Linux 的现有 Go 路由保持不变，Android 和 iOS 继续使用 Rust。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。

新增 Windows 目标路由入口测试，覆盖每个方法的 Go 参数错误响应和逐方法 Rust 回滚。由于当前环境没有 Windows 真机，测试通过 `GOOS=windows` 交叉 vet 和目标编译验证，PR 继续标记 Windows 真机验收待补。

## Alternatives considered

继续让 Windows 使用 Rust 可以避开真机验收缺口，但会让跨平台已有的 Go handler 在 Windows 永远不可达。只扩展只读查询而保留 `settings.save_preferences` 会产生混合 owner，保存入口已经具备 Windows handler 并在前一切片切换，因此本切片保持同一 settings area 的 Go 路由一致性。把双拼方法一并扩展到 Windows 会绕过当前 Engine 注入门控，故仍保留其现有范围。

## Consequences

Windows 设置查询和应用信息请求默认进入 Go，路径、能力、状态和资源结果复用同一套跨桌面实现。Windows 真机仍需在 PR 合并前补验，完整 Rust/Go 差分回放仍需在 bridge oracle 重建后重跑。

## Verification

运行 Linux/macOS router 与 svc 测试、Windows `GOOS=windows go vet`、Windows 目标测试编译和 `pnpm run verify-notes`。本切片未完成 Windows 真机验收。
