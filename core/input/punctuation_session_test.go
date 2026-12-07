// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type punctuationSessionFake struct {
	Session
	view         msimeengine.InputView
	keyCalls     int
	commandCalls int
	balanceCalls int
	modeCalls    int
	typingCalls  int
	tablesCalls  int
	commandOut   msimeengine.InputResult
}

func (f *punctuationSessionFake) View() (msimeengine.InputView, error) { return f.view, nil }

func (f *punctuationSessionFake) Focus(msimeengine.Field) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}

func (f *punctuationSessionFake) Key(msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	f.keyCalls++
	return msimeengine.InputResult{Flags: msimeengine.InputHandled}, nil
}

func (f *punctuationSessionFake) Command(msimeengine.InputCommand) (msimeengine.InputResult, error) {
	f.commandCalls++
	return f.commandOut, nil
}

func (f *punctuationSessionFake) SetMode(_ msimeengine.InputMode, value int64) (int64, error) {
	f.modeCalls++
	return value, nil
}

func (f *punctuationSessionFake) Reload([]byte) error { return nil }

func (f *punctuationSessionFake) SetTables([]byte) error {
	f.tablesCalls++
	return nil
}

func (f *punctuationSessionFake) ViewJSON() (json.RawMessage, error) {
	return json.RawMessage(`{"generation":9}`), nil
}

func (f *punctuationSessionFake) BalancePaired(string) (msimeengine.InputResult, error) {
	f.balanceCalls++
	return msimeengine.InputResult{Flags: msimeengine.InputHandled}, nil
}

func (f *punctuationSessionFake) TypingEffect(uint32) (uint32, error) {
	f.typingCalls++
	return 0, nil
}

func TestPunctuationSessionOwnsIdleQuotes(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true,"quote_style":"corner"}}`))
	first, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'})
	if err != nil {
		t.Fatal(err)
	}
	second, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'})
	if err != nil {
		t.Fatal(err)
	}
	if first.Commit != "『" || second.Commit != "』" || fake.keyCalls != 0 {
		t.Fatalf("quotes = %#v, %#v, key calls = %d", first, second, fake.keyCalls)
	}
}

func TestPunctuationSessionKeepsCapsLockModeInGo(t *testing.T) {
	fake := &punctuationSessionFake{}
	session := NewPunctuationSession(fake, nil)
	for _, value := range []int64{0, 1} {
		applied, err := session.SetMode(msimeengine.InputModeCapsLock, value)
		if err != nil {
			t.Fatal(err)
		}
		if applied != value {
			t.Fatalf("value %d applied = %d, want %d", value, applied, value)
		}
	}
	if fake.modeCalls != 0 {
		t.Fatalf("underlying mode calls = %d, want 0", fake.modeCalls)
	}
	if _, err := session.SetMode(msimeengine.InputModeCapsLock, 3); err != nil {
		t.Fatal(err)
	}
	if fake.modeCalls != 1 {
		t.Fatalf("invalid mode calls = %d, want 1", fake.modeCalls)
	}
}

func TestPunctuationSessionTypingEffectUsesGoOwner(t *testing.T) {
	fake := &punctuationSessionFake{}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"plugins":{"effect_style":"flash","combo_counter":true,"combo_tier_sound":true}}}`))
	for index := 0; index < 10; index++ {
		answer, err := session.TypingEffect(msimeengine.TypingEventOther)
		if err != nil {
			t.Fatal(err)
		}
		if index == 9 && answer&msimeengine.TypingTierUp == 0 {
			t.Fatalf("tier answer = %#x", answer)
		}
	}
	if fake.typingCalls != 0 {
		t.Fatalf("underlying typing calls = %d, want 0", fake.typingCalls)
	}
}

func TestPunctuationSessionTypingEffectReadsDocumentAndTablesOverrides(t *testing.T) {
	fake := &punctuationSessionFake{}
	session := NewPunctuationSession(fake, []byte(`{"typing_effect":{"style":2,"combo_counter":true}}`))
	answer, err := session.TypingEffect(msimeengine.TypingEventOther)
	if err != nil {
		t.Fatal(err)
	}
	if answer&msimeengine.TypingStyleMask != msimeengine.TypingStyleSparks<<msimeengine.TypingStyleShift {
		t.Fatalf("document style answer = %#x", answer)
	}
	if err := session.SetTables([]byte(`{"typing_effect":{"style":1,"combo_counter":false}}`)); err != nil {
		t.Fatal(err)
	}
	answer, err = session.TypingEffect(msimeengine.TypingEventOther)
	if err != nil {
		t.Fatal(err)
	}
	if answer&msimeengine.TypingComboMask != 0 || fake.tablesCalls != 1 {
		t.Fatalf("table answer = %#x, tables calls = %d", answer, fake.tablesCalls)
	}
}

func TestPunctuationSessionReadsStoredPreferenceEnvelope(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"doc":{"preferences":{"chinese_punctuation":true,"quote_style":"corner"}}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Commit != "『" {
		t.Fatalf("stored quote = %q, want 『", result.Commit)
	}
}

func TestPunctuationSessionOwnsIdleSimpleMarks(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: ','})
	if err != nil {
		t.Fatal(err)
	}
	if result.Commit != "，" || fake.keyCalls != 0 {
		t.Fatalf("comma = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestPunctuationSessionLeavesUnmappedIdlePunctuationToHost(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true,"enumeration_comma_slash":false}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputAllowsFallback || fake.keyCalls != 0 {
		t.Fatalf("unmapped punctuation = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestPunctuationSessionLeavesIdleASCIIKindToTheHost(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunctASCII, Codepoint: ','}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 0 {
		t.Fatalf("ASCII key calls = %d, want 0", fake.keyCalls)
	}
}

func TestPunctuationSessionKeepsComposingASCIIWithEngine(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused, EditingText: "ni"}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunctASCII, Codepoint: '.'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("composing ASCII key calls = %d, want 1", fake.keyCalls)
	}
}

func TestPunctuationSessionOwnsDedicatedEnglishFullwidthASCII(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused | msimeengine.ViewDedicatedEnglish}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"character_width":"fullwidth"}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '?'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Commit != "？" || fake.keyCalls != 0 {
		t.Fatalf("fullwidth punctuation = %#v, key calls = %d", result, fake.keyCalls)
	}
	result, err = session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunctASCII, Codepoint: '?'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Commit != "？" || fake.keyCalls != 0 {
		t.Fatalf("fullwidth ASCII punctuation = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestPunctuationSessionLeavesDedicatedEnglishLettersForCandidates(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused | msimeengine.ViewDedicatedEnglish}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"character_width":"fullwidth"}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'A'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("dedicated English letter calls = %d, want 1", fake.keyCalls)
	}
}

func TestPunctuationSessionFullwidthModeCanBeToggled(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused | msimeengine.ViewDedicatedEnglish}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"character_width":"halfwidth"}}`))
	if _, err := session.SetMode(msimeengine.InputModeWidth, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '?'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 0 {
		t.Fatalf("enabled key calls = %d, want 0", fake.keyCalls)
	}
	if _, err := session.SetMode(msimeengine.InputModeWidth, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '?'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 0 {
		t.Fatalf("disabled key calls = %d, want 0", fake.keyCalls)
	}
}

func TestPunctuationSessionHonorsChinesePunctuationModes(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup func(Session) error
	}{
		{name: "disabled", setup: func(session Session) error {
			_, err := session.SetMode(msimeengine.InputModeChinesePunct, 0)
			return err
		}},
		{name: "english lock", setup: func(session Session) error {
			_, err := session.SetMode(msimeengine.InputModePunctLock, 2)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
			session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
			if err := test.setup(session); err != nil {
				t.Fatal(err)
			}
			if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: ','}); err != nil {
				t.Fatal(err)
			}
			wantCalls := 1
			if test.name == "english lock" {
				wantCalls = 0
			}
			if fake.keyCalls != wantCalls {
				t.Fatalf("key calls = %d, want %d", fake.keyCalls, wantCalls)
			}
		})
	}
}

func TestPunctuationSessionReloadsPunctuationPreferences(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if err := session.Reload([]byte(`{"preferences":{"chinese_punctuation":false}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: ','}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("reloaded key calls = %d, want 1", fake.keyCalls)
	}
}

func TestPunctuationSessionDelegatesCompositionAndEnglishMode(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:       msimeengine.ViewFocused,
		EditingText: "ni",
	}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("composition key calls = %d, want 1", fake.keyCalls)
	}
	fake.view.EditingText = ""
	if _, err := session.SetMode(msimeengine.InputModeEnglish, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("English key calls = %d, want 1", fake.keyCalls)
	}
}

func TestPunctuationSessionReadsDedicatedEnglishFromView(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags: msimeengine.ViewFocused | msimeengine.ViewDedicatedEnglish,
	}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 0 {
		t.Fatalf("dedicated English key calls = %d, want 0", fake.keyCalls)
	}
}

func TestPunctuationSessionDelegatesSchemesWithASCIIMarks(t *testing.T) {
	for _, scheme := range []msimeengine.Scheme{msimeengine.SchemeKorean, msimeengine.SchemeVietnamese, msimeengine.SchemeTibetan} {
		fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: scheme}}
		session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
		if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'}); err != nil {
			t.Fatal(err)
		}
		if fake.keyCalls != 0 {
			t.Fatalf("scheme %d key calls = %d, want 0", scheme, fake.keyCalls)
		}
	}
}

func TestPunctuationSessionBackspaceRestoresQuoteDirection(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Command(msimeengine.InputCommandBackspace); err != nil {
		t.Fatal(err)
	}
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '"'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Commit != "“" {
		t.Fatalf("quote after backspace = %q, want opening quote", result.Commit)
	}
}

func TestPunctuationSessionOwnsIdleEditingFallback(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	for _, command := range []msimeengine.InputCommand{
		msimeengine.InputCommandBackspace,
		msimeengine.InputCommandDeleteForward,
		msimeengine.InputCommandMoveLeft,
		msimeengine.InputCommandMoveRight,
		msimeengine.InputCommandMoveHome,
		msimeengine.InputCommandMoveEnd,
		msimeengine.InputCommandNextPage,
		msimeengine.InputCommandPreviousPage,
		msimeengine.InputCommandCommitCandidate,
		msimeengine.InputCommandCommitRaw,
		msimeengine.InputCommandCommitRawWithoutLearning,
		msimeengine.InputCommandCancel,
		msimeengine.InputCommandCommitReading,
		msimeengine.InputCommandFinishComposition,
		msimeengine.InputCommandCycleKanaVariant,
		msimeengine.InputCommandOpenCandidateList,
		msimeengine.InputCommandConversionLeft,
		msimeengine.InputCommandConversionRight,
		msimeengine.InputCommandCancelAfterHostCommit,
		msimeengine.InputCommandFinishOnFocusLoss,
	} {
		result, err := session.Command(command)
		if err != nil {
			t.Fatal(err)
		}
		if result.Flags != msimeengine.InputAllowsFallback {
			t.Fatalf("command %d result = %#v", command, result)
		}
	}
	if fake.commandCalls != 0 {
		t.Fatalf("command calls = %d, want 0", fake.commandCalls)
	}
}

func TestPunctuationSessionOwnsIdlePairedBalance(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	result, err := session.BalancePaired("<")
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputAllowsFallback || fake.balanceCalls != 0 {
		t.Fatalf("balance result = %#v, calls = %d", result, fake.balanceCalls)
	}
}

func TestPunctuationSessionDelegatesInvalidPairedBalance(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.BalancePaired(">"); err != nil {
		t.Fatal(err)
	}
	if fake.balanceCalls != 1 {
		t.Fatalf("invalid balance calls = %d, want 1", fake.balanceCalls)
	}
}

func TestPunctuationSessionLeavesIdleSpaceAndEnterToHost(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	for _, press := range []uint32{msimeengine.KeyClassSpace, msimeengine.KeyClassEnter} {
		result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPress, Press: press})
		if err != nil {
			t.Fatal(err)
		}
		if result.Flags != msimeengine.InputAllowsFallback {
			t.Fatalf("press %d result = %#v", press, result)
		}
	}
	if fake.keyCalls != 0 {
		t.Fatalf("key calls = %d, want 0", fake.keyCalls)
	}
}

func TestPunctuationSessionLeavesIdleDigitsToHost(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '7'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputAllowsFallback || fake.keyCalls != 0 {
		t.Fatalf("digit result = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestPunctuationSessionLeavesDedicatedEnglishDigitsToEngine(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused | msimeengine.ViewDedicatedEnglish}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '7'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("dedicated English digit calls = %d, want 1", fake.keyCalls)
	}
}

func TestPunctuationSessionBlocksImplicitCommitWhileGlideSelectionIsRequired(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:      msimeengine.ViewFocused | msimeengine.ViewRequiresCandidateSelection,
		Generation: 7,
		Preedit:    "nihao",
	}}
	session := NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`))
	for _, event := range []msimeengine.KeyEvent{
		{Kind: msimeengine.InputKeyPunct, Codepoint: ','},
		{Kind: msimeengine.InputKeyPunctASCII, Codepoint: ','},
	} {
		result, err := session.Key(event)
		if err != nil || result.Flags != msimeengine.InputHandled || fake.keyCalls != 0 {
			t.Fatalf("blocked event = %#v, calls = %d, err = %v", result, fake.keyCalls, err)
		}
	}
	for _, command := range []msimeengine.InputCommand{
		msimeengine.InputCommandCommitRaw,
		msimeengine.InputCommandCommitRawWithoutLearning,
		msimeengine.InputCommandCommitReading,
		msimeengine.InputCommandFinishComposition,
		msimeengine.InputCommandFinishOnFocusLoss,
	} {
		result, err := session.Command(command)
		if err != nil || result.Flags != msimeengine.InputHandled || fake.commandCalls != 0 {
			t.Fatalf("blocked command %d = %#v, calls = %d, err = %v", command, result, fake.commandCalls, err)
		}
	}
}
