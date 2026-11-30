# Agent Note: 键盘皮肤试用恢复入口迁到 Go

Status: implemented

## Problem

`keyboard_skin_trial` 的 `finish` 和 `restore_pending` 只处理偏好文件旁的崩溃恢复记录，却仍由 Rust 服务。试用入口已经写入同一份记录，Go 核心需要能安全结束或恢复它。

## Decision

Go 复用现有偏好存储的版本 CAS、私有目录和独占锁，读取 `KeyboardSkinTrial.json`，验证 UUID、名称、设计和历史主题字段。`keep` 只删除记录，放弃试用时在当前偏好仍匹配试用设计的前提下恢复原主题、皮肤槽位和键盘设计，若状态已被其他操作改变则只清理记录并保留当前偏好。没有待处理记录时返回当前 revision，保持 Rust 的幂等行为。

## Alternatives considered

把试用记录交给设置宿主自行读写会复制锁和恢复规则，崩溃恢复时也可能绕过偏好 revision。只删除记录会让放弃试用留下临时设计，因此采用 Go 复用共享偏好存储完成完整恢复。

## Consequences

键盘皮肤试用的结束和恢复进入 Go，Rust 仍负责开始试用和写入记录。Go 与 Rust 共享记录文件名、锁名、偏好 CAS 和错误码。该切片没有真机依赖，但需要后续 Rust/Go 差分覆盖真实试用记录。

## Verification

新增无记录、损坏记录、路径校验和 Rust 回退测试。相关 Go svc/router 测试通过，完整 Rust/Go 差分和 Android 真机验收尚未运行。

后续 `community_skin_install` 已补齐开始试用的 Go 路径，见[社区皮肤安装迁到 Go](2026-11-20-community-skin-install-go-route.md)。
