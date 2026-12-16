# Agent Note: Android 注音版关闭手写能力

Status: implemented

## Problem

Android 注音版使用当前简体中文手写模型 `zh-Hani-CN`。识别结果再转换为繁体中文时，选字排序和字形体验不符合注音版用户预期。此前版本表、输入法声明和键盘方案仍把手写列为注音版能力，导致系统手写笔入口和键盘手写入口都可见。

## Decision

新增仅限 Android 的 `zhuyin` 版本（包名 `app.msime.android.zhuyin`、APK 名 `msime-android-zhuyin`、子类型 `zh_TW`、随包附带 `msime-zhuyin.db`），版本名称的繁体中文资源留待 #12271 统一生成，不在本 PR 手写 `values-zh-rTW/strings.xml`。

注音版的 `features.handwriting` 设为 `false`。注音版的 `method.xml` 不声明 `android:supportsStylusHandwriting`，键盘方案过滤、偏好回退和宿主冒烟测试均只保留大千注音与注音 9 键。共享 Rust 版本能力、Android `AppEdition` 能力字段和 Java 键盘方案判断共同读取这一声明，避免平台间出现不一致。其他中文版本的手写能力保持不变。

未来若提供原生繁体中文手写模型，再另开 issue 评估注音版手写能力，不在本次改动中改变模型或转换链路。

## Alternatives considered

- 继续在注音版提供简体模型手写并自动转繁体。实现改动较小，但会继续产生报告者指出的选字和字形偏差，因此不采用。
- 删除整个 Android 手写实现。这样会影响 full、拼音版和五笔版的既有能力，超出本 issue 范围，因此不采用。

## Consequences

注音版不再出现在 Android 键盘的手写方案列表，也不会向系统声明可接收手写笔输入。残留的手写偏好会回退到大千注音，已有中文版本和共享手写逻辑不变。由于本次改动涉及 Android 资源声明和宿主能力契约，已运行版本表与定向 JVM 检查，API 28/35 模拟器和带主动式手写笔的真实设备验收仍需 CI 或维护者设备补跑。
