# Agent Note: Android 打字统计开关读取迁到 Go

Status: implemented

## Problem

Android 输入宿主读取 `typing_statistics_enabled` 时仍经 Rust dispatcher。这个入口只需要从宿主给出的统计目录读取 `typing-statistics.json` 的 `enabled` 字段，但仍必须遵守 Rust 入口的绝对路径、私有目录、锁文件、有界读取和 `-1` 无效哨兵约定。

## Decision

Go 在 `core/svc/typing_statistics_enabled.go` 注册同名 `i32` 方法。处理器使用现有 `storage` 打开并校验目录，使用 `filelock` 独占 `typing-statistics.lock`，使用 `boundedio` 将统计文件限制在 64 MiB 内，再用 `sjson` 读取 `enabled`。统计文件不存在时返回 `0`，读取、锁、路径、大小或 JSON 失败时返回 `{ok:false,error:"invalid"}`，与 Rust dispatcher 对 `-1` 的包装一致。

路由表只在 Android 将该方法切到 Go，iOS 和桌面继续使用 Rust。这样先覆盖真实 Android 宿主，不把尚未迁移完整打字统计存储模型的桌面设置链路一起切换。`MSIME_CORE_ROUTE=typing_statistics_enabled=rust` 仍可逐方法回退。

## Alternatives considered

直接在桌面和 Android 全平台切换的覆盖面更大，但 Go 目前没有完整的打字统计写入和校验模型，桌面设置链路仍由 Rust 管理统计文件，因此这次保留桌面 Rust 路由。复制一套新的文件锁或用 `os.ReadFile` 更短，但会绕过仓库已有的符号链接、私有文件和跨语言锁约定，因此没有采用。

## Consequences

Android 的 Go core 已经拥有这个无网络读取入口，Rust 回退仍可在线切换。统计文件的其他字段继续由 Rust 统计存储模型解释，Go 入口只读取开关字段，未知字段仍由 `sjson` 按宽松结构规则跳过。Android 目标的 Go 单测和路由测试可以在真机上直接运行，完整 APK 没有因本切片重新构建。

验证覆盖了 Go race 测试、`go vet`、Android arm64 交叉编译、Pixel 3 XL（serial `8AFY0K0SC`，API 31）上的 `core/svc` 读取测试和路由回退测试。全量 `core/...` 仍有既有 `TestReplayRecordedLinuxReadAloudEnvironment` 失败，未归因于本切片。
