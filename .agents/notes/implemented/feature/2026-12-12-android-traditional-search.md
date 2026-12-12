# Agent Note: Android 设置搜索支持繁体查询

Status: implemented

## Problem

Android 设置页索引保存的是简体中文标题和关键词。用户在繁体中文系统或按繁体习惯输入「設定」「鍵盤」时，搜索词与索引无法匹配。Android 已经通过 Host API 使用 OpenCC 词组级简转繁，但此前没有把共享的繁转简入口接到 Android JNI，不能安全地用同一份 `TSPhrases` 与 `TSCharacters` 归一化搜索词。

## Decision

设置首页在匹配前先去掉查询首尾空白，再通过 `NativeClient.traditionalToSimplified` 调用共享 `msime_client_traditional_to_simplified`。转换结果继续经过现有大小写规则，页面标题、关键词和当前值仍以简体索引匹配。JNI 复用 Host API 已有的 1 MiB 上限和响应所有权约定，转换失败时保留用户原查询。繁转简使用 OpenCC 词组级表，因此「頭髮」转换为「头发」，不会引入 Android ICU 的逐字符误转。

查询归一化只用于设置搜索，不改变设置页面显示、键盘输出或用户保存的语言偏好。设备冒烟覆盖共享转换的词组结果，JVM 冒烟覆盖空白、成功转换和失败回退。

## Alternatives considered

- **使用 Android ICU 逐字符转换**：调用简单且不新增 JNI，但无法处理 `髮`、`發` 等一对多字形的词组语义，和项目现有 OpenCC 输出不一致，因此不采用。
- **把所有 PageId 标题和关键词复制一份繁体表**：可避免运行时转换，但会复制数百条维护数据，且无法覆盖用户输入的繁体词组，后续资源变更也容易漏同步，因此不采用。

## Consequences

Android 设置搜索新增一次本地 JNI 转换。首次调用可能解析内嵌 OpenCC 表并产生很小的启动延迟，后续调用复用缓存。Host API 和 JNI 导出校验清单增加一个符号，Android 设备测试可直接验证繁转简行为。设置页面仍只显示当前资源语言，完整繁体资源与显示转换留给 #12271 后续 PR。
