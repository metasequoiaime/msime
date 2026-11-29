# Agent Note: iOS 切换到水杉时首帧前的同步工作

Status: implemented

## Problem

维护者反馈：iOS 上每次切换到水杉，键盘都要空白 1 到 2 秒才出现。2026-11-28 在 iPhone XR（iOS 18.7.11）上实测，用的是 Release 包加临时 `os_log` 埋点和设备 syslog，并录了一次 Time Profiler。

- 每次切换系统都新起一个扩展进程（pid 每次不同）。所以缓存只在进程内有效的方案都帮不上忙，首帧前的工作每次都要从头做一遍。
- 从 `loadView` 到 `viewDidAppear` 实测 828 到 1016 ms，全部在主线程上，挡在第一帧前面。其中：
  - 准备选项（`prepare_host`）60 到 108 ms。
  - `installKeyboard` 约 135 ms。
  - viewDidLoad 之后的首次布局约 150 到 200 ms。
  - `viewWillAppear` 里同步建引擎会话 126 ms。这一段主线程在等输入线程，输入线程上只有约 32 ms CPU，其余是读词库的 I/O 等待。
  - 整棵按键树换装三遍，合计约 115 ms。
- 换装三遍的原因：
  - `viewDidLoad` 时视图不在窗口里，走一遍完整换装，并留下 `keySkinNeedsWindowPass`。
  - `viewWillAppear` 时视图已经在窗口里，按这个标记再走一遍完整换装。
  - `viewIsAppearing` 拿整份 `UITraitCollection` 比较，宿主在这两个回调之间补上的无关 trait 也算变了，于是第三遍。
  - 每一遍都给每个按键重设 `UIButton.Configuration`，提交时 UIKit 再逐个解析，这是 Time Profiler 里最热的一块。
- `installKeyboard` 把假名九键整块、#+= 符号层三排和大千的共享符号行也建好再藏起来。之后的布局和换装都要走这些隐藏按键。

装新版本后第一次出现时，还要额外花约 500 ms 把资源整包 SHA-256 一遍。这是 `verified-resources.json` 在安装路径变化后的正常失效，每个版本只发生一次，这次不改。

## Decision

只改首帧前的同步工作，按键盘的可见行为不变：

- **提前建会话**：`viewDidLoad` 末尾先开 `AppGroupLockActivity`，再调 `MetasequoiaInputSessionBridge.prewarmDictionarySession`，在输入线程上异步建会话。
  - 输入线程是串行任务队列。`resumeDictionarySession` 里一次排在它后面的 `MSIMEInputThread.sync` 取回结果，此时会话一定已经建完，就接过来用。
  - 接过来前要比对选项：比对的是建会话那一刻排序后的 JSON，挂起期间偏好变了就销毁它重建。
  - 网格、全角、标点、AI 凭据和隐私标记跟以前一样，在接过来之后重放。
  - 没接过来的会话在三种时候销毁：`suspendDictionarySession`、桥的 `deinit`、控制器的 `prewarmedSessionLifetime`（5 秒）到期而键盘仍未出现。
  - `holdsSession` 把预建的会话也算作持锁；`releaseDictionarySession` 在挂起时遇到它也会去放锁。
  - 诊断行变为 `dictionary_resumed ms= prewarmed=`。
- **换装只比较颜色相关的 trait**：`appliedKeySkinTraits` 改为 `KeyColorTraits`，只比明暗、对比度、色域和界面层级。
- **窗口内补走只解析阴影**：皮肤没变、只是需要在窗口里补一遍时（`keySkinNeedsWindowPass` 或颜色 trait 变了），调 `resolveKeyShadows`，按现在的 trait 重新解析 `layer.shadowColor`，不重设按键配置。按键配置里的颜色都是动态色，会自己跟着 trait 解析。只有阴影是 `decorateKey` 当时解析好的静态 `CGColor`。皮肤变了才走 `recolorKeys`。`viewIsAppearing` 改为调 `applyKeyboardSkin(onlyIfChanged: true)`。
- **配置没变就不赋值**：`recolorKeys` 和 `decorateKey` 先比较 `UIButton.Configuration`，相同就跳过赋值。
- **按需建**：
  - 假名九键整块由 `ensureJapaneseKeys` 建，插在手写区之前。
  - #+= 符号层三排和共享符号行由 `ensureSymbolRows` 建，插在底行之前。
  - 两者都在 `updateKeyboardLayout` 第一次要画它们时才建，建好后一直保留，与 14/18 键的 `ensureAlternateLetterRows` 同一模式。
  - 后建的行照旧补上：等高约束、键距、iPad 分离中缝（从 `installSplitGaps` 拆出的 `installSplitGap(inRow:root:)`），以及在窗口里时的阴影解析。

## Measurements

iPhone XR，Release 包，同一套切换流程（Safari 地址栏，在系统键盘列表里从搜狗切到水杉），`loadView` 到 `viewDidAppear`：

| 阶段 | 改前 | 改后 |
|---|---|---|
| 合计 | 828 到 1016 ms | 449 到 510 ms |
| `viewWillAppear` 里建会话 | 126 ms | 2 到 4 ms |
| `viewWillAppear` 里的换装 | 约 46 ms | 约 1 ms（只解析阴影） |
| `viewIsAppearing` 里的换装 | 约 41 ms | 不再发生 |
| `installKeyboard` | 约 135 ms | 约 108 ms |
| viewDidLoad 之后的首次布局 | 150 到 200 ms | 约 118 ms |

## Alternatives considered

- **把 `prepare_host` 移出首帧路径或放到后台**：每次切换省 60 到 100 ms，是剩下最大的一块之一。没有做。`viewDidLoad` 一开头就要用准备好的偏好来决定方案、键面、明暗和高度；要并行就得先另外读一遍偏好文档，再把桥上所有读 `options` 的路径都改成"可能还没准备好"，改动面和风险都比这次的其他各项大。
- **会话改成完全异步，第一次按键时才等**（[低端机功耗](2026-10-27-ios-keyboard-low-end-power.md) 里否掉的那条）：能把会话彻底移出首帧。但主线程上读 `handle` 的地方都要处理"正在建"，快速收起时挂起和在途创建会竞争。本次的预建等于把"等"挪到了 `viewWillAppear`，此时会话早已建完，取得了同样的收益，又保住了"`resume` 之后立刻有句柄"这条契约。
- **会话保持在 `viewWillAppear` 里建，只与这个回调里的其余工作并行**：不动 [#10634 的持锁约束](2026-11-02-ios-keyboard-session-only-while-shown.md)。但 `viewWillAppear` 在建会话之后几乎立刻就要用它（同步方案、学习偏好、重载偏好），能重叠的只有十几毫秒。
- **viewDidLoad 那一遍换装干脆不走按键树**：刚建好的按键本来就按当前皮肤上色，看起来多余。但候选条底色、九键侧栏、角标颜色和回车键这些只有 `recolorKeys` 会设，只调 `loadViewIfNeeded` 的单测也依赖这些颜色。最后改为"配置没变不赋值"，保留这一遍、去掉其中最贵的赋值。
- **九键外框和数字九宫格也按需建**：数字九宫格是所有键面的 123 入口，与九键共用 `nineKeyContainer`，各处直接引用其中的按键和约束，拆开风险大，这次不动。
- **按目录分别记资源校验标记**：最初怀疑主 App 与键盘扩展互相覆盖 `verified-resources.json`，导致键盘每次都要重新哈希。查证后不成立：App 调 `prepare_host` 时传的就是扩展包里的 `EngineResources`（`MetasequoiaInputSessionBridge.wubiCodes` 的注释写明了这一点）。真机对照也显示，打开 App 后键盘的准备只要 74 到 108 ms，没有重新哈希。

## Consequences

- **收益**：切到水杉时我们自己的首帧前工作约减少一半（见上表）。不用假名九键、不进 #+= 的人，键盘少建四五十个按键，内存也相应少一些。
- **代价：持锁提前**：会话从 `viewDidLoad` 末尾起就持着 App Group 里的锁，比 [#10634](2026-11-02-ios-keyboard-session-only-while-shown.md) 定下的"只在可见期间"提前了一段（真机上 300 到 400 ms），由 expiring activity 和 5 秒到期兜底。只建了控制器却一直没出现时，锁最多多持 5 秒，App 的独占维护会多等这么久。
- **代价：按需建有一次性开销**：第一次切到假名九键或第一次进 #+= 时要现建这些行，开销从首次出现挪到了首次切换。
- **代价：控制器复用时仍同步重建**：同一个控制器第二次出现（收起后系统复用它）时没有预建的会话，仍在 `viewWillAppear` 里同步重建。实测切换时系统每次都新起进程，所以没处理这种情况。
- **代价：测试成本**：所有单测里的控制器在 `loadViewIfNeeded` 时都会在后台建一次会话，CI 上多出这些会话的创建开销。
- **剩下的大头**：进程启动（这次没量到可靠的数，WDA 开着辅助功能时会多出约 0.7 秒的 AX bundle 加载）、`installKeyboard` 约 108 ms、首次布局约 118 ms、`prepare_host` 60 到 100 ms。要继续往下压，就要减少首屏建的视图（九键外框、单手侧栏、数字行），或者把 `prepare_host` 并行化。
- **重访信号**：
  - 诊断日志里首次出现的 `dictionary_resumed` 带 `prewarmed=0`，说明预建没生效，可能是挂起期间偏好变了，也可能是预建失败。
  - 预建之后出现 `suspension_imminent ... session_held=1` 却没有对应的 `suspension_released`，说明还有持锁进挂起的路径。

## Verification

- 单元测试（`MSIMEKeyboardTests`）：
  - `testAPrewarmedSessionIsAdoptedOnResumeAndAlwaysReleased` 覆盖四点：预建的会话持锁；`resume` 时被接过来（`resumedPrewarmedSession`），九键网格在接过来之后重放、打得出「你好」；偏好变了就丢掉重建且不留锁；挂起和桥释放都能放掉没接过来的会话。
  - `testKeyboardHoldsTheDictionaryLeaseOnlyWhileItIsShown` 改为验证三点：没出现的控制器到期放锁；第一次出现接过预建的会话；出现之后不会到期放锁。
  - `testReappearingWithAnUnchangedSkinLeavesTheKeysAlone` 改为验证：窗口外换过装的按键，进了深色窗口后 `viewIsAppearing` 只按窗口 trait 重新解析阴影，不重设按键配置。
  - `testNineKeyDigitLayerKeepsTheGridAndRestoresLetters` 允许没建过的 #+= 行不在视图树里。
- 真机（iPhone XR，iOS 18.7.11，Release 签名包）：
  - 上表数据来自设备 syslog 里的临时埋点，埋点已删除。
  - 切换后键盘外观与改前一致：阴影、配色、14 键键面。
  - 123 数字九宫格和符号面板能正常打开。
  - 没有在真机上进过 #+= 层和假名九键，这两处的按需建靠单测覆盖。
