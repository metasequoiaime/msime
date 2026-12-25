# Agent Note: 鸿蒙换了候选后横向候选条回到开头

Status: implemented

## Problem

鸿蒙手机和平板上，把横向候选条往后滑着找词，没找到又接着打字或退格，候选已经换成新的一份，候选条却停在原来滑到的位置。首选在屏幕左边外面，用户看到的是列表中段，要再滑回来。

候选条的 `Scroll` 没有绑定控制器，组字期间一直是同一个组件，换内容不会让它归零。展开面板有同样的行为，`refreshExpanded` 已经在换列表时滚回顶部，候选条没有。Android 和 iOS 打字后都会回到开头。

## Decision

- 候选条绑定 `candidateStripScroller`，`returnCandidateStripToStart` 在每次回报时比较是不是同一份列表，换了才回到开头。
- `CandidateStripScrollPolicy` 按拼写、光标、页码、方案、本地模式和九键筛选判断。拼写没变时到的在线候选、释义和停顿重解不动候选条，与 Android 的 `CandidateScrollAnchor` 用意相同。
- 上屏后联想没有拼写可比，按候选代次判断。
- 候选条没画出来时不调用控制器；重新画出来的候选条本来就在开头。

## Alternatives considered

- **按候选代次判断，和展开面板一样**：在线候选到达也会换代，用户正在往后找词时会被拉回开头。Android 的 #11847 修的就是这个。
- **换列表时重建 `Scroll`**：不用控制器，但每打一个字母都要重建整条候选。

## Consequences

- 云候选插在前面时，候选条保持原来的滚动距离，眼前的候选会往后挪一格。这与改动之前相同。
- 电脑候选窗、手写结果和英文补全的横条不变。
