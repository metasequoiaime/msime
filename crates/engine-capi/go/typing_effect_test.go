// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"testing"
	"time"
)

func TestDecodeTypingEffectPreservesObjectDefaults(t *testing.T) {
	settings, present, ok := decodeTypingEffect([]byte(`{"typing_effect":{"style":2,"combo_counter":true,"tier_sound":true}}`))
	if !ok || !present || settings.style != 2 || !settings.comboCounter || !settings.tierSound {
		t.Fatalf("settings=%+v present=%v ok=%v", settings, present, ok)
	}
	settings, present, ok = decodeTypingEffect([]byte(`{"typing_effect":{}}`))
	if !ok || !present || settings != (typingEffectSettings{}) {
		t.Fatalf("empty settings=%+v present=%v ok=%v", settings, present, ok)
	}
	if _, _, ok := decodeTypingEffect([]byte(`{"typing_effect":{"style":1,"unknown":true}}`)); ok {
		t.Fatal("unknown typing effect field accepted")
	}
	if _, _, ok := decodeTypingEffect([]byte(`{"typing_effect":null}`)); ok {
		t.Fatal("null typing effect accepted")
	}
}

func TestAdvanceTypingEffectMatchesABIAnswerBits(t *testing.T) {
	settings := typingEffectSettings{style: TypingStyleSparks, comboCounter: true, tierSound: true}
	start := time.Unix(10, 0)
	var combo typingEffectCombo
	for index := uint32(1); index <= 10; index++ {
		answer := advanceTypingEffect(settings, &combo, TypingEventOther, start.Add(time.Duration(index)*time.Millisecond))
		if answer&TypingComboMask != index {
			t.Fatalf("count=%d want=%d", answer&TypingComboMask, index)
		}
		if index == 10 && answer&TypingTierSoundDue == 0 {
			t.Fatal("tier sound not due")
		}
	}
	if answer := advanceTypingEffect(settings, &combo, TypingEventDelete, start.Add(time.Second)); answer&TypingComboMask != 0 {
		t.Fatalf("delete answer=%#x", answer)
	}
}

func TestInputSessionUsesGoTypingEffectOnItsOwner(t *testing.T) {
	session := &InputSession{
		lib:          &Library{},
		functions:    &inputFunctions{},
		worker:       newWorker(),
		typingEffect: typingEffectSettings{style: TypingStyleSparks, comboCounter: true},
	}
	defer closeWorker(t, session.worker)
	for index := uint32(1); index <= 10; index++ {
		answer, err := session.TypingEffect(TypingEventOther)
		if err != nil {
			t.Fatal(err)
		}
		if answer&TypingComboMask != index {
			t.Fatalf("count=%d want=%d", answer&TypingComboMask, index)
		}
	}
}

func TestInputSessionPressFeedbackUsesGoOwner(t *testing.T) {
	session := &InputSession{
		lib:            &Library{},
		functions:      &inputFunctions{key: func(uintptr, *cKeyEvent, *cInputResult) int32 { return int32(StatusOK) }},
		worker:         newWorker(),
		lifecycleFlags: LifecycleFeedback,
		typingEffect:   typingEffectSettings{style: TypingStyleSparks, comboCounter: true},
	}
	defer closeWorker(t, session.worker)
	for index := uint32(1); index <= 3; index++ {
		result, err := session.Key(KeyEvent{Kind: InputKeyPress, Press: KeyClassOther})
		if err != nil {
			t.Fatal(err)
		}
		if result.TypingEffect&TypingComboMask != index {
			t.Fatalf("press count=%d want=%d", result.TypingEffect&TypingComboMask, index)
		}
		if result.SoundCue != SoundCueKey {
			t.Fatalf("press sound cue=%#x", result.SoundCue)
		}
	}
	result, err := session.Key(KeyEvent{Kind: InputKeyPress, Press: PressPointer | KeyClassOther})
	if err != nil {
		t.Fatal(err)
	}
	if result.TypingEffect != 0 {
		t.Fatalf("pointer feedback=%#x", result.TypingEffect)
	}
	if result.SoundCue != SoundCueNone {
		t.Fatalf("pointer sound cue=%#x", result.SoundCue)
	}

	session.traits = TraitFullscreen
	result, err = session.Key(KeyEvent{Kind: InputKeyPress, Press: KeyClassSpace})
	if err != nil {
		t.Fatal(err)
	}
	if result.SoundCue != SoundCueNone {
		t.Fatalf("fullscreen sound cue=%#x", result.SoundCue)
	}
}

func TestInputSessionCommitFeedbackUsesGoOwnerWhenItIsUnambiguous(t *testing.T) {
	session := &InputSession{
		lib: &Library{},
		functions: &inputFunctions{command: func(_ uintptr, _ uint32, result *cInputResult) int32 {
			result.status = uint32(InputHasCommit | InputCountsAsTyping)
			result.commitSource = CommitSourceSelection
			return int32(StatusOK)
		}},
		worker:         newWorker(),
		lifecycleFlags: LifecycleFeedback,
		typingEffect:   typingEffectSettings{style: TypingStyleFlash, comboCounter: true},
		typingCombo:    typingEffectCombo{count: 1, tier: 0},
	}
	defer closeWorker(t, session.worker)
	result, err := session.Command(InputCommandCommitCandidate)
	if err != nil {
		t.Fatal(err)
	}
	if result.TypingEffect&TypingComboMask != 1 || result.TypingEffect&TypingStyleMask == 0 {
		t.Fatalf("commit feedback=%#x", result.TypingEffect)
	}
	if result.SoundCue != SoundCueCommit {
		t.Fatalf("commit sound cue=%#x", result.SoundCue)
	}

	session.typingCombo = typingEffectCombo{count: 1}
	session.functions.command = func(_ uintptr, _ uint32, result *cInputResult) int32 {
		result.status = uint32(InputHasCommit)
		result.commitSource = CommitSourceSelection
		result.soundCue = SoundCueKey
		return int32(StatusOK)
	}
	result, err = session.Command(InputCommandCommitCandidate)
	if err != nil {
		t.Fatal(err)
	}
	if result.TypingEffect&TypingComboMask != 1 || result.TypingEffect&TypingStyleMask == 0 {
		t.Fatalf("generated commit feedback=%#x", result.TypingEffect)
	}
	if result.SoundCue != SoundCueCommit {
		t.Fatalf("generated commit sound cue=%#x", result.SoundCue)
	}

	session.lifecycleFlags |= LifecycleHostHoldsPieces
	result, err = session.Command(InputCommandCommitCandidate)
	if err != nil {
		t.Fatal(err)
	}
	if result.TypingEffect != 0 {
		t.Fatalf("held-piece feedback=%#x", result.TypingEffect)
	}
}
