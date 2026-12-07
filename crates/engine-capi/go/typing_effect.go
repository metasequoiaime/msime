// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"time"
)

const comboIdleReset = 3 * time.Second

var comboMilestones = [...]uint32{10, 25, 50, 100}

type typingEffectSettings struct {
	style        uint32
	comboCounter bool
	tierSound    bool
}

type typingEffectCombo struct {
	count uint32
	last  time.Time
	tier  uint8
}

func decodeTypingEffect(document []byte) (settings typingEffectSettings, present, ok bool) {
	var object map[string]json.RawMessage
	if json.Unmarshal(document, &object) != nil {
		return typingEffectSettings{}, false, false
	}
	raw, present := object["typing_effect"]
	if !present {
		return typingEffectSettings{}, false, true
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return typingEffectSettings{}, true, false
	}
	var value struct {
		Style        uint32 `json:"style"`
		ComboCounter bool   `json:"combo_counter"`
		TierSound    bool   `json:"tier_sound"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil {
		return typingEffectSettings{}, true, false
	}
	return typingEffectSettings{style: value.Style, comboCounter: value.ComboCounter, tierSound: value.ComboCounter && value.TierSound}, true, true
}

func advanceTypingEffect(settings typingEffectSettings, combo *typingEffectCombo, event uint32, now time.Time) uint32 {
	code := event & 0xff
	if code > TypingEventDelete {
		return 0
	}
	if settings.style == TypingStyleOff && !settings.comboCounter {
		*combo = typingEffectCombo{}
		return 0
	}
	if !combo.last.IsZero() && now.Sub(combo.last) >= comboIdleReset {
		*combo = typingEffectCombo{}
	}
	reached := false
	if !settings.comboCounter || code == TypingEventBackspace || code == TypingEventDelete {
		*combo = typingEffectCombo{}
	} else if code != TypingEventCommit && event&TypingEventRepeat == 0 {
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
	answer := combo.count
	if answer > TypingComboMask {
		answer = TypingComboMask
	}
	answer |= settings.style << TypingStyleShift
	if reached {
		answer |= TypingTierUp
		if settings.tierSound && event&TypingEventQuiet == 0 {
			answer |= TypingTierSoundDue
		}
	}
	return answer
}

func advanceFeedbackKey(settings typingEffectSettings, combo *typingEffectCombo, lifecycleFlags uint32, traits FieldTraits, press uint32) uint32 {
	if lifecycleFlags&LifecycleFeedback == 0 || press&PressPointer != 0 || traits&TraitSecure != 0 {
		return 0
	}
	class := press & PressClassMask
	if class >= 4 {
		return 0
	}
	event := class
	if press&PressRepeat != 0 {
		event |= TypingEventRepeat
	}
	if traits&TraitFullscreen != 0 {
		event |= TypingEventQuiet
	}
	return advanceTypingEffect(settings, combo, event, time.Now())
}

func feedbackKeySoundCue(lifecycleFlags uint32, traits FieldTraits, press uint32) uint32 {
	if lifecycleFlags&LifecycleFeedback == 0 || press&PressPointer != 0 || traits&TraitSecure != 0 || traits&TraitFullscreen != 0 {
		return SoundCueNone
	}
	class := press & PressClassMask
	if class >= 4 {
		return SoundCueNone
	}
	return SoundCueKey | class<<8
}
