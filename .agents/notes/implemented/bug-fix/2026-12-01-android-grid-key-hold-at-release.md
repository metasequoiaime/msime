# Agent Note: Android 14/18 键松手补判长按

Status: implemented

## Problem

nightly 的 API 35 设备套件（#12000）在 11-28、11-29 连着两晚报 `fourteen swipes off`：关掉「滑动输入符号」后长按 14 键的 C V，应当打开字母和符号选项，却输入了一组 `c`。

失败时输入法进程的主线程正好在长按期间卡住。两晚和后来的复跑里，按下之后约 0.1 秒起 `Choreographer: Skipped 35~52 frames`，`HWUI Davey!` 显示那一帧的 `IssueDrawCommandsStart` 到 `SwapBuffers` 用了 0.87 秒，是模拟器画一帧慢，不是我们在主线程上算东西。测试按住 `ViewConfiguration.getLongPressTimeout() + 200` ms 松手，主线程恢复时抬起事件经输入通道先送达，排在消息队列里的长按回调还没跑，按钮把这次按压当成点按。

这不是 11-28 前后哪次提交引入的：在通过的那晚（`91fbcedd7a`）和失败的那晚（`4b508eda09`）上各连跑三遍 `grid_symbols`，两边都是一遍失败、两遍通过，撤掉 #11978、#11976 也一样。11-28 那晚通过是碰巧没卡在这一下。真机上同样会遇到：低端机主线程卡一下时，用户按满了时限也只得到一个字母。

## Decision

- `GridKeyGesturePolicy.Gesture#holdAtRelease(heldMillis, longPressMillis)`：抬起与按下的事件时间之差不小于长按时限时，按 `hold()` 的规则处理，空闲且还没触发手势就转为 `OPTIONS`。组字中（`tapsOnly`）、已出符号、已横滑或长按回调已经打开过选项时不做事。
- `ImeLetterRows#bindGridLetterGestures` 的 `ACTION_UP` 在 `PENDING` 分支先问它：成立且抬起点还在键上（`TouchPointPolicy.releasedOnKey`，与按钮判断点击相同的放宽）时，`cancelKeyTouch` 撤掉按钮排着的长按回调和点击，`showGridLetterOptions` 打开选项，按「没拖进选项、弹窗留着等点选」的收尾播放反馈并计一次按键。手指已离开键帽时按钮自己也撤了长按，这里不补。
- 时间用 `MotionEvent` 的事件时间，不用当前时钟：主线程卡住时当前时钟会把很短的点按也算成长按。
- 只改 14/18 键。26 键字母键（`bindLetterGestures`）的长按是监听自己 `postDelayed` 的计时，同样会被主线程卡住挤到抬起之后，这次没有动。

## Alternatives considered

- **把设备测试的按住时长加长，或按到选项出现再松手**：只改测试，产品不变。不用：失败的是产品行为，真机卡顿时用户按满时限同样得到点按；测试里「组字中长按是点按」那几处也等不到选项出现。
- **自己 `postDelayed` 长按计时，不用按钮的长按回调**：与 26 键一致。不用：回调和计时一样排在消息队列里，主线程卡住时照样落在抬起之后；读屏的长按动作也只走按钮回调（见 [Android 14/18 键角标符号](../feature/2026-11-07-android-fourteen-eighteen-key-corner-symbols.md)）。
- **同一个 PR 里把 26 键也改掉**：两种键盘共用 `GridKeyGesturePolicy`，规则一致。这次不做：26 键还有按大小写写字的方案长按直接出角标（`holdSymbol`）和英文选项两条分支，各自要设备验收，留给单独的改动。

## Consequences

收益：长按按满时限就打开选项，不再因为主线程或渲染卡一下变成输入一个字母；nightly 的 `grid_symbols` 不再随模拟器渲染快慢时红时绿。

代价：主线程卡住时，选项在松手那一刻才弹出，按住期间看不到，也没法拖选，只能松手后点选；手指离开键帽的按压不补判。

验证：`GridKeyGesturePolicySmoke` 增加不到时限仍是点按、按满时限打开选项、回调已打开过时不重复、已出符号和组字中都不补判。设备上 `FourteenKeyDeviceSmoke -e grid_symbols true` 在 API 35 模拟器上连跑多遍，见 PR。
