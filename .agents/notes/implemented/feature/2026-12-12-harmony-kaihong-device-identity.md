# Agent Note: 鸿蒙同一 HAP 适配 KaihongOS PC：设备形态、系统名与华为入口

Status: implemented

## Problem

上游的鸿蒙宿主按华为设备设计，同一个 HAP 拿到开鸿（KaihongOS）的 PC 上时有几处不对：

- 形态：`KeyboardFormFactorPolicy.isDesktop` 只认 `2in1`，而 KaihongOS 的 PC 级设备自报 `deviceType: "pc"`，于是候选窗按手机触屏形态画。
- 身份与文案：关于页页首一律写 `HarmonyOS 2in1`；帮助、语音识别服务、键盘手写这些共享设置页里的 `HarmonyOS` 是写死的；账号页仍然画出「华为账号登录」。开鸿设备没有 HMS，这些入口和文案都不该出现或该改成 `OpenHarmony`。

## Decision

同一个 HAP 同时面向华为鸿蒙设备与开鸿（KaihongOS）PC，不按设备另出包。

### 形态判定

`KeyboardFormFactorPolicy.isDesktop` 接受 `2in1` 与 KaihongOS 的 `pc`（大小写不敏感），未知形态仍按触屏处理。`deviceInfo.deviceType` 只在键盘/设置宿主内部读取，策略类保持可单测、不依赖 device-info 单例。

### 设备身份契约

设置宿主（`Settings.ets` 的 `SettingsBridge`）新增两个宿主能力字段并注册一个桥接方法：

- `device_type`：`deviceInfo.deviceType` 原值（`phone` / `tablet` / `2in1` / `pc`）。
- `os_name`：设备自报的系统显示名。只有 `canIUse('SystemCapability.AuthenticationServices.HuaweiID.Auth')` 为 false 时（非华为、没有 HMS 与 Account Kit）才报 `OpenHarmony`；华为设备不填，共享 UI 缺省按平台名 `HarmonyOS`。
- `huaweiAccountAvailable()`：同一个 `canIUse` 结果，共享账号客户端据此决定提供不提供 `huaweiLogin`。

共享 UI 用 `packages/ui/src/settings/label-helpers.ts` 的 `harmonyOsName(host)` 和 `harmonyIsHuawei(host)` 读取，不再各处自己判断。`os_name` 是唯一判据，避免"识别设备是不是华为"散落成多套字符串比较。

### 界面

- 关于页页首按 `device_type` 显示真实形态：`pc` → `PC`、`2in1` → `2in1`，手机平板保持系统名。
- 系统信息与支持诊断优先用 `os_name`。
- 帮助首段、联网说明、语音「识别服务」、键盘手写标题都按系统名取词；非华为设备不画「HarmonyOS 系统识别」选项，也不显示「也可使用 HarmonyOS 系统语音识别」那句（开鸿没有 CoreSpeechKit）。
- 设置页顶部那排开发者快捷按钮只在 `BuildProfile.DEBUG` 构建里出现，正式包不再盖在页面右上角。

## Alternatives considered

- **按渠道出两个 HAP（华为一个、开鸿一个）**：能避开运行时分叉，但要维护两套签名、两套更新与发布流程，而且用户装错包的概率不低；同一 HAP 的代价只是若干个 `canIUse` 分支，明显更划算。
- **按 `deviceInfo.brand === "HUAWEI"` 判华为**：品牌字符串随 ROM 与机型变化，且应用真正依赖的是 HMS 能力而不是品牌；`canIUse(HuaweiID.Auth)` 直接问能力，也顺带覆盖以后可能出现的非华为 HMS 设备。最初误用了不存在的 `SystemCapability.Account.AccountKit`，导致华为设备也被判成非华为，已改回真实 syscap。
- **在共享 UI 里直接写 `OpenHarmony`**：反过来的错误同样存在——华为手机上会印错。系统名必须由宿主上报，UI 只做缺省值。

## Consequences

- 新增宿主能力字段 `device_type`、`os_name` 与桥接方法 `huaweiAccountAvailable`；旧 HAP 没有这些字段/方法时，共享页按"华为设备 + HarmonyOS"的旧行为处理，不需要同时升级两端。
- 开鸿 PC 走桌面候选窗，系统语音相关入口和华为账号登录不再出现。
- 本次只处理上面这些设备身份与文案；`VoiceInputConfiguration`、账号设备信息里遗留的 `HarmonyOS` 字样没有一起改，留待后续单独评估。
