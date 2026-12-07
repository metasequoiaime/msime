// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"time"

	"msime/core/input/glide"
	"msime/core/input/punctuation"
	"msime/core/input/typingeffect"
	msimeengine "msime/engine-go"
)

// punctuationSession 接管不依赖词库的中文标点状态。
// 组字中、非中文方案和中文模式的显式 ASCII 标点仍交给底层会话。
type punctuationSession struct {
	Session
	policy                   *punctuation.Policy
	chinesePunctuation       bool
	punctuationLock          string
	capsLockASCIIPunctuation bool
	fullwidth                bool
	dedicatedEnglish         bool
	effectSettings           typingeffect.Settings
	effectCombo              typingeffect.Combo
	lastQuote                bool
}

type punctuationHostOptions struct {
	Preferences map[string]json.RawMessage `json:"preferences"`
}

type punctuationPreferences struct {
	marks                    punctuation.Marks
	paired                   bool
	chinese                  bool
	lock                     string
	capsLockASCIIPunctuation bool
	fullwidth                bool
	effect                   typingeffect.Settings
}

type typingEffectDocument struct {
	Style        uint32 `json:"style"`
	ComboCounter bool   `json:"combo_counter"`
	TierSound    bool   `json:"tier_sound"`
}

// NewPunctuationSession 在已有引擎会话外包一层 Go 标点 owner。
func NewPunctuationSession(session Session, hostJSON []byte) Session {
	preferences := parsePunctuationPreferences(hostJSON)
	policy := punctuation.New()
	policy.SetMarks(preferences.marks)
	policy.SetPairedEnabled(preferences.paired)
	effect := parseTypingEffectDocument(hostJSON, preferences.effect)
	return &punctuationSession{
		Session:                  session,
		policy:                   policy,
		chinesePunctuation:       preferences.chinese,
		punctuationLock:          preferences.lock,
		capsLockASCIIPunctuation: preferences.capsLockASCIIPunctuation,
		fullwidth:                preferences.fullwidth,
		effectSettings:           effect,
	}
}

func parsePunctuationPreferences(hostJSON []byte) punctuationPreferences {
	options := punctuationHostOptions{}
	_ = json.Unmarshal(hostJSON, &options)
	preferences := options.Preferences
	if document, ok := preferences["doc"]; ok {
		var stored struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		}
		if json.Unmarshal(document, &stored) == nil && stored.Preferences != nil {
			preferences = stored.Preferences
		}
	}
	readBool := func(key string, fallback bool) bool {
		value, ok := preferences[key]
		if !ok {
			return fallback
		}
		var parsed bool
		if json.Unmarshal(value, &parsed) != nil {
			return fallback
		}
		return parsed
	}
	readString := func(key, fallback string) string {
		value, ok := preferences[key]
		if !ok {
			return fallback
		}
		var parsed string
		if json.Unmarshal(value, &parsed) != nil {
			return fallback
		}
		return parsed
	}
	marks := punctuation.DefaultMarks()
	if readString("quote_style", "curly") == "corner" {
		marks.Quotes = punctuation.QuoteCorner
	} else if readString("quote_style", "curly") == "corner_when_traditional" &&
		readBool("traditional_chinese_output", false) {
		marks.Quotes = punctuation.QuoteCorner
	}
	if readString("bracket_style", "solid") == "hollow" {
		marks.Brackets = punctuation.BracketHollow
	}
	marks.EnumerationCommaBackslash = readBool("enumeration_comma_backslash", true)
	marks.EnumerationCommaSlash = readBool("enumeration_comma_slash", false)
	if !marks.EnumerationCommaBackslash && !marks.EnumerationCommaSlash {
		marks.EnumerationCommaBackslash = true
	}
	return punctuationPreferences{
		marks:                    marks,
		paired:                   readBool("paired_punctuation", true),
		chinese:                  readBool("chinese_punctuation", true),
		lock:                     readString("punctuation_lock", "follow"),
		capsLockASCIIPunctuation: readBool("caps_lock_ascii_punctuation", false),
		fullwidth:                readString("character_width", "halfwidth") == "fullwidth",
		effect:                   parseTypingEffectSettings(preferences),
	}
}

func parseTypingEffectSettings(preferences map[string]json.RawMessage) typingeffect.Settings {
	var plugins struct {
		EffectStyle    string `json:"effect_style"`
		ComboCounter   bool   `json:"combo_counter"`
		ComboTierSound bool   `json:"combo_tier_sound"`
	}
	if raw, ok := preferences["plugins"]; ok {
		_ = json.Unmarshal(raw, &plugins)
	}
	style := uint32(msimeengine.TypingStyleOff)
	switch plugins.EffectStyle {
	case "flash":
		style = msimeengine.TypingStyleFlash
	case "sparks":
		style = msimeengine.TypingStyleSparks
	case "power_mode":
		style = msimeengine.TypingStylePowerMode
	}
	return typingeffect.Settings{Style: style, ComboCounter: plugins.ComboCounter, TierSound: plugins.ComboTierSound}
}

func parseTypingEffectDocument(document []byte, fallback typingeffect.Settings) typingeffect.Settings {
	var envelope struct {
		TypingEffect *typingEffectDocument `json:"typing_effect"`
	}
	if json.Unmarshal(document, &envelope) != nil || envelope.TypingEffect == nil {
		return fallback
	}
	return typingeffect.Settings{
		Style:        envelope.TypingEffect.Style,
		ComboCounter: envelope.TypingEffect.ComboCounter,
		TierSound:    envelope.TypingEffect.TierSound,
	}
}

func (s *punctuationSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document == nil {
		return nil
	}
	preferences := parsePunctuationPreferences(document)
	s.policy.SetMarks(preferences.marks)
	s.policy.SetPairedEnabled(preferences.paired)
	s.chinesePunctuation = preferences.chinese
	s.punctuationLock = preferences.lock
	s.capsLockASCIIPunctuation = preferences.capsLockASCIIPunctuation
	s.fullwidth = preferences.fullwidth
	s.effectSettings = parseTypingEffectDocument(document, preferences.effect)
	return nil
}

func (s *punctuationSession) SetTables(document []byte) error {
	if err := s.Session.SetTables(document); err != nil {
		return err
	}
	s.effectSettings = parseTypingEffectDocument(document, s.effectSettings)
	return nil
}

func (s *punctuationSession) TypingEffect(event uint32) (uint32, error) {
	return typingeffect.Advance(s.effectSettings, &s.effectCombo, event, time.Now()), nil
}

func (s *punctuationSession) SetMode(mode msimeengine.InputMode, value int64) (int64, error) {
	if mode == msimeengine.InputModeCapsLock {
		if value == 0 || value == 1 {
			return value, nil
		}
		return s.Session.SetMode(mode, value)
	}
	applied, err := s.Session.SetMode(mode, value)
	if err != nil {
		return applied, err
	}
	switch mode {
	case msimeengine.InputModeChinesePunct:
		s.chinesePunctuation = applied != 0
	case msimeengine.InputModePunctLock:
		s.punctuationLock = []string{"follow", "chinese", "english"}[punctuationLockIndex(applied)]
	case msimeengine.InputModeEnglish:
		s.dedicatedEnglish = applied != 0
	case msimeengine.InputModeWidth:
		s.fullwidth = applied != 0
	}
	return applied, nil
}

func punctuationLockIndex(value int64) int {
	if value < 0 || value > 2 {
		return 0
	}
	return int(value)
}

func (s *punctuationSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if _, ok := implicitCommitKey(event); ok {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if view.Flags&msimeengine.ViewRequiresCandidateSelection != 0 {
			return glideBlockedResult(view), nil
		}
	}
	if event.Kind == msimeengine.InputKeyChar && event.Modifiers == 0 &&
		event.Press&msimeengine.PressRepeat == 0 && event.Codepoint >= '0' && event.Codepoint <= '9' {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if punctuationIdleView(view) && view.Flags&msimeengine.ViewDedicatedEnglish == 0 {
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	if event.Kind == msimeengine.InputKeyPress && event.Modifiers == 0 &&
		event.Press&msimeengine.PressRepeat == 0 &&
		(event.Press&msimeengine.PressClassMask == msimeengine.KeyClassSpace ||
			event.Press&msimeengine.PressClassMask == msimeengine.KeyClassEnter) {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if punctuationIdleView(view) {
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	if s.fullwidth && event.Modifiers == 0 &&
		(event.Kind == msimeengine.InputKeyPunct || event.Kind == msimeengine.InputKeyPunctASCII) {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if view.Flags&msimeengine.ViewDedicatedEnglish != 0 && punctuationIdleView(view) {
			if output, ok := fullwidthASCII(event.Codepoint); ok {
				return msimeengine.InputResult{
					Flags:        msimeengine.InputHandled | msimeengine.InputHasCommit,
					Generation:   view.Generation,
					Caret:        view.PreeditCaret,
					Commit:       output,
					Preedit:      view.Preedit,
					CommitSource: msimeengine.CommitSourceRaw,
				}, nil
			}
		}
	}
	if event.Kind == msimeengine.InputKeyPunctASCII && event.Modifiers == 0 &&
		event.Press&msimeengine.PressRepeat == 0 {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if punctuationIdleView(view) {
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	if event.Kind == msimeengine.InputKeyPunct && event.Modifiers == 0 &&
		event.Press&msimeengine.PressRepeat == 0 {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if punctuationIdleView(view) && (view.Flags&msimeengine.ViewDedicatedEnglish != 0 ||
			!punctuationScheme(view.Scheme) || s.dedicatedEnglish || s.punctuationLock == "english" ||
			(event.CapsLock && s.capsLockASCIIPunctuation)) {
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	if s.punctuationKeyCanBeOwned(event) {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if s.punctuationSessionIdle(view) {
			if output, ok := s.policy.Translate(byte(event.Codepoint)); ok {
				s.lastQuote = event.Codepoint == '"' || event.Codepoint == '\''
				return msimeengine.InputResult{
					Flags:        msimeengine.InputHandled | msimeengine.InputHasCommit,
					Generation:   view.Generation,
					Caret:        view.PreeditCaret,
					Commit:       output,
					Preedit:      view.Preedit,
					CommitSource: msimeengine.CommitSourceRaw,
				}, nil
			}
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	s.policy.ClearQuoteUndo()
	s.lastQuote = false
	return s.Session.Key(event)
}

func (s *punctuationSession) Command(command msimeengine.InputCommand) (msimeengine.InputResult, error) {
	action := glide.Action{Kind: glide.ActionCommand, Command: command}
	if command == msimeengine.InputCommandFinishComposition {
		action = glide.Action{Kind: glide.ActionFinish}
	} else if command == msimeengine.InputCommandFinishOnFocusLoss {
		action = glide.Action{Kind: glide.ActionFinishOnFocusLoss}
	}
	if glide.IsImplicitCommit(action) {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if view.Flags&msimeengine.ViewRequiresCandidateSelection != 0 {
			return glideBlockedResult(view), nil
		}
	}
	if idleFallbackCommand(command) {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if punctuationIdleView(view) {
			if command == msimeengine.InputCommandBackspace && s.lastQuote {
				s.policy.UndoLastQuote()
			}
			s.lastQuote = false
			return msimeengine.InputResult{
				Flags:      msimeengine.InputAllowsFallback,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	result, err := s.Session.Command(command)
	if err != nil {
		return result, err
	}
	if command == msimeengine.InputCommandBackspace && s.lastQuote && result.Flags&msimeengine.InputHandled == 0 {
		s.policy.UndoLastQuote()
	}
	s.lastQuote = false
	if command != msimeengine.InputCommandBackspace {
		s.policy.ClearQuoteUndo()
	}
	return result, nil
}

func implicitCommitKey(event msimeengine.KeyEvent) (glide.Action, bool) {
	switch event.Kind {
	case msimeengine.InputKeyPunct:
		return glide.Action{Kind: glide.ActionPunctuation}, event.Codepoint <= 0x7f
	case msimeengine.InputKeyPunctASCII:
		return glide.Action{Kind: glide.ActionPunctuationASCII}, event.Codepoint <= 0x7f
	default:
		return glide.Action{}, false
	}
}

func glideBlockedResult(view msimeengine.InputView) msimeengine.InputResult {
	return msimeengine.InputResult{
		Flags:      msimeengine.InputHandled,
		Generation: view.Generation,
		Caret:      view.PreeditCaret,
		Preedit:    view.Preedit,
	}
}

func idleFallbackCommand(command msimeengine.InputCommand) bool {
	switch command {
	case msimeengine.InputCommandBackspace, msimeengine.InputCommandDeleteForward,
		msimeengine.InputCommandMoveLeft, msimeengine.InputCommandMoveRight,
		msimeengine.InputCommandMoveHome, msimeengine.InputCommandMoveEnd,
		msimeengine.InputCommandNextPage, msimeengine.InputCommandPreviousPage,
		msimeengine.InputCommandCommitCandidate, msimeengine.InputCommandCommitRaw,
		msimeengine.InputCommandCommitRawWithoutLearning, msimeengine.InputCommandCancel,
		msimeengine.InputCommandCommitReading, msimeengine.InputCommandFinishComposition,
		msimeengine.InputCommandCycleKanaVariant, msimeengine.InputCommandOpenCandidateList,
		msimeengine.InputCommandConversionLeft, msimeengine.InputCommandConversionRight,
		msimeengine.InputCommandCancelAfterHostCommit, msimeengine.InputCommandFinishOnFocusLoss:
		return true
	default:
		return false
	}
}

func (s *punctuationSession) BalancePaired(opening string) (msimeengine.InputResult, error) {
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, err
	}
	if punctuationIdleView(view) && opening == "<" {
		s.policy.BalanceAfterAutoClose('<')
		return msimeengine.InputResult{
			Flags:      msimeengine.InputAllowsFallback,
			Generation: view.Generation,
			Caret:      view.PreeditCaret,
			Preedit:    view.Preedit,
		}, nil
	}
	result, err := s.Session.BalancePaired(opening)
	if err == nil && opening == "<" {
		s.policy.BalanceAfterAutoClose('<')
	}
	return result, err
}

func (s *punctuationSession) punctuationKeyCanBeOwned(event msimeengine.KeyEvent) bool {
	if event.Kind != msimeengine.InputKeyPunct || event.Modifiers != 0 ||
		event.Press&msimeengine.PressRepeat != 0 || event.Codepoint > 0x7f ||
		!s.chinesePunctuation || s.punctuationLock == "english" || s.dedicatedEnglish {
		return false
	}
	if event.CapsLock && s.capsLockASCIIPunctuation {
		return false
	}
	switch event.Codepoint {
	case ',', '.', '?', '!', ';', ':', '(', ')', '[', ']', '\\', '`', '$', '^', '_', '{', '}',
		'"', '\'', '<', '>', '/':
		return true
	default:
		return false
	}
}

func (s *punctuationSession) punctuationSessionIdle(view msimeengine.InputView) bool {
	return punctuationIdleView(view) &&
		view.Flags&msimeengine.ViewDedicatedEnglish == 0 &&
		punctuationScheme(view.Scheme)
}

func punctuationIdleView(view msimeengine.InputView) bool {
	return view.Flags&msimeengine.ViewFocused != 0 &&
		view.EditingText == "" && view.Preedit == "" && view.CandidateCount == 0 &&
		view.LocalMode == 0
}

func fullwidthASCII(value rune) (string, bool) {
	if value == ' ' {
		return "\u3000", true
	}
	if value < 0x21 || value > 0x7e {
		return "", false
	}
	return string(rune(value) + 0xfee0), true
}

func punctuationScheme(scheme msimeengine.Scheme) bool {
	switch scheme {
	case msimeengine.SchemeQuanpin, msimeengine.SchemeShuangpin, msimeengine.SchemeWubi,
		msimeengine.SchemeJapanese, msimeengine.SchemeCantonese, msimeengine.SchemeZhuyin,
		msimeengine.SchemeStroke:
		return true
	default:
		return false
	}
}
