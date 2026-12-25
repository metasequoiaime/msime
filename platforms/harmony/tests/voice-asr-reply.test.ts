import { VoiceResponsePolicy } from "../entry/src/main/ets/keyboard/input/VoiceResponsePolicy";

declare const process: { exitCode?: number };
const transcript = "合成转写";
let failures = 0;
let checked = 0;
function check(name: string, body: Object, shouldFail: boolean): void {
  const result = VoiceResponsePolicy.batchResult(200, JSON.stringify(body));
  checked++;
  if (
    result.text !== (shouldFail ? "" : transcript) ||
    (shouldFail ? result.failure !== "语音服务未返回有效识别结果。" : result.failure !== "") ||
    !result.last
  ) {
    failures++;
    console.error(`FAIL ASR reply ${name}`);
  }
}
for (const shape of ["text", "chat"]) {
  function reply(fields: Record<string, Object | null> = {}): Object {
    return {
      ...(shape === "text" ? { text: transcript } : {}),
      choices: [{ message: { content: transcript }, ...fields }],
    };
  }
  check(`${shape}/legacy`, reply(), false);
  check(`${shape}/stop`, reply({ finish_reason: "stop" }), false);
  check(`${shape}/null-finish`, reply({ finish_reason: null }), false);
  check(`${shape}/unknown-finish`, reply({ finish_reason: "provider_extension" }), false);
  check(`${shape}/null-error`, { ...reply(), error: null }, false);
  for (const reason of ["length", "content_filter"]) {
    check(`${shape}/${reason}`, reply({ finish_reason: reason }), true);
  }
  for (const [index, error] of [
    {},
    { message: "synthetic failure" },
    false,
    0,
    "",
    "synthetic failure",
  ].entries()) {
    check(`${shape}/error-${index}`, { ...reply(), error }, true);
  }
}
// 被拒时按状态码说明原因，不看正文，也不把正文带进提示。
for (const [status, failure] of [
  [302, "语音服务拒绝了请求（HTTP 302），请检查接口和模型。"],
  [400, "语音服务拒绝了请求（HTTP 400），请检查接口和模型。"],
  [401, "语音服务认证失败（HTTP 401），请检查 API Key。"],
  [402, "语音服务账户余额不足（HTTP 402）。"],
  [403, "语音服务认证失败（HTTP 403），请检查 API Key。"],
  [404, "语音服务拒绝了请求（HTTP 404），请检查接口和模型。"],
  [408, "语音服务请求超时，请稍后重试。"],
  [413, "录音超过语音服务的限制，请缩短录音。"],
  [429, "语音服务限流或额度不足（HTTP 429），请稍后重试。"],
  [500, "语音服务暂时不可用（HTTP 500），请稍后重试。"],
  [503, "语音服务暂时不可用（HTTP 503），请稍后重试。"],
  [504, "语音服务请求超时，请稍后重试。"],
] as [number, string][]) {
  for (const body of [null, "synthetic body", JSON.stringify({ text: transcript })]) {
    const result = VoiceResponsePolicy.batchResult(status, body);
    checked++;
    if (result.failure !== failure || result.text !== "" || !result.last) {
      failures++;
      console.error(`FAIL ASR reply status ${status}: ${result.failure}`);
    }
  }
}
console.log(`ASR replies: ${checked} cases, ${failures} failures`);
if (failures > 0) process.exitCode = 1;
