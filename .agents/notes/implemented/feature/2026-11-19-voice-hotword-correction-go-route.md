# Agent Note: 语音热词纠错入口迁到 Go

Status: implemented

## Problem

`voice_hotword_correct` 仍由 Rust host-api 调用 `client-providers` 的拼音热词匹配器。Go 的纯业务批次已经接管相邻的语音文本变换，但该入口缺少拼音读音、多音字和模糊匹配实现，桌面与 Android 路由仍不能统一。

## Decision

Go 直接实现热词纠错的输入校验、拼音规范化、汉字读音匹配、模糊声韵母折叠、最长词优先和同长度正确词形优先规则。拼音表使用 `pinyin` crate 0.11.0 内含的 `pinyin-data` 文本，放在 Go 语音包内通过 `go:embed` 读取，保留多音字顺序和 `ü` 的 `v` 表示。`voice_hotword_correct` 在 macOS、Linux、Windows 和 Android 默认路由到 Go，`MSIME_CORE_ROUTE` 仍可逐方法回退到 Rust。该决定提前完成了 [P2 工作包原定的后续迁移](../../proposed/architecture/2026-11-16-nsgo-go-core-p2-work-packages.json)。

## Alternatives considered

沿用 P2 工作包原计划，等待 engine ABI 提供 `msime_engine_hanzi_to_pinyin`，可以避免 Go 携带拼音表，但会让这个纯入口继续依赖 Rust，并把可独立验证的热词业务推迟到后续阶段。通过 engine-go 每次查询读音会保留两份运行时和额外边界调用，且不符合业务逻辑进入 Go 的目标，因此采用静态表。

## Consequences

热词纠错不再需要 Rust 运行时，所有已支持平台共享同一套读音和匹配规则。Go 二进制增加约 0.9 MiB 的拼音源表和一次性解析开销。拼音上游表发生变化时，需重新同步 `pinyin-data.txt` 并复跑 Rust/Go 差分。入口仍只校验并改写最终文本，不读取文件、不访问网络。

## Verification

Go 语音、svc 和 router 测试通过。Linux Rust/Go 差分语料覆盖同音替换、模糊声韵母、最长词、正确词形、无效拼音和缺省热词，`TestRustVsGoPure`、`TestRustVsGoTyping`、`TestRustVsGoShuangpinHints` 联合通过。Android Pixel 3 XL 上运行 arm64 交叉编译的 svc/router 测试，相关 Go 路由验证通过。完整 APK 构建和 iOS 真机验收未执行。
