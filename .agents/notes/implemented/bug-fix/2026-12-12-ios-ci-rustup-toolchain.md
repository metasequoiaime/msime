# Agent Note: iOS CI 显式安装 Rust 工具链

Status: implemented

## Problem

#12321 的 iOS CI 两个 job 都在 `Package iOS dictionary` 中直接调用 `cargo`，并在后续调用 `rustup target add`，但 workflow 没有显式安装 `rust-toolchain.toml` 指定的工具链。2026-12-11 的 Depot runner 保留了一个只有部分组件的 `1.97.1-aarch64-apple-darwin` 状态：主 job 在自动补装 clippy 时遇到 `bin/cargo-clippy` 冲突，另一个 job 直接报 `cargo` 未安装，两个 job 都在构建前失败。

## Decision

两个 iOS job 在第一次 Swift 测试和 Rust 资源打包前调用仓库已有的 `scripts/rustup-install.sh aarch64-apple-ios-sim`。该入口读取仓库固定的 toolchain，带有限网络重试，并在同一成功路径安装模拟器 target；后面的 host library 步骤继续复用相同 target。这样 runner 的缓存状态不会决定 `cargo` 是否存在，两个 job 的 Rust 环境保持一致。

## Alternatives considered

- 继续依赖 runner 预装工具链。失败运行证明预装状态可能只有 `rustc` 或残缺组件，不能作为 CI 契约。
- 在 workflow 中分别写 `rustup toolchain install` 和 `rustup target add`。这会复制重试和 pinned-toolchain 读取逻辑，且两个 job 容易再次漂移；仓库已有入口能同时处理两者。

## Consequences

iOS CI 在资源示例、词库暂存和 host library 构建前都具备 `cargo` 与 `aarch64-apple-ios-sim`。首次运行会增加一次工具链检查/下载时间，但 transient rustup 网络失败由统一入口重试；后续 target 安装步骤仍可复用缓存。TestFlight 测试中模拟的 `/nonexistent/notes.md` 报错是预期的失败路径断言，不是本次红灯根因。
