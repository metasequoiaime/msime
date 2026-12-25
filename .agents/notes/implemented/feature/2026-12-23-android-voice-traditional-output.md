# Agent Note: Android 语音输入跟随繁体输出

Status: implemented

## Problem

打字上屏经过 `MSIMEInputService#chineseOutput` 转成繁体，语音文字不经过它。打开「繁体输出」的用户说话得到的是简体。macOS 与 Windows 的语音早已按繁体输出转换，这次补上 Android。

## Decision

语音文字在每次显示和上屏时经 `VoiceTextOutput` 转换，读当下的 `traditional_chinese_output` 与 `traditional_chinese_variant`，复用打字的 `AndroidChineseTextConversion` 与 `ChineseOutputPolicy`。写进编辑器只走 `VoiceTextOutput#commit`。聆听结束后上屏、存进语音结果还是报告失败，也由它的 `deliver` 决定。语音结果存储、语音贡献和聆听会话里保存的都是识别原文，只在取出来用时转换一次，所以录音途中切换简繁，最终结果按切换后的设定来。切换时聆听面板、临时稿和已打开的语音结果面板跟着重画。

语音只看「繁体输出」开关，不看输入方案、中英文模式和本地输入模式：说的是什么语言与打字方案无关。识别语言标签的主语言是 `ja` 时原样上屏。这一点和 Windows 不同：Windows 在日文等方案下不转换（`scheme::ScriptConversionApplies`），Android 只看识别语言。

转换和投递规则放在不依赖输入法服务的 `VoiceTextOutput`，由 JVM 冒烟 `VoiceTraditionalOutputSmoke` 覆盖。输入法服务在 JVM 里造不出实例，各出口有没有经过它由设备用例 `VoiceAutoInsertDeviceCases.checkTraditionalOutput` 覆盖，随 `VoicePolishReplyDeviceSmoke` 执行。

## Alternatives considered

- 在识别器回调里就转换，之后一路传繁体。改动点少，但语音贡献会交出转换过的文字，语音结果存下的也是繁体，切换简繁后无法按新设定输出。
- 在 `commitText` 里按 `TypingSource.VOICE` 转换。临时稿和两个面板仍要另外转换，用户会看到先简后繁；临时稿的组字区间按写入长度核对，写入前就要拿到最终字形。
- 给 `VoiceResultStore` 加识别语言字段。它是跨进程的文件格式，而手机端的语言目录不提供日语，取出时用当前的语音语言设置已经够用。

## Consequences

- 识别语言是自动时，说日语得到的汉字也会按中文转换。
- 语音结果面板插入的文字按插入时的语音语言判断是否日语，不是录音时的语言。
- 识别窗口里本机模型的中间文字、翻译页领取的语音结果不做转换。
- 粤拼下简繁开关切换的是 `cantonese_simplified_output`，语音只看 `traditional_chinese_output`：开关显示「繁」时语音仍可能出简体。
- `s2twp` 会换台湾用词，字数可能与识别原文不同。
- 别的应用用系统的语音识别动作调起离线识别窗口时（`OfflineVoiceRecognitionActivity`），返回识别原文：要文字的是那个应用，不是键盘。
- 引号样式设为「繁体输出时用直角引号」时，录音途中切换简繁会改变标点样式，键盘随之重建，聆听面板被摘下，这次录音取消。
