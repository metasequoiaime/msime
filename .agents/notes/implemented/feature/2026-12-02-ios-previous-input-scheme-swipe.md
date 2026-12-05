# Agent Note: iOS 上下滑动作「上一个输入方式」

Status: implemented

## Problem

iOS 键盘换输入方案要先点工具栏的「输入方式」、在面板里找到目标方案再点一次，三步。实际使用里最常见的是两个方案来回切：中文全拼与九键双拼、全拼与五笔、中文方案与日语假名。Android 与鸿蒙的磁贴、Windows 的方案切换都留了「上一个方案」这条路，iOS 上只有「切到手写 / 从手写回来」记了进入前的方案（`schemeBeforeHandwriting`，#9703），其余方案之间切完就丢。

用户要求：在上下滑动作里加一项，滑一下就切回最近用过的另一个输入方式。

## Decision

- 新增 `LetterSwipeAction.previousScheme`（设置页名「上一个输入方式」，键面短名「上一种」），字母键的上滑、下滑和底行键的上滑、下滑都可以配。
- 最近一次被换掉的方案记在 App Group 的 `chineseInputSchemePrevious`（`InputSchemePreference.previousScheme`，存 `ChineseInputScheme` 的 rawValue）。放在 App Group 而不是键盘控制器的成员变量里：键盘进程在两次出现之间会被销毁，成员变量活不过一次收起。
- 写点在 `selectInputScheme` 成功之后：`InputSchemePreference.scheme = scheme` 后面紧跟 `previousScheme = previous`。于是 A → B 之后「上一个」是 A，B → A 之后「上一个」是 B，连着用两次就是在两个方案之间来回切。
- 动作执行时三条守卫：记下的方案存在、与当前不同、仍在 `offeredSchemes` 里。不满足就保持当前方案，用诊断条说明「没有可切换的上一个输入方式」——不能静默换到启用列表里的第一个方案上，用户滑一下是想见到原来那个。
- 英文模式下先 `toggleInputMode()` 回中文再切方案。「输入方式」指中文方案，否则切完屏幕上还是英文，看起来像没生效。
- 只有用户的方案切换会写这个值：键盘启动时恢复 `InputSchemePreference.scheme`、共享文档同步（`inputScheme = sharedValue`）都直接赋值，不走 `selectInputScheme`，不会把「上次启动时的方案」写进来。

## Alternatives considered

- **记成一整条历史栈**（最近 N 个方案依次回退）：更接近浏览器的前进后退，但用户描述的是「在两个输入方式之间快速切换」，栈只会让第二次、第三次滑到的不是预期那个；栈还要处理去重、方案被关掉后的清理，收益不成比例。
- **复用 `schemeBeforeHandwriting`**：已经在记「进入手写前的方案」。不采用：它只服务手写图块的进出来回，键位切换、共享文档同步都会把它清掉（`schemeBeforeHandwriting = nil`），拿它当通用的「上一个」会在用户切过任何别的方案后失效。
- **存进共享偏好文档**：可以跨设备同步「上一次方案」。不采用：共享文档的 `touch_keyboard_schemes` 只有 `selected` 和 `enabled` 两个成员，加第三个要改 client-core 的校验与三端解析；而且这是「这台设备上一次滑到了哪」的局部状态，跟着账号跑到另一台设备上没有意义。
- **滑动动作里直接列所有方案**：一个动作对应一个具体方案，等于把方案选择面板抄进滑动动作列表。不采用：动作列表已经二十多项，用户装几个方案就多几项，而且换方案后还要重新配。

## Consequences

- 常用的两方案切换从三步变一步；手势与「复制」「123」这些动作共用同一套阈值与预览气泡，不需要新的交互学习。
- 记下的方案被用户关掉后，滑动只提示不切换；用户改回启用后那条记录仍在，还能切回去。
- 只在中文方案之间切；中英文切换仍是原来的「切换中英文」动作。
- 「上一个」会被任何一次方案切换覆盖，包括从方案选择面板切、从功能菜单的手写图块切：那几次切换之后，滑回去的是刚离开的那个方案。

## Verification

- `KeyboardTests/input/PreeditDisplayEntryPointsTests.swift`：`previousScheme` 在 App Group 里往返；把 q 键下滑配成「上一个输入方式」后，从双拼滑到记下的全拼，再滑回双拼，两次之后记录也跟着互换；记下的方案不在 `offeredSchemes` 里时不切；两个新动作在设置页有全名、键面有短名。
- 既有 `KeyboardTests/input/LetterCornerHintTests.swift` 覆盖滑动动作的阈值、总开关和 `onSwipeAction` 的派发路径，新动作走的是同一个 `performSwipeAction`。
- 本机是 Windows，没有 Swift 工具链；上述用例靠 fork CI 的 `iOS Simulator (fork)` 与真机 IPA 确认。
