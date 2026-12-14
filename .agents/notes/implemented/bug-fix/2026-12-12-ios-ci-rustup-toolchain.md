# Agent Note: iOS CI 使用任务独立的 Rust 工具链

Status: implemented

## Problem

#12321 的两个 arm64 任务在打包词库时分别遇到 `cargo` 未安装和组件冲突。#12357 的[设置与皮肤任务](https://github.com/metasequoiaime/msime/actions/runs/49083285813/job/150983005724)再次在相同的主线提交上失败。日志显示 `rustup` 在恢复未完成的安装时尝试移除旧组件，随后因已有 `bin/cargo-clippy` 回滚。对同一个残缺目录重试仍可能遇到同一文件。Intel 手写任务也需要用宿主的 `cargo` 打包词库。

## Decision

三个 iOS 任务在首次使用 Rust 前执行 `platforms/ios/scripts/ci-rustup.sh`，在各自的 `RUNNER_TEMP` 中创建唯一的空目录作为 `RUSTUP_HOME`。安装沿用[现有重试入口](../process/2026-11-02-ci-rustup-install-retry.md)，从仓库根读取固定工具链。两个 arm64 任务同时安装 `aarch64-apple-ios-sim`，Intel 任务只安装宿主工具链。全部成功后才将同一目录写入 `GITHUB_ENV`，供后面的词库打包和宿主库编译复用。两份安装脚本的改动都触发 iOS 构建。

## Alternatives considered

- 复用预装目录可以减少下载量，但安装器的网络重试不能解除已有文件冲突。
- 先卸载再重装可以回收损坏的文件，但会改动镜像工具链，且残缺组件的文件清单未必完整。

## Consequences

每个任务都要下载固定工具链，任务结束由运行器清理临时目录。原有 Cargo 缓存和 sccache 设置保持不变。合成测试使用带空格的路径和残留的 `cargo-clippy`，分别执行带目标和不带目标的安装，验证目录互不复用、目标安装和后续环境使用相同目录、预装目录保持原状。PR 只实际运行 arm64 主任务，设置与皮肤、手写两项仍需在主线定时运行中验收。
