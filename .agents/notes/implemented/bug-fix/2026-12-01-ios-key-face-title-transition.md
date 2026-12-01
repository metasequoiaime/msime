# Agent Note: 键面换字不带动画，去掉切层时的字叠字

Status: implemented

## Problem

切 123 层、切中/英、切键盘之后，底行和字母区会闪一下旧字：`123` 键上压着「中/英」的字形，空格键上「拼音」叠着「space」，14 键的分词键上「符」叠着「分词」，日语九键从假名层切数字层时两套假名与数字一起出现。只在被按过的键上出现，且只在按键后紧接着换字时出现。

根因是 `UIButton.Configuration` 的标题过渡：按钮一旦被手指按下过，之后改写 `configuration.title`（或整份 `configuration`）时，UIKit 会给 `UILabel` 层挂一个 0.25 秒的 `CATransition` 淡入淡出。键盘在按下那一刻就改写键面（切层、切语言、横滑取数字都发生在按下期间），于是旧字还没淡出、新字已经淡入，两层文字重叠。九键的数字页此前单独修过一次（`applyNineKeyDigitLayer`），其它入口没有跟进。

## Decision

所有「键面在运行中换字」的入口一律包进 `UIView.performWithoutAnimation`，并且键面没变时先比再写，避免每次重排都重写配置：

- 语言键、九键中键、`123` 键、底行「符/符号」、快捷标点键、`#+=` 层的逗号键、九键右列结束标点键（`applyLanguageKeyFace`、`updateLanguageModeButton`、`updateNineKeyMiddleKey`、`updateKeyboardLayout`）；
- 空格键面（方案短名、`space`、「空格」与麦克风图标）与空格拖动的「移动光标」标题（`updateSpaceKeyTitle`、空格拖动手势）；
- 回车键面（「换行/发送/确认」与日语「改行/確定」）、⇧ 与全拼分词键、整排字母的大小写与韩文 jamo（`updateReturnKey`、`styleShiftKeys`、`updateLetterCaseControls`）；
- 符号行键面与藏文的 `=`、`#+=` 整页换字、14 键分词键（`updateSymbolKeyFaces`、`updateSymbolLayerFaces`、`updateFourteenKeySeparator`）；
- 九键左右列「笔画/拼音」「单字/全部」开关、日语九键的假名↔数字层与 flick 键面、九键横滑取数字的 `ABC → 2` 与松手还原、14/18 键横滑时把键面换成滑到的字母。

规则写进了这些方法的注释：**正在被按或刚被按过的键换标题/图标，必须包在 `performWithoutAnimation` 里；键面没变先比再写。** 后续新增键面入口照这条做。

## Alternatives considered

- **全局 `UIView.setAnimationsEnabled(false)`**：一处就够。不采用：键盘还有候选栏展开、面板进出、提示气泡等真正需要过渡的地方，全局关闭要再逐处打开，漏一处就是另一种「没有动画」的回归。
- **改用自绘 `UILabel`，不再用 `UIButton.Configuration`**：从根上绕开标题过渡。不采用：等于重写键面绘制（内边距、图标排版、主题色、读屏都跟着改），为一个 0.25 秒的过渡不值。
- **只在切层处关闭**：切层是报告里最明显的路径。不采用：按中/英、九键横滑、面板开关、日语层切换都走同一类换字，漏一条就还有残影，事后很难再定位是哪一条。
- **换字前先 `setTitle("", for:)` 再写新字**：能让旧字立即消失。不采用：中间会出现一帧没有字的键面，快速连按时能看到空键闪一下，比淡入更难接受。

## Consequences

- 所有切层、切语言、换方案的键面变化都是立即生效，没有淡入淡出；这正是键面该有的表现（键面表达的是「当前是什么」，不是过渡效果）。
- 代价是每个换字入口都要显式包一层，新增入口漏包就会复发；规则写进了注释，但没有任何机制能自动发现漏包，只能靠真机手感。
- 「先比再写」顺带减少了重复配置赋值，宿主每次文字变化都会触发的路径（`updateReturnKey`）不再每次重新布局两个回车键。

## Verification

- fork CI 的 `iOS Simulator (fork)`（编译 + 键盘与设置单测）与 `iOS unsigned IPA (fork)` 均通过（run 46547160904）。
- 本机为 Windows，没有 Xcode，残影这类动效问题无法在本机复核；由维护者装机后逐项复验（123/中英/空格/回车/⇧/符号行/九键面板）。
