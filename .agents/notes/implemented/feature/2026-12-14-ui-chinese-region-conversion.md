# Agent Note: 繁体界面的地区转换

Status: implemented

## Problem

[#12271](https://github.com/metasequoiaime/msime/issues/12271) 要把 Android 界面文案按系统语言显示为简体、台湾繁体或香港繁体。相同的简体标签在不同地区有不同写法，比如「账号」在台湾界面写成「帳號」，香港界面写成「帳戶」。设置项名称和其他文本还会拼进带参数的提示，转换需要处理一段文字里的地区词和普通文本。

## Decision

共享层 `client-base` 通过 `convert_ui_chinese` 接收简体界面原文和调用方选定的 `UiChineseVariant`。简体直接返回原文，台湾用现有 `s2twp`，香港先做标准繁体，再应用 `HKVariants.txt`。Android 通过资源限定符选择界面用词，澳门沿用香港写法。

三列覆盖表记录简体原词、台湾写法和香港写法。转换先在原文中寻找最长匹配的界面词，比如「退出登录」优先于其中的「登录」。命中的地区文案直接写入结果，其余片段经过选定的 OpenCC 规则。覆盖词只进入界面转换表。首批用词沿用 [#12142 的台湾文案草案](https://github.com/metasequoiaime/msime/tree/bb6832ed2f9d75650c825311023ff2302e7dc035) 中的账号、说明等措辞。

OpenCC 上游固定在 `26753884f1984add422f3b0249ccee8613deaff6`。`msime-dictionary` 的镜像锁移到收录 `HKVariants.txt` 的提交 `64b18d44e2f5a07c8f616e80af8669616f9b2d2e`。此前锁定的十个文件及许可证摘要均相同，`HKVariants.txt` 与同一 OpenCC 提交的文件逐字节一致。表随程序编译。

Android 的简体 `values/strings.xml` 保留为唯一文案来源，两个 Activity 的标题也移入其中。生成工具从版本表读取所有 Android 构建版本，通过共享转换器一次转换完整的资源批次，输出 `values-zh-rTW` 和 `values-zh-rHK`。每个版本保留自己的应用名与试用引导，主资源另带 `ui_variant`（`hans`、`tw`、`hk`）给后续的 Java 转换入口。

用两套地区限定符交给 Android 选择资源。台湾、裸 `zh-Hant` 和 `zh-Hant-SG` 使用台湾资源，香港、澳门使用香港资源。简体语言、粤语和系统首选英语或日语时沿用默认资源。设备用例在真实已安装的 APK 上通过配置上下文检查这些选择，并核对应用名、清单标题和实际格式化结果。

## Alternatives considered

- 扩展候选输出的 `TraditionalVariant`，可以沿用它已有的偏好和宿主接口。界面覆盖词会改变候选或上屏文字，而且系统语言无法和用户的输出偏好分别选择，因此界面使用显式的地区参数。
- 为所有 Android 文案维护两套独立译文，能逐条校对最终文字。当前仍有大量 Java 界面字面量和依赖这些值的测试，统一转换保留一份简体原文，地区差异集中收在覆盖表。

## Consequences

修改简体资源或共享覆盖表后，运行 `python3 platforms/android/scripts/generate_ui_locales.py` 更新地区文件，`--check` 核对重新生成逐字节相同。仓库契约检查比对资源键、内联标记与格式参数，设备冒烟验证资源解析。后续 Java 显示转换共用地区规则。扩充界面用词时在覆盖表审查对应的简体原词和两种地区写法。候选输出、设置搜索的繁转简入口和 Android 界面调用都沿用现有路径，设置搜索的既有改动见[繁体设置搜索](2026-12-12-android-traditional-search.md)。

行为测试覆盖简体原样返回、台湾与香港的字形和惯用词、最长覆盖词优先、格式参数和表意文字描述序列，以及候选输出继续使用原转换表。构建输入测试核对锁文件、许可证与离线准备。
