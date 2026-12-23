# Agent Note: 鸿蒙 nightly/发版打包补上 x86_64 原生库

Status: implemented

## Problem

鸿蒙 nightly 的 HAP 只打了 arm64-v8a 的原生库。`release-harmony.yml` 只安装 `aarch64-unknown-linux-ohos` 目标、只跑 `build-native.sh arm64-v8a`；`entry/libs/` 是 `.gitignore` 的构建产物，全新检出里没有 `x86_64` 的 `libmsimeclient.so` / `libmsime_host_api.so`。HAP 的 `libs/x86_64/` 目录仍然存在——里面只有预置的 `libonnxruntime.so`、`libsherpa*.so`、`libc++_shared.so`——于是 x86_64 设备会优先选这个 ABI 目录，却找不到我们自己的两个库；`EntryAbility.ets` 第一行 `import client from 'libmsimeclient.so'` 加载失败，App 一打开（桌面图标拉起的设置窗口）就闪退。本地构建不受影响，因为开发机 `entry/libs/x86_64/` 里留着更早构建的库。

2026-12-18 在 x86_64 的开鸿 2in1 上用 nightly 0.5.0 复现：安装成功、打开即闪退。hilog 里既没有 `app.msime.hmos` 也没有崩溃栈（环形缓冲已滚动），但解包确认 `libs/x86_64/` 缺 `libmsimeclient.so` 与 `libmsime_host_api.so`。

## Decision

只改上游的自动构建，不动本地构建和运行时：

- `release-harmony.yml` 的 `rustup-install.sh` 在 `aarch64-unknown-linux-ohos` 之外补装 `x86_64-unknown-linux-ohos`。
- "Build HarmonyOS native host" 步骤依次跑 `build-native.sh arm64-v8a` 与 `build-native.sh x86_64`；两个 ABI 各自 stage 到 `entry/libs/<abi>`，hvigor 的 `assembleHap` 会把它们一起打进同一个 HAP。`entry/build-profile.json5` 没有 `abiFilters`，x86_64 目录会自动进包。
- 符号回归按 ABI 各跑一次（`build-native.sh` 已对当前 ABI 跑 `test-harmony-crash-symbols.py --require-tools`）。

x86_64 沿用既有约束不开 `onnx-rerank`：精简 ONNX Runtime 没有鸿蒙 x86_64 产物（MLAS 的 x86 汇编要 clang 16+，OpenHarmony NDK 是 clang 15），`build-native.sh` 只在 arm64 上开这个特性，x86_64 退回随包句子模型（见 [ONNX 重排后端](../architecture/2026-11-01-onnx-rerank-backend.md)）。

## Alternatives considered

- **只发 arm64，在文档里声明 x86_64 PC 不支持**：把 x86 的 2in1 设备排除在外，而本次报告者用的就是 x86 设备，等于让功能在这些机器上不可用，否决。
- **在 CI 里直接拷开发机预编的 x86_64 库**：`entry/libs` 是 gitignore 的构建产物，不可复现，也拿不到跨机器一致的产物，否决。
- **拆成两个并行 job（matrix）分别编两个 ABI 再合并产物**：可行，但目前单 job 内顺序编两个 ABI 更简单、共享同一份 toolchain，代价只是时间叠加；将来要按 ABI 并行再拆。

## Consequences

- 收益：nightly/发版 HAP 同时含 arm64-v8a 与 x86_64，x86 的 2in1 PC 与模拟器打开设置不再闪退。
- 代价：构建时间增加（x86_64 一次约 15 分钟），HAP 体积增加（x86_64 的 `libmsime_host_api.so` 约 40 MB）。
- 限制：x86_64 不带 ONNX 整句增强（既有平台约束）；arm64 行为不变。
- 验证：改动只在 workflow 层，由 HarmonyOS nightly/发版 job 实际产出双 ABI HAP；PR 的 CI 平台检查（类型检查与键盘逻辑测试）不跑完整原生打包。本机已确认 `build-native.sh x86_64` 可在 Windows/DevEco NDK 下从零构建，见 [Windows 上构建鸿蒙原生库与符号包](2026-12-12-harmony-windows-host-build.md)。
