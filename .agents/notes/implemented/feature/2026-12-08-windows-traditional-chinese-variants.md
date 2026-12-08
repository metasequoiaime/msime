# Agent Note: Windows 繁体输出接入 OpenCC 臺灣变体

Status: implemented

## Problem

共享层已经支持 `s2t`、`s2tw` 与 `s2twp`，但 Windows Server、候选窗口和原生设置仍固定使用标准繁体。Windows 偏好中即使已有 `traditional_chinese_variant`，候选与上屏也会把「吃」「里面」转换为「喫」「裏面」，设置页也无法选择台湾档。

## Decision

Windows Server 会话从偏好读取 `traditional_chinese_variant`，通过共享的 `traditional_variant_code` 映射为 `msime_client_convert_to_traditional` 的 0、1、2 编号。缺键、非字符串和未知值都按 `s2t`。ReplyComposer 将编号与繁体开关一起传给候选提交、光标尾段、释义页和释义列路径，CandidatePresentation 与 CandidateMailbox 为候选显示、异步翻译、完整候选展开和读音索引复用同一编号。语音结果也使用当前变体。

Windows HostCapabilities 打开 `traditional_chinese_variants`。原生设置的「中文输出」保持简体 / 繁体主选择，选繁体时显示独立的变体行，列出标准繁体、台湾正体、台湾用词。选择简体只关闭繁体开关，重新选择繁体档时写入相应变体并保留既有变体。Win7 设置窗口同步提供主选择和变体行。

## Alternatives considered

- **继续调用旧的 `msime_client_simplified_to_traditional`** — 改动最小，但 Windows 永远只能输出 `s2t`，已有同步偏好和共享设置能力位仍然失效。
- **在 Windows 侧复制 OpenCC 词表或用系统 API 转换** — 会与共享层词级转换产生差异，无法保证「头发」等词组结果一致，也会增加 Windows 专属数据和维护路径。
- **只改现代设置窗口** — 可以满足大多数用户，但 Win7 版仍会显示二项并保留不可达的变体偏好，两个 Windows 设置宿主的能力契约会分叉。

## Consequences

Windows 的候选、上屏、释义、候选展开、语音结果和设置描述现在按用户选择使用同一套 OpenCC 变体，默认和旧文档仍是 `s2t`。变体编号沿现有会话投影传递，增加少量状态字段和转换参数。未在本机 Windows 11 真机完成构建与输入验收，需在 Windows 环境补跑仓库规定的 native build 和实机检查。

## Verification

`cargo test -p msime-client-core host_surface --lib` 通过 40 项，覆盖 Windows 能力位矩阵。已运行 `cargo fmt --all -- --check` 与 `git diff --check`。Windows C++ 宿主构建、设置窗口交互和真实输入验收留给 Windows CI/本机复验。
