// SPDX-License-Identifier: GPL-3.0-only

// Package typingeffect 保存输入连击和打字特效的无状态规则。
package typingeffect

import (
	"time"

	msimeengine "msime/engine-go"
)

const (
	comboIdleReset = 3 * time.Second
	answerCount    = uint32(0xFFFF)
)

var comboMilestones = [...]uint32{10, 25, 50, 100}

// Settings 是一次打字特效计算所需的设置快照。
type Settings struct {
	Style        uint32
	ComboCounter bool
	TierSound    bool
}

// Combo 是一个会话内连续按键的状态。
type Combo struct {
	count uint32
	last  time.Time
	tier  uint8
}

// Count 返回当前连击数。
func (c Combo) Count() uint32 { return c.count }

// Tier 返回当前已达到的连击等级数。
func (c Combo) Tier() uint8 { return c.tier }

// Advance 处理一次打字特效事件并返回宿主绘制所需的答案位。
func Advance(settings Settings, combo *Combo, event uint32, now time.Time) uint32 {
	if combo == nil {
		return 0
	}
	code := event & 0xFF
	if code > msimeengine.TypingEventDelete {
		return 0
	}
	if settings.Style == msimeengine.TypingStyleOff && !settings.ComboCounter {
		*combo = Combo{}
		return 0
	}
	if !combo.last.IsZero() && now.Sub(combo.last) >= comboIdleReset {
		*combo = Combo{}
	}
	reached := false
	if !settings.ComboCounter || code == msimeengine.TypingEventBackspace || code == msimeengine.TypingEventDelete {
		*combo = Combo{}
	} else if code != msimeengine.TypingEventCommit && event&msimeengine.TypingEventRepeat == 0 {
		if combo.count != ^uint32(0) {
			combo.count++
		}
		combo.last = now
		tier := uint8(0)
		for _, milestone := range comboMilestones {
			if combo.count >= milestone {
				tier++
			}
		}
		reached = tier > combo.tier
		combo.tier = tier
	}
	answer := min(combo.count, answerCount) | settings.Style<<msimeengine.TypingStyleShift
	if reached {
		answer |= msimeengine.TypingTierUp
		if settings.TierSound && event&msimeengine.TypingEventQuiet == 0 {
			answer |= msimeengine.TypingTierSoundDue
		}
	}
	return answer
}

func min(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}
