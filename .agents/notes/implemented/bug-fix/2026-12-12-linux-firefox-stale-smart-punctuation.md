# Agent Note: Linux IBus Firefox 提交后的过期前文

Status: implemented

## Problem

#12285 报告 Ubuntu 24.04、IBus 和 Firefox 页面中，中文模式输入中文后标点偶尔变成英文。现有 IBus 逻辑在 `set_surrounding_text` 到达时清掉输入法自己刚上屏的影子；Firefox 在提交后可能继续发布旧的 surrounding text，光标前的旧 ASCII 预编辑字符就会被智能标点误当成真实前文。

## Decision

保留最近一次由输入法自己上屏的末字符类别，直到下一次非智能标点按键、编辑键、焦点变化或其它会改变光标位置的动作。surrounding text 光标前若是 ASCII 字母或数字，而这个临时类别明确表示最近一次提交的末字符不是 ASCII 字母数字，则按最近一次提交的中文前文处理；正常提供 ASCII 前文时仍沿用 surrounding text。已有的 IBus 直通 ASCII 字母数字临时值继续优先用于没有前文或过期光标位置的场景。

回退值只存在当前输入会话内存，不写偏好、日志或用户数据。输入法自己上屏新的标点会更新类别，避免过期值跨过下一次标点；光标移动、删除、其它按键和失焦会清除它。

## Alternatives considered

- **继续完全信任 Firefox 的 surrounding text**：实现最简单，但会把提交后的旧 ASCII 预编辑当成当前文档前文，复现 #12285。
- **无论 surrounding text 内容如何都使用最近一次 Engine 提交**：会把用户移动光标后其它位置的文档误判成刚提交的文本，因此只在光标前呈现 ASCII 且临时提交类别明确为非 ASCII 时回退。
- **按 Firefox 客户端名称绕过 surrounding text**：依赖应用名称且无法覆盖同一协议问题的其它客户端，保留输入法与客户端无关的前文一致性规则。

## Consequences

- Firefox 在提交中文候选后发布旧 ASCII surrounding 时，下一次 `,`、`.`、`:` 仍按中文前文输出全角标点。
- 真实 ASCII 字母或数字紧跟中文提交时仍由直通前文或有效 surrounding text 触发智能标点，既有数字后、字母后直出规则不变。
- 本次只改 IBus Linux 宿主的前文快照，Fcitx5、Windows 和其它平台不受影响。

## Verification

- IBus runtime smoke 新增合成回归：先提交固定中文短语，再发布光标位于 ASCII 旧文档末尾的 surrounding text，冒号必须提交为全角 `：`。
- 原有 IBus 直通数字、无 surrounding text 和过期光标回归保持在同一套测试中。
- 待在 Ubuntu 24.04 Wayland、IBus 1.5.29、Firefox 页面真实编辑器中复验；本机未运行桌面设备验收。
