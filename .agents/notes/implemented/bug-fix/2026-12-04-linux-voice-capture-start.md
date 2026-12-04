# Agent Note: Linux 语音先启动采集再发布录音状态

Status: implemented

## Problem

Linux 宿主在开始语音会话时先显示“正在录音”，语音 provider 的 `capture()` 却先播放提示音、枚举并静音系统音频，最后才启动 `parec`、`pw-cat` 或 `arecord`。这些同步步骤在 Fedora 上可能耗时数秒，用户已经开始说话时麦克风还没有打开。

## Decision

`capture()` 先启动录音进程并确认进程句柄可读，再通过回调发布录音状态。随后执行系统音频静音和开始提示音，最后进入采集循环。这样提示状态只会在录音进程已经启动后发送，提示音也不会继续阻塞录音进程的启动。原有录音后端、设备选择、静音恢复和录音预算保持不变。

## Alternatives considered

- 继续在启动录音进程前完成静音和提示音：可以避免提示音进入麦克风，但会把设备枚举和播放器启动延迟继续放在录音开始之前，不能满足报告的丢失开头语音问题。
- 只把宿主界面的“正在录音”延后：可以修正状态提示，但 provider 仍然晚启动采集，用户说出的开头音频依旧会丢失。
- 等第一段 PCM 到达后再发布状态和提示音：能更严格地证明设备已经输出数据，但提示音会进一步延后，且提示音可能被录入当前采集流，因此本次采用录音进程启动作为采集就绪边界。

## Consequences

录音进程会在静音系统播放流之前打开，极短时间内可能同时存在播放和采集。开始提示音仍在录音进程启动后播放，且原有静音设置会在提示音前生效。取消或停止发生在启动流程中时，现有清理路径负责终止进程、恢复音频并设置 `capture_done`。

## Verification

`platforms/linux/tests/voice/provider_local.py`、`provider_degraded_start.py` 和 Linux provider 相关测试覆盖合成录音、取消、缺少录音工具与服务存活。PR 还需运行 `bash platforms/linux/build-container.sh` 或等价的 Linux native host 检查，并在 Fedora 45 上用 Right Alt 长按和合成音频复验首帧延迟。
