// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import "fmt"

// Open 支持的最低 ABI；后加的函数按各自 group 的次版本单独检测，保留旧库可用的函数。
const (
	ABIMajor = 1
	ABIMinor = 1
)

// Status is the int32 status every msime_engine_* function returns (MSIME_ENGINE_OK and friends). A Status is also an error, so errors.Is(err, StatusStale) matches an *Error carrying that status.
type Status int32

const (
	StatusOK              Status = 0
	StatusInvalidArgument Status = 1
	StatusFailed          Status = 2
	StatusStorage         Status = 3
	StatusUnsupported     Status = 4
	StatusStale           Status = 5
	StatusBusy            Status = 6
	StatusPanic           Status = 7
	StatusNull            Status = 8
)

func (s Status) String() string {
	switch s {
	case StatusOK:
		return "ok"
	case StatusInvalidArgument:
		return "invalid argument"
	case StatusFailed:
		return "failed"
	case StatusStorage:
		return "storage"
	case StatusUnsupported:
		return "unsupported"
	case StatusStale:
		return "stale"
	case StatusBusy:
		return "busy"
	case StatusPanic:
		return "panic"
	case StatusNull:
		return "null"
	case StatusWrongThread:
		return "wrong thread"
	}
	return fmt.Sprintf("status %d", int32(s))
}

func (s Status) Error() string { return s.String() }

// Scheme is MSIME_ENGINE_SCHEME_*.
type Scheme uint32

const (
	SchemeQuanpin    Scheme = 0
	SchemeShuangpin  Scheme = 1
	SchemeWubi       Scheme = 2
	SchemeJapanese   Scheme = 3
	SchemeKorean     Scheme = 4
	SchemeCantonese  Scheme = 5
	SchemeZhuyin     Scheme = 6
	SchemeVietnamese Scheme = 7
	SchemeTibetan    Scheme = 8
	SchemeStroke     Scheme = 9
)

// SchemeSet is the scheme bit set of msime_engine_prepare_runtime_for and msime_engine_reset_learning_for: bit n is the scheme numbered n.
type SchemeSet uint32

// Schemes builds the bit set naming the given schemes.
func Schemes(schemes ...Scheme) SchemeSet {
	var set SchemeSet
	for _, scheme := range schemes {
		set |= 1 << scheme
	}
	return set
}

// Command is MSIME_ENGINE_COMMAND_*.
type Command uint32

const (
	CommandBackspace       Command = 0
	CommandCommitCandidate Command = 1
	CommandCommitRaw       Command = 2
	CommandCancel          Command = 3
	CommandMoveLeft        Command = 4
	CommandMoveRight       Command = 5
	CommandMoveHome        Command = 6
	CommandMoveEnd         Command = 7
	CommandDeleteForward   Command = 8
	// Japanese only.
	CommandCycleKanaVariant Command = 9
	// Japanese only.
	CommandCommitReading            Command = 10
	CommandOpenCandidateList        Command = 11
	CommandConversionLeft           Command = 12
	CommandConversionRight          Command = 13
	CommandCommitRawWithoutLearning Command = 14
)

// Source is MSIME_ENGINE_SOURCE_*, the origin of a candidate row. 10 was never published.
type Source uint32

const (
	SourceDatabase          Source = 0
	SourceUserDatabase      Source = 1
	SourceCloudSuggestion   Source = 2
	SourceAISuggestion      Source = 3
	SourceEnglishDictionary Source = 4
	SourceQuickPhrase       Source = 5
	SourceEmoji             Source = 6
	SourceKaomoji           Source = 7
	SourceGenerated         Source = 8
	SourceFallback          Source = 9
	SourceNeuralKeyboard    Source = 11
	SourceAIPending         Source = 12
	SourceMixedJapanese     Source = 13
	SourcePlugin            Source = 14
	SourceCloudPending      Source = 15
	SourceContact           Source = 16
	SourceCollocation       Source = 17
	SourceMultilingual      Source = 18
)

// LocalMode is MSIME_ENGINE_LOCAL_MODE_*.
type LocalMode uint32

const (
	LocalModeNone              LocalMode = 0
	LocalModeUnicode           LocalMode = 1
	LocalModeDateTime          LocalMode = 2
	LocalModeQuickPhrase       LocalMode = 3
	LocalModeEmoji             LocalMode = 4
	LocalModeKaomoji           LocalMode = 5
	LocalModeSuperJianpin      LocalMode = 6
	LocalModeTemporaryEnglish  LocalMode = 7
	LocalModeTemporaryJapanese LocalMode = 8
	LocalModeExpression        LocalMode = 9
	LocalModeCommand           LocalMode = 10
	LocalModeMention           LocalMode = 11
	LocalModeURL               LocalMode = 12
	LocalModeChaizi            LocalMode = 13
	LocalModeSymbol            LocalMode = 14
)

// KeyFlags is the flags argument of msime_engine_key_char.
type KeyFlags uint32

// KeyShiftOnly marks a letter typed with Shift alone held (the entry to local modes).
const KeyShiftOnly KeyFlags = 1 << 0

// StateFlags is msime_engine_state::flags.
type StateFlags uint32

const (
	StatePrediction        StateFlags = 1 << 0
	StateDedicatedEnglish  StateFlags = 1 << 1
	StateCandidateListOpen StateFlags = 1 << 2
	StateTakesSeparator    StateFlags = 1 << 3
)

// CandidateFlags is msime_engine_candidate::flags.
type CandidateFlags uint32

const (
	CandidateFuzzy      CandidateFlags = 1 << 0
	CandidateAnswersKey CandidateFlags = 1 << 1
	CandidateSentence   CandidateFlags = 1 << 2
)

// Edge is the edge argument of msime_engine_select_edge.
type Edge uint32

const (
	EdgeFirstHan Edge = 0
	EdgeLastHan  Edge = 1
)

// FlushFlags is the flags argument of msime_engine_flush_learning.
type FlushFlags uint32

// FlushStopThread also stops the background writer thread and waits for it; use it before the process exits.
const FlushStopThread FlushFlags = 1 << 0

// UserDictFlags is the flags argument of msime_engine_user_dict_list.
type UserDictFlags uint32

// UserDictIncludeLearned also lists the learned weights of bundled multi-character words.
const UserDictIncludeLearned UserDictFlags = 1 << 0

// ModelKind is the kind argument of msime_engine_preload_model.
type ModelKind uint32

// ModelJapanese is msime-japanese.dat.
const ModelJapanese ModelKind = 1

// CaretEnd (or any negative value) passed to Session.SetCaret moves the caret to the end.
const CaretEnd int64 = -1

// Option is MSIME_ENGINE_OPTION_*, the option number of Session.SetInt and Session.SetString.
type Option uint32

const (
	// Integer, 0 or 1.
	OptionChinesePunct Option = 1
	// Integer, 0 or 1.
	OptionPairedPunct Option = 2
	// Integer: 0 follow the mode, 1 force Chinese, 2 force ASCII.
	OptionPunctLock Option = 3
	// Integer, 0 or 1.
	OptionDedicatedEnglish Option = 4
	// Integer, 0 or 1.
	OptionHelpcodeEnabled Option = 5
	// String: helpcode table name such as wubi86.
	OptionHelpcodeSchema Option = 6
	// Integer, 0 or 1.
	OptionPersonalContext Option = 7
	// Integer, 0 or 1.
	OptionPredictionAllowed Option = 8
	// Integer, 1 to 255.
	OptionFirstPageRows Option = 9
	// String: committed text before the caret (only the last 64 characters are used).
	OptionRescoringContext Option = 10
	// Integer, a FrequencyMode value.
	OptionFrequencyMode Option = 11
	// Integer, 1 to 10.
	OptionFrequencyTriggerCount Option = 12
	// Integer, 1 to 10.
	OptionFrequencyLinearStep Option = 13
	// Integer, 0 or 1.
	OptionWubiMixedPinyin Option = 14
)

// FrequencyMode is MSIME_ENGINE_FREQUENCY_*, the value of OptionFrequencyMode.
type FrequencyMode uint32

const (
	FrequencyDisabled FrequencyMode = 0
	FrequencyPin      FrequencyMode = 1
	FrequencyHalve    FrequencyMode = 2
	FrequencyLinear   FrequencyMode = 3
	FrequencyPromote  FrequencyMode = 4
)
