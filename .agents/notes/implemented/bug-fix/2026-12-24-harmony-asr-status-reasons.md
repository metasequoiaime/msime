# Agent Note: 鸿蒙整句语音被拒时按状态码说明原因

Status: implemented

## Problem

鸿蒙用整句上传的语音服务时，服务回任何非 2xx 状态码，聆听面板都显示「语音服务未返回有效识别结果。」。API Key 失效、余额不足、限流、录音过大和服务故障看起来都一样，用户不知道该改配置、缩短录音还是稍后再试。设置页的「测试」早已按状态码区分，真正说话时没有。

## Decision

- `VoiceResponsePolicy.batchResult` 对非 2xx 按状态码给出原因：认证失败、余额不足、限流、服务暂时不可用和拒绝请求的界限同设置页的 `CredentialStatusPolicy`；超时（408、504）和录音过大（413）的界限同 Android 的 `HttpAsrPolicy.statusFailure`。
- 不读也不显示服务端正文。
- 2xx 但正文无效、报错或被截断时，提示不变。

## Alternatives considered

- **直接用 `CredentialStatusPolicy.rejected`**：它的 5xx 提示有两句，是给设置页写的；聆听面板的标题行数有限，后半句会被截掉。
- **照搬 Android 的提示**：Android 把认证失败和余额不足都归为「拒绝请求，请检查服务配置」，比鸿蒙设置页说得更笼统。

## Consequences

- 连接失败和本机等待超时仍走「语音服务请求失败」加系统错误的提示。
