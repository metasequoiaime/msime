# Agent Note: 鸿蒙整句语音上传的时限按录音大小放宽

Status: implemented

## Problem

鸿蒙的整句语音识别（`HarmonyHttpAsrRecognizer`，OpenAI 兼容的 `multipart` 和百炼、Gemini 的 `chat_audio`）录完才上传，单次最长录 120 秒，但请求的 `readTimeout` 固定是 60 秒。系统 http 模块的 `readTimeout` 对应 libcurl 的 `CURLOPT_TIMEOUT_MS`，限的是整个请求（`OnlineCandidatePolicy` 已按这一点处理云候选），上传也算在里面。

录满 120 秒的 WAV 约 3.8 MB，装进 JSON 的 Base64 约 5.1 MB。要在 60 秒内传完，上行至少要约 0.5 到 0.7 Mbit/s，还没给服务端留识别时间。上行慢一点，短句能识别、说久了就失败，录音也随之丢掉。[Android 整句上传的读超时按请求体放宽](2026-10-31-android-upload-asr-read-timeout.md)记下了鸿蒙有同样的固定值，当时没有改。

## Decision

- `HttpAsrConfigurationPolicy.uploadTimeoutMs(bodyBytes)` 按请求体算时限，每次请求按实际请求体取值：底线 60 秒，请求体每 16 KiB 加 1 秒，与 Android 同一个公式。
- 封顶 390 秒，不用 Android 的 240 秒：Android 单次录 60 秒，鸿蒙录 120 秒，录满时 Base64 请求体按 16 KiB/s 约 313 秒传完，加 60 秒底线约 373 秒。
- 连接超时仍是 5 秒，与录音长短无关。

| 请求体 | 时限 |
| --- | --- |
| 5 秒短句的 `multipart`（约 160 KB） | 约 70 秒 |
| 60 秒录音的 `multipart`（约 1.9 MB） | 约 177 秒 |
| 120 秒录音的 `multipart`（约 3.8 MB） | 约 294 秒 |
| 120 秒录音的 `chat_audio`（约 5.1 MB） | 约 373 秒 |

## Alternatives considered

- **固定改成 390 秒**：一行就够，但短句遇到不回应的服务也要等六分多钟才报错。
- **把录音上限降到 60 秒**：能少等，但直接截断用户的口述。
- **`readTimeout` 设 0 不限时**：服务端不回应时只能靠用户取消。

## Consequences

- **收益**：上行慢时长录音有时间传完，不再在 60 秒被本机中止。
- **代价**：服务端一直不回应时，长录音要更久才报错；等待期间照常可以取消，取消会立即断开请求。
- **已知上限**：16 KiB/s 是沿用 Android 的工程取值，没有在真机上用限速网络复现过。服务端或中间代理自己的超时不受影响。语音润色只发文字，时限不变。
- **验证**：`platforms/harmony/tests/http-asr-provider-catalog.test.ts` 核对 5、60、120 秒两种请求体的时限都盖得住上传加 60 秒，短句只多等几秒，时限有封顶。
