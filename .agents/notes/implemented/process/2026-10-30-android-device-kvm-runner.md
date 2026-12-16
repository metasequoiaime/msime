# Agent Note: Android 设备作业按实际 KVM 支持选择 runner

Status: implemented

## Problem

[Android 设备验收迁移到 Depot](../../implemented/process/2026-10-29-android-device-on-depot.md)依据单台 runner 探测结果选择 `depot-ubuntu-24.04-8`，但[后续 PR 的新 runner](https://github.com/metasequoiaime/msime/actions/runs/40902873434/job/123549853877)在 `/dev/kvm` 字符设备检查处直接失败，没有启动模拟器，也没有运行任何设备回归。改权限不能补出没有透传的硬件。

[Depot 官方故障说明](https://depot.dev/docs/github-actions/troubleshooting)明确：普通 GitHub Actions runner 不提供 `/dev/kvm`，支持嵌套虚拟化的是另一套 Depot CI sandbox。此前某台 runner 开机成功的证据仍然有效，但不能成为该标签持续提供 KVM 的保证。

## Decision

只把 `.github/workflows/android-device.yml` 的设备 job 恢复到原先使用过的 GitHub `ubuntu-24.04`。保留已有按需开放 KVM 权限、设备启动、四个 client crate 设备单测、整套装包验收，以及有界日志采集和退出清理。缺少字符设备时给出明确错误，不降级为无加速模拟器，不跳过设备门禁。

### 既有笔记审计

- [迁移到 Depot](../../implemented/process/2026-10-29-android-device-on-depot.md)：部分取代，只翻转 runner 选择；单台探测记录、按权限初始化和日志采集边界继续保留，双方互链。
- [默认 Depot](../../implemented/process/2026-10-27-depot-runners-by-default.md)：部分重叠，Android 设备作业重新属于缺少硬件能力的 GitHub 例外，其他 job 归属保持。
- [Android 设备门禁](../../implemented/testing/2026-10-08-android-device-gates.md)：部分重叠，只同步执行环境；触发范围、API 级别和验收要求保持。
- 活跃 proposed/rejected 笔记没有同一 runner 选择提案，不合并其他功能计划。

## Alternatives considered

- **继续使用 Depot，修改 udev 或权限。** 保留更快构建和 GitHub 并发额度；但当前失败发生在设备存在性检查，权限命令不能制造 KVM 能力，官方也不承诺这个产品提供该设备。
- **迁移到 Depot CI sandbox。** 官方明确支持嵌套虚拟化，是未来继续节省 GitHub 托管额度的路线；但它属于不同执行系统，需要单独验证事件、可复用 workflow 与检查回报的接入，不在修复当前 GitHub workflow 的最小范围里。
- **调大 AVD 的 /data 分区来容纳崩溃专项之后的覆盖安装。** 能留出余量，但 userdata 镜像就落在已经紧张的 runner 磁盘上（上面 #10516 的 Not enough space），加大分区等于把空间问题挪到主机侧；完整冒烟本来就按全新安装写，先卸载更省也更贴近它的前提。

## Verification

原 PR 的设备作业在字符设备检查处失败，未运行模拟器和本次产品回归。`actionlint`、笔记门禁、本地 quick 与 `git diff --check` 通过；quick 包含仓库契约、Rust workspace 和共享 Apple bridge，其余平台按 workflow 改动范围跳过。提取真实 KVM 初始化脚本，在没有该字符设备的本机执行，确认明确报错并以 1 退出。本 PR 实际设备运行结果见 PR，不把其他 runner 的开机记录当作本次整套验收。

## Consequences

设备 job 重新占用组织的 GitHub 托管并发额度，构建可能变慢；这是恢复可运行设备验收的代价。触发范围、API 级别、测试断言、发版依赖和失败退出保持，硬件缺失时增加明确的错误说明，不降级为无加速模拟器或跳过门禁。Depot CI sandbox 可作为未来独立评估的执行系统。

托管镜像的磁盘余量不稳定：装完 NDK、SDK 和系统镜像后，模拟器开机要为 userdata 分区留出 7.2 GB，2026-11-01 develop 推送的 API 28 两次只剩 6.7 GB，模拟器报 Not enough space 退出，开机步骤空等 10 分钟超时（#10516）。设备 job 因此在装工具之前先删掉用不到的预装工具链（dotnet、Swift、GHC、Boost、CodeQL），并在日志里留下清理前后的 `df`。

模拟器内部的 /data 同样紧：崩溃专项一步已经装过 265 MB 的 APK 并启动过应用，完整冒烟再用 `install -r` 覆盖时，包管理器要在旧 APK、它的 dex 产物和首启数据之外再腾出一份新 APK 的空间。2026-11-05 #10934 的 API 35 两次在这里报 `INSTALL_FAILED_INSUFFICIENT_STORAGE: Failed to override installation location`，验收一项没跑就停了，同一个 APK 在 API 28 和另一次重跑里都装得上。完整冒烟一步因此先卸掉 `app.msime.android` 再交给 smoke.sh，前后各记一次 `/data` 的 `df`，以后再报空间不足时有数可查。

API 37 的定向运行 `42809951810` 在首次安装阶段报相同存储错误，尚未进入界面测试，因此不能用来判断 #11161 的重叠触摸。原日志只在第二次安装前记录 `/data`，现在在 Rust 设备单测前后和首次安装前记录可用空间。cargo runner 每次覆盖同一个 `core-tests` 文件，原本会把最后一个程序留在设备；现在通过退出清理只移除这个已结束的程序，成功和失败都保留原退出码，不删除测试目录或其他文件。合成 adb 用例覆盖成功、测试失败、上传失败、清理失败及拒绝非测试 AVD；是否足以解除 API 37 的安装失败仍需实际设备运行证明，不将残留程序直接认定为唯一根因。

#12143 的 [API 37 定向运行](https://github.com/metasequoiaime/msime/actions/runs/49227532303/job/151443406740) 在核心单测通过并完成清理后，首次装包仍报 `INSTALL_FAILED_INSUFFICIENT_STORAGE`。安装前 `/data` 只有 719912 KiB 可用，设备日志显示 userdata 文件系统共 204800 个 4 KiB 块。API 37 专用 AVD 启动时加 [`-partition-size 4096`](https://developer.android.com/studio/run/emulator-commandline)，给 APK 暂存、安装副本和解包留出空间。常规与发布矩阵的 API 28 和 35 沿用原启动参数，崩溃专项和正式用例都继续执行。

[扩大分区后的 API 37 重跑](https://github.com/metasequoiaime/msime/actions/runs/49231741977/job/151457024920) 首次安装前有 3914600 KiB 可用，三个 APK 全部装上。崩溃验收原来把设备名单限制在 API 28/35，导致后续剪贴板用例仍未开始。三个实际运行的遥测脚本在修改设备状态前，共用序列号、AVD 名与 SDK 的校验。API 37 只认 `emulator-5584`、`msime-client-test-api37` 与报告的 SDK 37。API 28 和 35 的原有覆盖范围保留。合成 adb 夹具覆盖三种正确身份和错误序列号、名称或 SDK，后者在设备状态修改前停止。

[设备守卫修正后的 API 37 运行](https://github.com/metasequoiaime/msime/actions/runs/49238459266/job/151478926750)装包后进入崩溃验收，系统进程 `system_server` 随后在 `TaskSnapshotPersister` 中因虚拟图形驱动断言退出。该 runner 的[软件清单](https://github.com/actions/runner-images/blob/ubuntu24/20261129.29/images/ubuntu/Ubuntu2404-Readme.md#android)仍列 command-line tools 12.0。上游[在同类图形断言下的对照](https://github.com/actions/runner-images/issues/14484)把问题定位到旧 `avdmanager` 写出的 `target=android-0`，22.0 能正确识别 `37.0`。API 37 专用 AVD 用固定 22.0 创建并核对 `target=android-37.0` 再开机。API 28 和 35 仍用原工具路径。

[固定工具后的 API 37 运行](https://github.com/metasequoiaime/msime/actions/runs/49245060391/job/151500797242)通过崩溃、系统退出和 ANR 验收。触屏打字检查随即找不到字母键：日志记录输入法窗口已显示，配置报 `qwerty/v/v`，无障碍只看到工具栏。接着实体键盘时，[Android 输入法服务](https://android.googlesource.com/platform/frameworks/base/+/HEAD/core/java/android/inputmethodservice/InputMethodService.java)按系统设置决定是否显示软键盘，水杉随系统决定收起键区。API 37 剪贴板触屏专项在装包及绑定输入法前临时打开 `show_ime_with_hard_keyboard`，退出时恢复原值。合成设备回归覆盖装包前的设置、正常退出和失败时的恢复。崩溃验收与常规设备矩阵沿用原设置。

本机 ARM64 Android 17 模拟器通过字母输入后，「更多」的旧文字定位在节点重查时超时。探针读取到品牌按钮的无障碍描述「更多」，按该描述定位可点击的按钮后，在下一帧读到「更多工具」面板。保留后续繁体输出、密码直输等断言，整条输入用例通过，系统开关恢复为原来的 `0`。同一 APK 单独运行剪贴板专项，在双列中滚到第 220 条并插入编辑器。
