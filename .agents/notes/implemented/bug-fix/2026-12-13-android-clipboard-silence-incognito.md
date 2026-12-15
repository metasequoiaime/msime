# Agent Note: 无痕输入时剪贴板面板说清原因并给出关闭入口

Status: implemented

## Problem

0.9.0 上有用户报告 Android 剪贴板历史一直是空的：复制之后面板里始终是「复制的文字会自动出现在这里」，条数是 0。逐项排查后系统一侧全部正常——复制后系统剪贴板里有 `text/plain`、时间戳正常、没有 `EXTRA_IS_SENSITIVE`；`appops` 显示水杉确实读过剪贴板；共享存储能读也能写（在设置里新建一个分类能成功）。剩下的唯一可能就是 `ImePrivacyGate` 的隐私判断：**无痕输入开着**。

这条路径从设置开关到用户看见的现象中间没有任何反馈：`captureClipboard()` 在隐私判断处 `return`，不记、不提示、不打日志；面板照旧画「复制的文字会自动出现在这里」，看上去就是剪贴板坏了。键盘上也没有任何一处表明无痕正开着，用户找不到是谁在拦。

## Decision

把「剪贴板历史为什么收不到新内容」从一个布尔判断变成一个枚举 `ClipboardHistoryPolicy.Silence`（`NONE` / `INCOGNITO` / `PRIVATE_EDITOR` / `NO_LEARNING`），判断按用户能动手的先后排序：先看键盘上的无痕输入，再看这个输入框自己的属性。`ImePrivacyGate.capturesClipboard()` 与面板上的那句说明读同一个方法，两处不会再给出不同答案。

面板「全部」视图空着的时候按原因说话：无痕那一种附一个「关闭无痕输入」按钮（三种原因里只有它是键盘上的开关，就在面板里直接关；走显式写 `false` 的 `disableIncognito()` 并在保存起止时重画开着的剪贴板面板，避免点完画面停在旧文案上或重复点按误切回开启），另外两种只说明原因和"换到别的输入框就会记下来"；切到空的自定义分类时仍保留原来的分类空提示。

`captureClipboard()` 的每个失败分支各写一条 `ImeLog.i`（无痕/密码框、历史关着或存储没建好、剪贴板里没有可保存的文本、内容被系统标为敏感、这一条已经处理过），拒绝和异常各一条 `ImeLog.w`。只记原因，不记内容。

`platforms/android/check-host.sh` 里那条「存储答复之后才记为已处理」的检查原来用 `rg -A 30` 截取函数体：`captureClipboard` 多几句日志就把 `rememberHandledClip` 顶出窗口，Android host 在 23 秒里失败。这是顺序检查，不是距离检查，改成按缩进取出整个函数体再比较先后，往后加诊断不会再误报。

## Alternatives considered

- **只在键盘上加一个无痕标记**：更贴近「用户不知道自己开着」这个根源，但要在候选区占一行，和「直接输入」「准备中」这类常驻标签抢位置，改动落在无法离线验证的布局代码上；而用户看到"空"的地方就是剪贴板面板，先在这里把话说清，标记留给下一项。
- **面板里一律写「可能开着无痕」**：密码框和不吃个性化学习的输入框也会空，一律归到无痕是错的说法。
- **每次捕获被挡都弹提示**：复制是高频动作，命中隐私规则属于正常情况（原来的静默是对的），弹提示会盖住键盘顶部那一行。
- **让面板直接不显示这个入口**：密码框里本来就不该引导用户去关无痕，但完全藏起来又会回到"看得出问题、说不出原因"的起点。

## Consequences

无痕开着时用户打开剪贴板面板就能看到原因，并能当场关掉；密码框和要求不记录输入内容的输入框也会写明是哪一种。键盘本身仍没有无痕状态标记，这是下一个该补的缺口，需要设备验证布局。

`ImeLog.i` 受 `developer_options.log_level` 控制（默认 `warn`），所以这些诊断行只在开发者选项把级别调到 `info` 或 `debug` 时出现在 logcat；拒绝与异常是 `warn`，默认就在。

## Verification

- 新增 `platforms/android/tests/clipboard/ClipboardSilenceSmoke.java`：覆盖四种判断、三种同时成立时的优先级（无痕 > 密码框 > 不学习）、三种文案各不相同且都提到能动手的那一处，以及 `NONE`/`null` 不带说明。
- JVM 冒烟：本机（Windows + JDK 27 + `android-35/android.jar`）编译全部非 `home/`、非 androidx/ML Kit 的客户端源码与 404 个冒烟源文件后逐个运行，366 个通过、34 个失败；失败全部是 Windows 文件系统不支持 POSIX 权限、符号链接、`fileKey()`，以及需要从仓库根读契约文件的既有环境限制。`ImePrivacyGateSmoke` 的那条 inode 断言在暂存本次改动后的基线里同样失败，与本次改动无关。
- 设备上未验证：面板的新空状态和「关闭无痕输入」按钮需要构建 APK 才能看，本次没有构建。
- `bash platforms/android/check-host.sh` 在 WSL（Linux JDK）上跑到了逐文件 `javac` 那一步，所有 guard（含本次改的那条顺序检查）通过；`javac` 因本机 JDK 版本较新，报 `KeyboardActionRowSmoke` 的 `dangling-doc-comments` 警告被 `-Werror` 拦下，与本次改动无关。
