# Agent Note: 删除 voice feedback 的 Rust 旧导出

Status: implemented

## Problem

`msime_client_voice_provider_stream_feedback` 没有外部调用方，Linux 宿主已经直接使用带取消回调的 `msime_client_voice_provider_stream_feedback_cancelled`。Rust 内部的 `stream_events` 仍经过旧 wrapper，Host API 继续暴露重复入口。

## Decision

让 `stream_events` 直接调用可取消版本，删除旧 feedback C 导出、头文件声明和 dispatch callback 清单项，保留带取消回调的入口和 Linux 宿主调用。同步修正 Linux 文档。

## Alternatives considered

- 保留旧 wrapper 兼容潜在宿主。仓库没有外部调用方，且取消版本已覆盖相同参数并提供更强生命周期控制，因此不采用。
- 删除可取消版本而保留旧入口。Linux 宿主依赖取消回调来停止录音，不能采用。

## Consequences

语音流的 Rust ABI 只保留可取消入口，内部和 Linux 宿主行为不变。旧符号不再出现在 Host API 导出清单中。
