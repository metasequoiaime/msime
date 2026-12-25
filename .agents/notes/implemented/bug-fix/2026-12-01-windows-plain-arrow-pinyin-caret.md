# Agent Note: Windows 普通左右键按字母移拼音光标

Status: implemented

## Problem

#11909：Windows 0.6.1 组字时按 ←/→，拼音里的光标不动，打错的字母改不了；「移动光标后编辑光标后的部分」开不开都一样，记事本和其他应用都这样。

原因是 Windows 的 TIP（`tsf/Key/KeyHandler.cpp` 的 `_HandleCompositionArrowKey`）和 Server（`src/ipc/ServerSession.cpp` 经 `sentence_edit_command`）在全拼、双拼里把不带修饰键的左右键换成整句改字命令 `MSIME_CONVERSION_LEFT/RIGHT`。首选是一字一音节的整句时（打错的 `gognzuo` 被纠错成「工作」也算），引擎进入改字：焦点在汉字之间移动，组字原文不变、字母光标停在末尾（`crates/engine/src/session/conversion.rs` 的模块说明）。光标后编辑要光标停在组字中间才生效，所以那个设置项也不起作用。

macOS 因为同样的抱怨（#7771）已经改回发字母光标命令，见 [macOS 普通左右键编辑拼音光标](2026-10-14-macos-plain-arrow-pinyin-caret.md)；Windows 和 Linux 留着改字入口。

## Decision

Windows 的不带修饰键的左右键在所有方案里都发字母光标命令 `MSIME_MOVE_LEFT/RIGHT`，全拼、双拼也是，与 macOS 相同。TIP 和 Server 两份会话对同一个键发同一条命令：TIP 的 `_HandleCompositionArrowKey` 直接发字母光标命令，Server 的 `ServerSession::key` 把 `translate_key` 的命令原样送进会话。去掉随之不再使用的 `sentence_edit_command`、`HostEditsSentence`、`scheme::EditsSentence` 和 `_HandleCompositionArrowKey` 的 `letterCaret` 参数；TIP 延迟按键的影子状态在全拼、双拼里也照常推算左右键移动的光标，不再作废投影。

Shift/Ctrl+左右的分段命令、`navigation.left_right` 在输入串两端把左右键换成移动候选、改字状态下的重画判断（`HostCompositionNeedsRedraw`）和 Esc 退出改字都不变。引擎的整句改字 API 保留，Linux 的入口不在这次改动里。

只移光标的键也要让 TIP 自己那份候选列表跟上（#12664）。共享 runtime 每次派发都换一代候选，光标停在组字中间时候选还换成光标前那段的；而 `HostCompositionNeedsRedraw` 比的是高亮下标，首选仍是 0 就判为没变，TIP 留着旧的一代。之后选词时 `_SelectHighlightedHostCandidate` 按代次拒绝：整段上屏还能退回去写 Server 的文字，只选一段（`NeedToCreateWord`）没有退路，数字键返回 `S_FALSE`，延迟按键队列把它重放到上限后清队列并重连。所以左右键、分段移动和第二下 Home 移光标时都调用 `_SyncHostCandidateList`，把列表换成宿主会话当前视图，组字文字不重画。

## Alternatives considered

- **代次变了就走整段重画（`HostCompositionNeedsRedraw` 加比代次）**：改动最小。但左右键的重画不等 Server 的预编辑，「拼音分词」样式会改画宿主会话的兜底文字，每按一次左右键都可能让行内文字变样。
- **有 Server 回复时跳过代次检查**：能救数字和空格，但读不到回复时仍按旧列表选，列表本身还是错的。
- **只在字母光标不在末尾时进改字，或者改字时再按一次左键退回字母光标**：保留改字入口。但报告者正是在末尾按 ← 想回去改字母，第一下就会进改字，问题照旧；多一种状态也更难解释。
- **把改字挪到另一组键（比如 Alt+左右）**：功能不丢。但 Windows 上 Alt 组合会进系统菜单和应用快捷键，键位要另外评审；这次只修缺陷，不新增键位，macOS 改回字母光标时也没有另给入口。
- **同时改 Linux**：三个桌面行为一致。Linux 没有对应的 issue，改它会直接改变 Linux 用户的手感，按 AGENTS.md 要单独授权，这次只记录差异。

## Consequences

- **收益**：Windows 上全拼、双拼组字时左右键能把光标移到打错的字母上修改，光标后编辑也能在组字中间生效，行为与 macOS 和旧版 Windows 输入法一致。
- **代价**：Windows 用户不能再用普通左右键进入整句改字；Linux 仍是改字入口，三个桌面暂时不一致。
- **代价**：每次移光标多读一次宿主会话视图、多更新一次本地候选列表，与打一个字母时相同。
- **#12664 的验证**：`plain_arrow_caret.cpp` 在真实会话里确认移光标后首选仍高亮、候选和代次都换了、旧身份被拒、新身份能只选一段；`space_host_selection_wiring.cpp` 按源码检查三条只移光标的路径都同步候选。TSF 编辑会话本身没有在 Windows 真机上跑过。
- **验证**：`platforms/windows/tests/input/plain_arrow_caret.cpp` 用 Server 与 TIP 两份真实会话打 `woshi`，先确认这串在旧命令下会进改字且字母光标停在末尾，再按两次 ←、退格、补字母、→，两边原文和光标都跟着动且不进改字；`reply_composer.cpp` 断言不带修饰键的左右键翻译成字母光标命令。这些测试经 `scripts/test-windows-native-run.py` 在非 Windows 主机上执行，CI 只编译不运行；没有在 Windows 真机或记事本里按过。
