# Agent Note: 鸿蒙邮箱后缀等上屏落地后再匹配

Status: implemented

## Problem

鸿蒙手机在直接英文里打到 `me@`，候选栏不出邮箱后缀，要再按一个键才出来；之后每一键也都慢一步。

会话在 `insertTextSync` 返回后立刻读上文、匹配后缀，并认为这次读到的就是现在的上文，编辑器回报时便不再重读。对照 OpenHarmony 的 ArkUI 源码（5.1、6.0 和主干相同），文本框的 `InsertValue`、`DeleteBackward` 只把改动放进 `inputOperations_`，到下一次布局的 `BeforeCreateLayoutWrapper` 才执行，所以立刻读到的是改动之前的文字。

不重读是 [空闲与热路径开销](2026-10-27-harmony-keyboard-idle-and-hot-path-costs.md) 引入的优化，前提是同步调用返回时改动已经落地。拼音模式上屏走异步的 `insertText`，本来就会在回报时重读，不受影响。

## Decision

- `editEditorSync` 发出的改动也按还没落地对待，回声到齐之前读到的上文不算数，编辑器回报时重读一次。`CaretContextEcho` 的规则不变。
- 选区回报时英文补全和邮箱后缀合起来只读一次上文。英文补全原来在这里就要读一次，所以直接英文每个字母仍是两次同步读，没有变多。

## Alternatives considered

- **上屏后把刚打的字拼到读到的上文后面**：能省掉重读，但不知道读到的是改动前还是改动后的文字，像 `gg` 这样的重复字母分不出来。
- **去掉上屏后立刻读的那一次**：落地快的编辑器里候选会晚出现，英文补全也依赖这一次。

## Consequences

- 行为依据是公开源码和按它写的编辑器替身，没有在设备上复现。
