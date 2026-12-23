# Agent Note: 语音与更新单测进 PR CI

Status: implemented

## Problem

`msime-client-providers` 的单测（语音数字规整、识别会话、本机模型、更新安装包下载校验、词库更新等）整套只在 Android 设备作业里由 `build-core-test.sh` 运行，而共享 Rust 的改动在 PR 上不触发设备作业，要等合并后的 push。Linux 资源集成作业设了 `MSIME_SKIP_RUST_TESTS`，跳过容器里的 `cargo test`；Windows 设置作业只挑了 `voice::local_models`。#12566、#12568、#12570 这类只改语音或更新的 PR 因此全绿也不代表测试跑过，合并前只能手动触发一次设备作业。`msime-client-providers` 在 `tests/` 下的集成测试连设备作业也不跑，那里只有 `--lib`。

## Decision

`ci-platforms.yml` 有独立作业 `client-providers`（显示名 `Voice and update tests`），在 Linux runner 上跑：

- `cargo test --locked -p msime-client-providers --tests`：lib 单测和集成测试。
- `cargo test --locked -p msime-client-services --lib update_check::`：版本检查与后台检查，并要求至少跑到一条。

触发条件是 `Decide platform scope` 的输出 `client_providers`：共享路径（`crates/`、`shared/`、工作区清单、工具链等）或 `resources/` 下任何文件。`client-providers` 在编译期内嵌语音运行时锁、本机识别模型目录和词库锁，这些文件多数不算共享路径，沿用引擎作业的条件会漏掉它们。`scripts/test-ci-platform-routing.py` 从源码里取出内嵌的文件，逐个核对都会触发。

作业总会启动，无关改动只走「unchanged」一步，以后要设成必需检查时不会卡在 Expected。

## Alternatives considered

- **接在 `Rust engine` 作业后面**：最强的理由是复用同一份编译产物，不多占一台 runner，`client-core` 的[偏好单测](2026-11-05-client-core-preference-tests-in-ci.md)就是这样做的。没有采用：它的步骤是串行的，会拉长这个作业；引擎测试先失败时语音和更新测试也不会跑；触发条件也不同。
- **在 PR 上跑设备作业**：能在真正的 Android 上跑到同一套测试。没有采用：每次要启动模拟器、编 APK，只为一套不依赖设备的测试不值得。Android 特有的文件权限仍由合并后的设备作业守着。
- **去掉 Linux 资源集成作业的 `MSIME_SKIP_RUST_TESTS`**：不用写新作业。没有采用：它会把六个 crate 的整套测试放进已经是 Linux 侧最慢的作业，而且容器里没有 sccache。

## Consequences

- **收益**：语音或更新的回归在引入它的 PR 上就变红。
- **代价**：共享路径或 `resources/` 有改动的 PR 多占一台 8 核 runner 几分钟；它与其他作业并行，不增加 PR 的总等待时间。
- **未覆盖**：`msime-client-services` 其余模块、`msime-client-base` 和偏好以外的 `msime-client-core` 仍只在设备作业里整套运行；`msime-host-api` 里更新下载的 C 接口测试不在这里跑。
