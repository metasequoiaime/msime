# Agent Note: 删除 voice capture 的 Rust 导出

Status: implemented

## Problem

平台宿主已经各自负责实时麦克风采集，Host API 的 `msime_client_voice_capture` 没有真实调用方。Rust 仍保留一个把整段 PCM 采样编码成 JSON 的旧 C 导出，录音设备列表入口仍有 Windows 设置调用，不能一起删除。

## Decision

删除 `msime_client_voice_capture` 的 Rust C 导出和头文件声明，保留 `msime_client_voice_capture_devices` 设备列表入口以及共享 `voice_capture` 模块供设备枚举使用。重新生成 Host API 导出清单。

## Alternatives considered

- 删除整个 `voice_capture` 模块。Windows 设置仍使用设备列表，删除会破坏现有宿主，因此不采用。
- 保留 PCM 导出作为旧平台兼容入口。导出清单没有真实调用方，平台实时录音已有自己的实现，因此不采用。

## Consequences

Host API 不再声明或导出旧的单次 PCM 采集函数。Windows 设备列表和平台自己的实时录音路径保持不变。
