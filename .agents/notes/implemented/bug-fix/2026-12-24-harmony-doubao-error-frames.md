# Agent Note: 鸿蒙读出豆包错误帧的错误码

Status: implemented

## Problem

鸿蒙用豆包流式识别失败时，不管是服务过载、等音频包超时、没录到声音还是资源 ID 填错，都只显示「豆包返回了无效响应。」。

豆包用类型 0xF 的帧报错，第三字节是 `0x00`（消息不压缩），后面是错误码。鸿蒙的 `doubaoDecodeFrame` 是自写的，只收类型 0x9 且第三字节为 `0x11` 的帧，错误帧一律返回 null。共享的 `msime_client_doubao_decode_frame` 能读出错误码，Android、iOS、macOS 和 Windows 都用它。

## Decision

- 新增 NAPI 入口 `doubaoDecodeError`，把帧交给共享解帧，返回它的 JSON 应答。识别器只在 `doubaoDecodeFrame` 返回 null 时调用它。
- `DoubaoErrorPolicy` 把错误码分成没有听到内容、超时、服务暂时不可用和拒绝请求，界限与 Android 的 `VoiceFailurePolicy.doubaoError` 相同。只有最后一类提示检查配置。
- 读不出错误码的坏帧照旧显示「豆包返回了无效响应。」。

## Alternatives considered

- **把 `doubaoDecodeFrame` 整个换成共享解帧**：能去掉自写的解码，但成功路径的返回形状要跟着变，识别器和设置页的连接测试都要改。这次只修错误帧。
- **在自写的解码里读错误码**：又多一份协议实现，正是这个缺陷的来源。
- **显示服务端的错误消息**：内容由服务端决定，长短和用词都不受控，其他平台也只按错误码给提示。

## Consequences

- 设置页的豆包连接测试仍只区分成功和失败。
- 握手阶段被拒绝（例如密钥错误）不会有错误帧，提示不变。
