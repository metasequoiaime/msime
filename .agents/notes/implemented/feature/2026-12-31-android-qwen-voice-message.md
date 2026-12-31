# Agent Note: Android 语音支持 qwen-audio-3.1-asr-flash-message 双工流式

Status: implemented

## Problem

阿里云百炼当前把「阿里云百炼 · 千问」解析成 chat_audio 整句上传（默认 qwen3-asr-flash）：录完一次上传，单次约 218 秒、等整段返回。百炼的 qwen-audio-3.1-asr-flash-message 走的是 WebSocket 双工流式消息协议（文本帧发 run-task、finish-task，二进制帧发 PCM，事件回传中间与最终句子），Android 现有代码只认 multipart、chat_audio、chat_audio_wav 与豆包 WebSocket，选这个模型会走错协议。

## Decision

Android 宿主在共享解析出 provider 为 bailian 且 model 为 qwen-audio-3.1-asr-flash-message 时改走新的流式识别。QwenAsrPolicy 做模型判定与地址换算：空地址或默认 Chat Completions 地址换成 wss://dashscope.aliyuncs.com/api-ws/v1/inference，自定义 https 地址只把 scheme 换成 wss，已经是 wss 的原样使用；握手头是 Authorization: Bearer 加 token。QwenMessageRecognizer 按官方协议发 run-task（task_id 为 UUID、streaming 为 duplex，payload 带 task_group=audio、task=asr、function=recognition、model、parameters），等 task-started 后以二进制帧发送 16 kHz 单声道 16 位 PCM，停止时发 finish-task；读取 result-generated 的 sentence.text、sentence_id、sentence_end（heartbeat 为 true 时跳过），按 sentence_id 拼接已定稿句子，task-finished 结束，task-failed 视为服务错误。VoiceRecognitionActivity 与键盘内 ImeVoiceEntry 都按 Streaming 记录的 qwenMessage 标志选用该识别器，stop、cancel、清理都要接上。

共享 Rust 的 provider 目录、模型默认值、设置页测试探测都不改：Android 设置页的模型字段本来就是自由文本，用户把模型填成 qwen-audio-3.1-asr-flash-message 即可，接口地址留默认。

## Alternatives considered

- 新增一个 provider id 和 request format：在共享 Rust、六端宿主和设置页同步加，语义最干净，但要重编并重发所有平台的原生库与设置目录；本次只改 Android 且本机没有 NDK 与 Rust 工具链，放弃。
- 把百炼的 chat_audio 探测与默认模型直接改成这个流式模型：会改变现有 qwen3-asr-flash 用户的行为，也超出 Android 范围，放弃。
- 在设置页加一个专用模型下拉或预置：需要改共享目录，或用 Java 另造一份默认表，违反宿主不另存默认值的边界，先用自由文本字段。

## Consequences

- 收益：Android 上可选百炼的 qwen-audio-3.1-asr-flash-message。官方定位为高精度、长上下文、高灵活性的多语种语音识别模型，支持预编译热词与即时热词，协议是双工流式，边说边回中间结果，长句不受整句上传约 218 秒的限制（与豆包流式同样有 5 分钟录音上限）。
- 代价：只改了 Android Java 层。共享 Rust、设置页「测试连接」（仍按 chat_audio 探测该 provider，可能报失败）、其他平台都没有这个模型的支持；模型名要用户手填。
- 隐私边界不变：录音仍按用户配置直接发往所选服务，没有新增本地中转。

## Testing

- javac --release 17 -Xlint:all -Werror 对 Android API 35 的 android.jar 编译通过。
- JVM 冒烟 111 个：102 个通过（含新增 QwenAsrPolicySmoke，覆盖路由、地址换算与空令牌拒绝）；9 个为本地 Windows 上依赖 Android Keystore、Bootstrap 桩的环境问题。
- 真机 Xiaomi 15、Android 17：语音输入设置选「阿里云百炼 · 千问」，填 API Key，模型 qwen-audio-3.1-asr-flash-message，接口默认；在「AI 对话」测试页点空格上的麦克风说话，识别成功并上屏。

## References

- [qwen-audio-3.1-asr-flash-message 模型介绍](https://help.aliyun.com/zh/model-studio/qwen-audio-3-1-asr-flash-message)
- [WebSocket 接入指南](https://platform.qianwenai.com/docs/api-reference/speech-recognition/qwen-asr-message/websocket-api)
- [客户端事件](https://platform.qianwenai.com/docs/api-reference/speech-recognition/qwen-asr-message/client-events)
- [服务端事件](https://platform.qianwenai.com/docs/api-reference/speech-recognition/qwen-asr-message/server-events)
