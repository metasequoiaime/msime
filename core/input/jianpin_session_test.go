// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type jianpinSessionFake struct {
	*fakeSession
	view msimeengine.InputView
}

func (s *jianpinSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }

type jianpinTransitionFake struct {
	*jianpinSessionFake
	nextView msimeengine.InputView
}

func (s *jianpinTransitionFake) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	s.keys = append(s.keys, event)
	s.view = s.nextView
	return msimeengine.InputResult{Flags: msimeengine.InputHandled}, nil
}

func TestJianpinSessionLetsReadySlashReachNativeTransition(t *testing.T) {
	base := &jianpinSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Scheme: msimeengine.SchemeShuangpin, EditingText: "nuu", Preedit: "nuu", CaretByte: 3, SpellingSymbols: "/",
		},
	}
	session := NewJianpinSession(base, nil)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("delegated keys = %#v", base.keys)
	}
}

func TestJianpinSessionRecordsSlashTransitionState(t *testing.T) {
	base := &jianpinTransitionFake{
		jianpinSessionFake: &jianpinSessionFake{
			fakeSession: &fakeSession{},
			view: msimeengine.InputView{
				Scheme: msimeengine.SchemeShuangpin, EditingText: "nuu", Preedit: "nuu", CaretByte: 3, SpellingSymbols: "/",
			},
		},
		nextView: msimeengine.InputView{
			Scheme: msimeengine.SchemeShuangpin, LocalMode: msimeengine.LocalModeSuperJianpin,
			EditingText: "Jnuu", Preedit: "Jnuu", CaretByte: 4, SpellingSymbols: "/",
		},
	}
	owner := NewJianpinSession(base, nil).(*jianpinSession)
	if _, err := owner.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'}); err != nil {
		t.Fatal(err)
	}
	if owner.state.Origin != "nuu" || !owner.state.EscapeReady() {
		t.Fatalf("slash state = %+v", owner.state)
	}
}

func TestJianpinSessionDelegatesWhenSlashSwitchIsOff(t *testing.T) {
	base := &jianpinSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation: 4, Scheme: msimeengine.SchemeShuangpin, EditingText: "nuu", Preedit: "nuu", CaretByte: 3, SpellingSymbols: "/",
		},
	}
	document := []byte(`{"preferences":{"local_modes":{"super_jianpin":true,"super_jianpin_slash":false}}}`)
	result, err := NewJianpinSession(base, document).Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("fallback result = %#v, keys = %#v", result, base.keys)
	}
}

func TestJianpinSessionYieldsToSlashOwner(t *testing.T) {
	base := &jianpinSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Scheme: msimeengine.SchemeShuangpin, EditingText: "nuu", Preedit: "nuu", CaretByte: 3, SpellingSymbols: "/",
		},
	}
	document := []byte(`{"preferences":{"shuangpin_helpcode":{"enabled":true,"modes":{"direct_helpcode":true,"direct_helpcode_slash":true}}}}`)
	if _, err := NewJianpinSession(base, document).Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("conflicting slash delegated = %#v", base.keys)
	}
}

func TestJianpinSessionKeepsNativeEscapePath(t *testing.T) {
	base := &jianpinSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Scheme: msimeengine.SchemeShuangpin, LocalMode: msimeengine.LocalModeSuperJianpin,
			EditingText: "Jnuu", Preedit: "Jnuu", CaretByte: 4, SpellingSymbols: "/",
		},
	}
	if _, err := NewJianpinSession(base, nil).Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '/'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("escape was not delegated = %#v", base.keys)
	}
}

func TestJianpinSessionIgnoresOtherKeys(t *testing.T) {
	base := &jianpinSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Scheme: msimeengine.SchemeShuangpin}}
	session := NewJianpinSession(base, json.RawMessage(`{}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'n'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("other key delegated = %#v", base.keys)
	}
}

func TestJianpinSessionDelegatesEnabledShiftEntry(t *testing.T) {
	base := &jianpinSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeShuangpin}}
	session := NewJianpinSession(base, []byte(`{"preferences":{"local_modes":{"super_jianpin":true,"shift_letter_entry":true}}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'J', Modifiers: msimeengine.InputKeyShift}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("entry calls = %d", len(base.keys))
	}
}

func TestJianpinSessionBlocksDisabledShiftEntry(t *testing.T) {
	base := &jianpinSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeShuangpin}}
	session := NewJianpinSession(base, []byte(`{"preferences":{"local_modes":{"super_jianpin":false,"shift_letter_entry":true}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'J', Modifiers: msimeengine.InputKeyShift})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %d, err = %v", result, len(base.keys), err)
	}
}
