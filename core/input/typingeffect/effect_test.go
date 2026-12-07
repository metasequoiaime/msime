// SPDX-License-Identifier: GPL-3.0-only

package typingeffect

import (
	"testing"
	"time"

	msimeengine "msime/engine-go"
)

func TestAdvanceCountsKeysAndResets(t *testing.T) {
	settings := Settings{Style: msimeengine.TypingStyleSparks, ComboCounter: true}
	start := time.Unix(100, 0)
	var combo Combo
	for index := uint32(1); index <= 4; index++ {
		answer := Advance(settings, &combo, msimeengine.TypingEventOther, start.Add(time.Duration(index)*100*time.Millisecond))
		if got := answer & msimeengine.TypingComboMask; got != index {
			t.Fatalf("count = %d, want %d", got, index)
		}
	}
	if got := Advance(settings, &combo, msimeengine.TypingEventCommit, start.Add(500*time.Millisecond)) & msimeengine.TypingComboMask; got != 4 {
		t.Fatalf("commit count = %d", got)
	}
	if got := Advance(settings, &combo, msimeengine.TypingEventRepeat, start.Add(600*time.Millisecond)) & msimeengine.TypingComboMask; got != 4 {
		t.Fatalf("repeat count = %d", got)
	}
	if got := Advance(settings, &combo, msimeengine.TypingEventBackspace, start.Add(700*time.Millisecond)) & msimeengine.TypingComboMask; got != 0 {
		t.Fatalf("backspace count = %d", got)
	}
	if got := Advance(settings, &combo, msimeengine.TypingEventOther, start.Add(800*time.Millisecond)) & msimeengine.TypingComboMask; got != 1 {
		t.Fatalf("after reset count = %d", got)
	}
	if got := Advance(settings, &combo, msimeengine.TypingEventOther, start.Add(4*time.Second)) & msimeengine.TypingComboMask; got != 1 {
		t.Fatalf("after idle count = %d", got)
	}
}

func TestAdvanceMilestonesSoundAndSaturation(t *testing.T) {
	settings := Settings{Style: msimeengine.TypingStyleFlash, ComboCounter: true, TierSound: true}
	start := time.Unix(200, 0)
	var combo Combo
	var ups []uint32
	for index := uint32(1); index <= 100; index++ {
		answer := Advance(settings, &combo, msimeengine.TypingEventOther, start.Add(time.Duration(index)*time.Millisecond))
		if answer&msimeengine.TypingTierUp != 0 {
			ups = append(ups, index)
		}
		if index == 10 && answer&msimeengine.TypingTierSoundDue == 0 {
			t.Fatal("tier sound was not due")
		}
	}
	if len(ups) != 4 || ups[0] != 10 || ups[1] != 25 || ups[2] != 50 || ups[3] != 100 {
		t.Fatalf("tier ups = %v", ups)
	}
	combo = Combo{count: 70000, last: start, tier: 4}
	if got := Advance(settings, &combo, msimeengine.TypingEventOther, start); got&msimeengine.TypingComboMask != msimeengine.TypingComboMask {
		t.Fatalf("saturated count = %d", got&msimeengine.TypingComboMask)
	}
	combo = Combo{count: ^uint32(0), last: start, tier: 4}
	Advance(settings, &combo, msimeengine.TypingEventOther, start)
	if combo.count != ^uint32(0) {
		t.Fatalf("counter wrapped to %d", combo.count)
	}
	muted := Combo{}
	answer := uint32(0)
	for index := 1; index <= 10; index++ {
		answer = Advance(settings, &muted, msimeengine.TypingEventOther|msimeengine.TypingEventQuiet, start.Add(time.Duration(index)*time.Millisecond))
	}
	if answer&msimeengine.TypingTierUp == 0 || answer&msimeengine.TypingTierSoundDue != 0 {
		t.Fatalf("quiet milestone answer = %#x", answer)
	}
}

func TestAdvanceDisabledAndUnknownEvents(t *testing.T) {
	combo := Combo{count: 9, tier: 1}
	if got := Advance(Settings{}, &combo, msimeengine.TypingEventOther, time.Unix(1, 0)); got != 0 || combo != (Combo{}) {
		t.Fatalf("disabled answer=%d combo=%+v", got, combo)
	}
	combo = Combo{count: 9, tier: 1}
	if got := Advance(Settings{Style: msimeengine.TypingStyleFlash}, &combo, 6, time.Unix(1, 0)); got != 0 {
		t.Fatalf("unknown answer=%d", got)
	}
}
