// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"strings"

	"msime/core/input/jianpin"
	msimeengine "msime/engine-go"
)

// NewJianpinSession 在引擎会话外接入后置超级简拼的 Go 门禁和状态快照。
// 候选查询、学习、提交链和实际模式切换仍由底层会话执行。
func NewJianpinSession(session Session, hostJSON []byte) Session {
	return &jianpinSession{Session: session, preferences: parseJianpinPreferences(hostJSON)}
}

type jianpinSession struct {
	Session
	preferences          jianpinPreferences
	state                jianpin.LocalState
	tracking             bool
	uppercasePassthrough bool
}

type jianpinPreferences struct {
	superJianpin        bool
	superJianpinSlash   bool
	chinesePunct        bool
	punctuationLock     int
	directHelpcode      bool
	directHelpcodeSlash bool
	triggerSlash        bool
	enumerationSlash    bool
	shiftEntry          bool
}

func (s *jianpinSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	s.preferences = parseJianpinPreferences(document)
	s.syncState()
	return nil
}

func (s *jianpinSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, err
	}
	if result, handled := s.trySuperJianpinEntry(event, view); handled {
		return result, nil
	}

	if isJianpinSlash(event) {
		if s.tracking && s.jianpinSlashEscapeReady(view) {
			result, err := s.Session.Key(event)
			if err == nil {
				s.syncState()
			}
			return result, err
		}
		if view.LocalMode != msimeengine.LocalModeNone || view.EditingText == "" || view.PhrasePrefix != "" || view.Conversion != "" || s.slashOwnedByOtherFeature() || !strings.Contains(view.SpellingSymbols, "/") {
			return s.Session.Key(event)
		}
		// Go 先于底层会话判断 `/`。门禁关闭时保留底层会话对其它 slash 语义的所有权。
		if !s.jianpinSlashReady(view) {
			return jianpinFallback(view), nil
		}
		s.tracking = true
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.syncState()
	}
	return result, err
}

func (s *jianpinSession) trySuperJianpinEntry(event msimeengine.KeyEvent, view msimeengine.InputView) (msimeengine.InputResult, bool) {
	if event.Kind != msimeengine.InputKeyChar || event.Press&msimeengine.PressRepeat != 0 {
		if event.Codepoint < 'A' || event.Codepoint > 'Z' {
			s.uppercasePassthrough = false
		}
		return msimeengine.InputResult{}, false
	}
	if event.Modifiers != msimeengine.InputKeyShift || event.Codepoint < 'A' || event.Codepoint > 'Z' {
		s.uppercasePassthrough = false
		return msimeengine.InputResult{}, false
	}
	if s.uppercasePassthrough {
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	if event.Codepoint != 'J' || !s.preferences.superJianpin || !s.preferences.shiftEntry {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	if view.LocalMode != msimeengine.LocalModeNone || view.Preedit != "" || view.EditingText != "" || view.Conversion != "" || view.Flags&msimeengine.ViewDedicatedEnglish != 0 || (view.Scheme != msimeengine.SchemeQuanpin && view.Scheme != msimeengine.SchemeShuangpin) {
		return msimeengine.InputResult{}, false
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.uppercasePassthrough = false
	}
	return result, true
}

func (s *jianpinSession) SetMode(mode msimeengine.InputMode, value int64) (int64, error) {
	applied, err := s.Session.SetMode(mode, value)
	if err != nil {
		return applied, err
	}
	switch mode {
	case msimeengine.InputModeChinesePunct:
		s.preferences.chinesePunct = applied != 0
	case msimeengine.InputModePunctLock:
		if applied >= 0 && applied <= 2 {
			s.preferences.punctuationLock = int(applied)
		}
	}
	return applied, nil
}

func (s *jianpinSession) Command(command msimeengine.InputCommand) (msimeengine.InputResult, error) {
	result, err := s.Session.Command(command)
	if err == nil {
		s.syncState()
	}
	return result, err
}

func (s *jianpinSession) View() (msimeengine.InputView, error) {
	view, err := s.Session.View()
	if err == nil {
		s.syncStateFromView(view)
	}
	return view, err
}

func (s *jianpinSession) jianpinSlashReady(view msimeengine.InputView) bool {
	if !strings.Contains(view.SpellingSymbols, "/") {
		return false
	}
	return jianpin.Conditions{
		Shuangpin:                 view.Scheme == msimeengine.SchemeShuangpin,
		SuperJianpin:              s.preferences.superJianpin,
		SuperJianpinSlash:         s.preferences.superJianpinSlash,
		DedicatedEnglish:          view.Flags&msimeengine.ViewDedicatedEnglish != 0,
		LocalModeNone:             view.LocalMode == 0,
		HasComposition:            view.EditingText != "" || view.Preedit != "" || view.PhrasePrefix != "",
		ConversionActive:          view.Conversion != "",
		CaretAtEnd:                view.CaretByte == uint32(len(view.EditingText)),
		HelpcodeEntryActive:       view.GridHelpcodeDisplay != "",
		PhraseProgressActive:      view.PhrasePrefix != "",
		CaretEditHeld:             view.Flags&msimeengine.ViewCaretEditSuffix != 0 || view.CaretEditPrefix != "",
		GlideCandidatesPresent:    view.Flags&msimeengine.ViewRequiresCandidateSelection != 0,
		ChinesePunctuationEnabled: s.preferences.chinesePunct,
		PunctuationLock:           s.preferences.punctuationLock,
		Raw:                       view.EditingText,
		HelpcodeSlashUsed:         s.preferences.directHelpcode && s.preferences.directHelpcodeSlash,
		HelpcodeTriggerSlash:      s.preferences.triggerSlash,
		EnumerationCommaSlash:     s.preferences.enumerationSlash,
	}.Ready()
}

func (s *jianpinSession) jianpinSlashEscapeReady(view msimeengine.InputView) bool {
	return view.LocalMode == msimeengine.LocalModeSuperJianpin &&
		strings.HasPrefix(view.EditingText, "J") &&
		view.CaretByte >= uint32(len(view.EditingText)) &&
		strings.Contains(view.SpellingSymbols, "/")
}

func (s *jianpinSession) slashOwnedByOtherFeature() bool {
	return (s.preferences.directHelpcode && s.preferences.directHelpcodeSlash) || s.preferences.triggerSlash || s.preferences.enumerationSlash
}

func (s *jianpinSession) syncState() {
	view, err := s.Session.View()
	if err == nil {
		s.syncStateFromView(view)
	}
}

func (s *jianpinSession) syncStateFromView(view msimeengine.InputView) {
	if !s.tracking || view.LocalMode != msimeengine.LocalModeSuperJianpin || !strings.HasPrefix(view.EditingText, "J") {
		s.tracking = false
		s.state = jianpin.LocalState{}
		return
	}
	origin := strings.TrimPrefix(view.EditingText, "J")
	if s.state.Origin != origin {
		s.state = jianpin.Enter(origin)
	}
	s.state.CaretAtEnd = view.CaretByte >= uint32(len(view.EditingText))
	s.state.Preedit = view.Preedit
}

func isJianpinSlash(event msimeengine.KeyEvent) bool {
	return (event.Kind == msimeengine.InputKeyChar || event.Kind == msimeengine.InputKeyPunct || event.Kind == msimeengine.InputKeyPunctASCII) && event.Codepoint == '/' && event.Modifiers == 0 && event.Press&msimeengine.PressRepeat == 0
}

func jianpinFallback(view msimeengine.InputView) msimeengine.InputResult {
	return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback, Generation: view.Generation, Caret: view.PreeditCaret, Preedit: view.Preedit}
}

func parseJianpinPreferences(document []byte) jianpinPreferences {
	p := jianpinPreferences{superJianpin: true, superJianpinSlash: true, chinesePunct: true, shiftEntry: true}
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return p
	}
	preferences := envelope.Preferences
	if raw, ok := preferences["doc"]; ok {
		var nested struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		}
		if json.Unmarshal(raw, &nested) == nil && nested.Preferences != nil {
			preferences = nested.Preferences
		}
	}
	readBool := func(key string, fallback bool) bool {
		var value bool
		if raw, ok := preferences[key]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
		return fallback
	}
	readString := func(key string) string {
		var value string
		if raw, ok := preferences[key]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
		return ""
	}
	var modes map[string]json.RawMessage
	if raw, ok := preferences["local_modes"]; ok {
		if json.Unmarshal(raw, &modes) == nil {
			if value, ok := modes["super_jianpin"]; ok {
				_ = json.Unmarshal(value, &p.superJianpin)
			}
			if value, ok := modes["super_jianpin_slash"]; ok {
				_ = json.Unmarshal(value, &p.superJianpinSlash)
			}
			if value, ok := modes["shift_letter_entry"]; ok {
				_ = json.Unmarshal(value, &p.shiftEntry)
			}
		}
	}
	var helpcode struct {
		Enabled    bool   `json:"enabled"`
		TriggerKey string `json:"trigger_key"`
		Modes      struct {
			DirectHelpcode      bool `json:"direct_helpcode"`
			DirectHelpcodeSlash bool `json:"direct_helpcode_slash"`
		} `json:"modes"`
	}
	helpcode.Enabled = true
	if raw, ok := preferences["shuangpin_helpcode"]; ok && json.Unmarshal(raw, &helpcode) == nil {
		p.directHelpcode = helpcode.Enabled && helpcode.Modes.DirectHelpcode
		p.directHelpcodeSlash = helpcode.Modes.DirectHelpcodeSlash
		p.triggerSlash = helpcode.TriggerKey == "/"
	}
	p.chinesePunct = readBool("chinese_punctuation", p.chinesePunct)
	switch readString("punctuation_lock") {
	case "chinese":
		p.punctuationLock = 1
	case "english":
		p.punctuationLock = 2
	}
	p.enumerationSlash = readBool("enumeration_comma_slash", false)
	return p
}

var _ Session = (*jianpinSession)(nil)
