# Agent Note: macOS 独立繁体全拼输入源

Status: implemented

## Problem

macOS 将输入源的 `TISIntendedLanguage`、文字脚本和输入方案一起交给 Office 等应用。水杉现有全拼和双拼入口声明为 `zh-Hans`，繁体输出开关只改变提交文字，不能阻止应用把字体和校对语言识别为简体中文。复用注音入口又会把系统模式和 `zhuyin` 方案绑定，重启或唤醒时可能回到注音。

## Decision

完整 macOS bundle 新增独立的 `Hant` 输入模式，名称为「水杉繁体全拼」，声明 `TISIntendedLanguage=zh-Hant`、`tsInputModeCharacterRepertoireKey=Hant` 和 `tsInputModeScriptKey=smTradChinese`。它复用全拼的引擎方案，但作为独立的 `MSIMEInputMode::TraditionalPinyin` 处理。

系统报告 `Hant` 时，控制器经既有 `schemeForSelectedInputMode:switchedIn:` 规则把输入方案切到 `quanpin`（仅加了单一中文入口时照旧尊重 #11911 不覆盖用户已选方案），保留用户当前的繁体输出偏好，并在 `MSIMESystemInputModeState` 里记录 `traditionalPinyin` 偏向，使按 Shift 临时切英文、切出输入法再切回或唤醒恢复期间不弹回 `Hans`，直到用户明确选择 `Hans`。其他模式仍按原有方案映射。状态项图标复用全拼的「中」字形，避免为同一方案增加无意义的另一张字形资源。只有提供全拼方案的派生 macOS edition 生成和设置页才列出该入口。

模式标识、Info.plist、本地化名称、共享设置页、edition 生成器和 macOS 契约测试共同维护这张模式表。full edition 的 Hant 入口默认关闭，用户从系统设置添加后才会出现在输入源菜单中。

## Alternatives considered

- 只把现有 Hans 入口改成 `zh-Hant`。这会改变已有简体入口的 Office 语言识别，并且无法同时满足简体和繁体用户。
- 复用 Zhuyin 入口并让设置页切换方案。系统输入源本身仍然描述注音，系统恢复入口时还会把方案切回注音。
- 只增加 plist 条目而不在控制器中识别 Hant。这样系统会显示繁体中文入口，但实际方案可能仍是双拼或简体输出，入口名称与行为不一致。

## Consequences

Office 等宿主可按独立的 `zh-Hant` 输入源识别繁体全拼。用户选择该入口会显式选择全拼并保留现有繁体输出偏好，按 Shift 切中英文或切出再切回时仍停留在 `Hant`，已有的 Hans、Shuangpin、Wubi、Zhuyin 入口及其默认值不变。模式表和资源检查的数量增加一个入口，但不增加新的图标文件。报告者已在 #12096 实机确认 `zh-Hant` / `smTradChinese` 对 Office 有效，合并后在真实 macOS bundle、输入源列表和 Office 编辑器里复验即可。
