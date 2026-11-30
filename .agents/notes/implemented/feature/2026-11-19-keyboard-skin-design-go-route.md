# Agent Note: 键盘皮肤设计入口迁到 Go

Status: implemented

## Problem

`keyboard_skin_design` 的目录读取、模板选择、背景套用和对比度优化都是离线纯逻辑，但入口仍由 Rust host-api 处理，Go 核心无法独立服务键盘皮肤编辑器。

## Decision

Go 内嵌现有 `resources/keyboard-skin-presets.json`，复用共享偏好层的 `TouchKeyboardSkinDesign` 严格校验，并复用主题层的 WCAG 亮度和可读文字计算。`catalog`、`reset`、`template`、`background` 和 `optimize_contrast` 五个操作保持 Rust 的有界请求、未知字段拒绝、索引检查和输出结构。`MSIME_CORE_ROUTE=keyboard_skin_design=rust` 仍可逐方法回退。

## Alternatives considered

把模板和背景值复制进 Go 源码会让资源清单出现第二份手工表，容易和发布资源漂移，因此直接内嵌同一份仓库 JSON。只迁移目录查询而保留设计变换在 Rust 无法完成业务层迁移，所以五个离线操作一起迁移。

## Consequences

键盘皮肤编辑器的离线设计变换进入 Go，Rust 不再参与这些请求。预设 JSON 变更需要同步嵌入副本并复跑 Rust/Go 差分。该切片不访问网络、不写偏好，也不涉及真机设备状态。

## Verification

新增 Go svc 和 router 测试，覆盖目录、模板、重置、背景、对比度、非法设计和 Rust 回退。相关 Go 测试通过，完整 Rust/Go 差分和 Android 真机验收尚未运行。
