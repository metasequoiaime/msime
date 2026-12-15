# Agent Note: Windows 延迟候选隐藏不取消组字

Status: implemented

## Problem

Windows 宿主在方向键翻候选时，候选视图的确认和 `HideCandidateWnd` 可能因输入队列拥塞交错。旧路径先在 `FocusedSession::hide_candidate` 里取消当前组字，再把事件标成 `internal_late_event` 交给候选信箱做 24 毫秒宽限。于是过期的隐藏通知会清空 Engine 会话，候选窗即使短暂保留也无法继续点选或输入。

[#12101](https://github.com/metasequoiaime/msime/issues/12101) 报告预编辑仍可输入时候选窗偶发消失。当前 Windows 的合成用例复现了后续一条路径：Engine 保留组字，但候选信箱的宽限到期后清掉了这一代视图。TIP 随后对同一焦点租约发 `ShowCandidateWnd` 时，只撤掉了隐藏标志，已清掉的候选要等再按一键才会重新生成。

[#11457](https://github.com/metasequoiaime/msime/issues/11457) 报告 Chrome 中候选可见但无法上屏，并伴随候选窗偏位。合成用例确认另一条路径：Engine 已经取消组字，且候选信箱尚在宽限期间时，`ShowCandidateWnd` 或 `MoveCandidateWnd` 会撤掉清理，并把旧候选移到新的位置。Chrome 视频里的实际事件顺序仍待复验。

## Decision

`SessionPump` 在处理事件任务开始时先根据队列等待时间判定延迟隐藏，并把这个事实传给 `InputState::hide_candidate`。`FocusedSession` 对仍有 `editing_text` 的延迟隐藏返回独立的 `Late` disposition，保留已确认的组字；候选信箱继续按原有 `internal_late_event` 规则延迟收起界面。正常隐藏仍立即取消组字，已结束的会话和上屏后联想沿用原有分支。

输入线程把 `Late` disposition 标到内部事件副本，候选信箱在宽限到期时收起候选并保留这次组字的视图。同租约的下一次 `ShowCandidateWnd` 可以恢复该视图。普通取消和宽限期间到达的较新取消仍清空视图，焦点或连接代次改变后也不能读到旧候选。

宽限到期前收到 `ShowCandidateWnd` 或 `MoveCandidateWnd` 时，候选信箱先完成已经取消的组字的视图清理，再保存新锚点。输入线程保留组字的延迟隐藏仍允许位置更新撤销待处理的隐藏。这样宽限仍可吸收迟到的界面通知，位置更新也无法延长已取消候选的显示时间。

Windows Server 冒烟覆盖延迟隐藏保留组字、普通隐藏清空组字。主线夹具在取消后直接测试方向键，因当前没有组字而无法布防。夹具用同一按键重新开始一段组字，再执行原方向键和断言。候选信箱用例覆盖收起后同租约 Show 恢复候选，以及取消组字后 Show 不再恢复旧候选。

## Alternatives considered

- **只延长候选信箱的 24 毫秒宽限**：不能恢复已被 `FocusedSession` 取消的 Engine 会话，候选仍然无法点选，因此放弃。
- **所有隐藏都不取消组字**：会破坏焦点转移、Esc 和宿主正常收起候选的语义；只对已标记的延迟隐藏且仍在组字时保留会话。

## Consequences

延迟到达的旧宿主隐藏不再让方向键后的候选会话消失，候选窗仍可按现有宽限逻辑等待后续视图。队列等待时间现在在调用 `hide_candidate` 前计算，新增参数只影响候选隐藏路径；正常隐藏、预测联想和续接上屏的处理保持不变。Windows Server 冒烟增加一个真实 `FocusedSession` 行为断言；仍需在报告者的 Windows 11 预览版和真实编辑器中复验视频中的 Up/Down 与点击路径。
