// SPDX-License-Identifier: GPL-3.0-only

// Package glide 保存混合滑行提交门禁的无状态规则。
package glide

import msimeengine "msime/engine-go"

// ActionKind 是输入派发动作的种类。
type ActionKind uint8

const (
	ActionFinish ActionKind = iota
	ActionFinishOnFocusLoss
	ActionPunctuation
	ActionPunctuationASCII
	ActionCommand
)

// Action 是滑行提交门禁所需的动作摘要。其它动作字段不应复制进这个包。
type Action struct {
	Kind    ActionKind
	Command msimeengine.InputCommand
}

// IsImplicitCommit 判断动作是否会隐式确认混合滑行候选。
func IsImplicitCommit(action Action) bool {
	switch action.Kind {
	case ActionFinish, ActionFinishOnFocusLoss, ActionPunctuation, ActionPunctuationASCII:
		return true
	case ActionCommand:
		switch action.Command {
		case msimeengine.InputCommandCommitRaw, msimeengine.InputCommandCommitRawWithoutLearning, msimeengine.InputCommandCommitReading:
			return true
		default:
			return false
		}
	default:
		return false
	}
}
