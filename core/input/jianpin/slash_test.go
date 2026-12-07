// SPDX-License-Identifier: GPL-3.0-only

package jianpin

import "testing"

func readyConditions() Conditions {
	return Conditions{
		Shuangpin: true, SuperJianpin: true, SuperJianpinSlash: true,
		LocalModeNone: true, HasComposition: true, CaretAtEnd: true,
		ChinesePunctuationEnabled: true, Raw: "nhao",
	}
}

func TestReadyUsesEveryEngineGate(t *testing.T) {
	base := readyConditions()
	if !base.Ready() {
		t.Fatal("default conditions are not ready")
	}
	cases := []struct {
		name string
		edit func(*Conditions)
	}{
		{"not_shuangpin", func(c *Conditions) { c.Shuangpin = false }},
		{"super_jianpin_off", func(c *Conditions) { c.SuperJianpin = false }},
		{"slash_switch_off", func(c *Conditions) { c.SuperJianpinSlash = false }},
		{"dedicated_english", func(c *Conditions) { c.DedicatedEnglish = true }},
		{"local_mode", func(c *Conditions) { c.LocalModeNone = false }},
		{"no_composition", func(c *Conditions) { c.HasComposition = false }},
		{"conversion", func(c *Conditions) { c.ConversionActive = true }},
		{"caret_edit", func(c *Conditions) { c.CaretAtEnd = false }},
		{"helpcode", func(c *Conditions) { c.HelpcodeEntryActive = true }},
		{"phrase_progress", func(c *Conditions) { c.PhraseProgressActive = true }},
		{"held_edit", func(c *Conditions) { c.CaretEditHeld = true }},
		{"glide", func(c *Conditions) { c.GlideCandidatesPresent = true }},
		{"uppercase", func(c *Conditions) { c.Raw = "nHao" }},
		{"too_short", func(c *Conditions) { c.Raw = "ni" }},
		{"english_punctuation", func(c *Conditions) { c.ChinesePunctuationEnabled = false }},
		{"punctuation_lock", func(c *Conditions) { c.PunctuationLock = 2 }},
		{"helpcode_slash", func(c *Conditions) { c.HelpcodeSlashUsed = true }},
		{"helpcode_trigger", func(c *Conditions) { c.HelpcodeTriggerSlash = true }},
		{"enumeration_comma", func(c *Conditions) { c.EnumerationCommaSlash = true }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := base
			test.edit(&got)
			if got.Ready() {
				t.Fatal("condition unexpectedly accepted")
			}
		})
	}
}

func TestLocalStateEnterRevertAndEscape(t *testing.T) {
	state := Enter("nhao")
	if state.Mode != "super_jianpin" || state.Preedit != "Jnhao" || !state.EscapeReady() {
		t.Fatalf("entered state = %+v", state)
	}
	reverted, ok := Revert(state)
	if !ok || reverted.Mode != "" || reverted.Preedit != "" {
		t.Fatalf("reverted state = %+v, ok=%v", reverted, ok)
	}
}

func TestLocalStateEscapeKeepsEditedMode(t *testing.T) {
	state := Enter("nhao")
	state.Preedit = "Jnhaox"
	if state.EscapeReady() {
		t.Fatal("edited preedit can be escaped")
	}
	if _, ok := Revert(state); ok {
		t.Fatal("edited state reverted")
	}
	state = Enter("nhao")
	state.Preedit = "nhao"
	if state.EscapeReady() {
		t.Fatal("missing J prefix can be escaped")
	}
	state = Enter("nhao")
	state.CaretAtEnd = false
	if state.EscapeReady() {
		t.Fatal("non-terminal caret can be escaped")
	}
}
