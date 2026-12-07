// SPDX-License-Identifier: GPL-3.0-only

// Package jianpin 保存双拼组字末尾用 / 进入超级简拼的纯状态规则。
package jianpin

import "strings"

const minimumLetters = 3

// Conditions 是触发后置超级简拼时，输入会话已经持有的状态摘要。
// 查询候选、学习和提交链由上层负责，这个类型只判断是否可以转模式。
type Conditions struct {
	Shuangpin                 bool
	SuperJianpin              bool
	SuperJianpinSlash         bool
	DedicatedEnglish          bool
	LocalModeNone             bool
	HasComposition            bool
	ConversionActive          bool
	CaretAtEnd                bool
	HelpcodeEntryActive       bool
	PhraseProgressActive      bool
	CaretEditHeld             bool
	GlideCandidatesPresent    bool
	ChinesePunctuationEnabled bool
	PunctuationLock           int
	Raw                       string
	HelpcodeSlashUsed         bool
	HelpcodeTriggerSlash      bool
	EnumerationCommaSlash     bool
}

// Ready 判断当前组字是否接受尾部 `/` 转换。
func (c Conditions) Ready() bool {
	if !c.Shuangpin || !c.SuperJianpin || !c.SuperJianpinSlash || c.DedicatedEnglish || !c.LocalModeNone || !c.HasComposition || c.ConversionActive || !c.CaretAtEnd || c.HelpcodeEntryActive || c.PhraseProgressActive || c.CaretEditHeld || c.GlideCandidatesPresent {
		return false
	}
	if len(c.Raw) < minimumLetters || !lowerASCII(c.Raw) {
		return false
	}
	if !c.ChinesePunctuationEnabled || c.PunctuationLock == 2 {
		return false
	}
	return !c.HelpcodeSlashUsed && !c.HelpcodeTriggerSlash && !c.EnumerationCommaSlash
}

func lowerASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < 'a' || value[i] > 'z' {
			return false
		}
	}
	return true
}

// LocalState 是超级简拼本地模式的最小快照。
type LocalState struct {
	Mode       string
	Preedit    string
	Origin     string
	CaretAtEnd bool
}

// EscapeReady 判断退格或第二个 `/` 是否可以撤销一次尾部转换。
func (s LocalState) EscapeReady() bool {
	return s.Mode == "super_jianpin" && s.Origin != "" && strings.HasPrefix(s.Preedit, "J") && strings.TrimPrefix(s.Preedit, "J") == s.Origin && s.CaretAtEnd
}

// Enter 生成一次尾部转换后的本地模式状态。
func Enter(origin string) LocalState {
	return LocalState{Mode: "super_jianpin", Preedit: "J" + origin, Origin: origin, CaretAtEnd: true}
}

// Revert 恢复尾部转换前的原文。origin 不匹配时不修改状态。
func Revert(state LocalState) (LocalState, bool) {
	if !state.EscapeReady() {
		return state, false
	}
	return LocalState{CaretAtEnd: true}, true
}
