// SPDX-License-Identifier: MPL-2.0

package msimeengine

// StatusWrongThread 表示输入句柄被创建线程以外的线程调用，编号与 ABI 1.2 正式头一致。
const StatusWrongThread Status = 9

type InputKeyKind uint32

const (
	InputKeyChar InputKeyKind = iota
	InputKeyPunct
	InputKeyPunctASCII
	InputKeyPress
	InputKeyTouch
)
const (
	InputKeyShift     uint32 = 1 << 0
	KeyClassOther     uint32 = 0
	KeyClassSpace     uint32 = 1
	KeyClassEnter     uint32 = 2
	KeyClassBackspace uint32 = 3
	PressClassMask    uint32 = 127
	PressPointer      uint32 = 128
	PressRepeat       uint32 = 256
	PressPassthrough  uint32 = 1024
)

// InputCommand 是宿主层命令编号，与 v1 的 Command 不同。
type InputCommand uint32

const (
	InputCommandBackspace InputCommand = iota
	InputCommandCommitCandidate
	InputCommandCommitRaw
	InputCommandCancel
	InputCommandMoveLeft
	InputCommandMoveRight
	InputCommandMoveHome
	InputCommandMoveEnd
	InputCommandDeleteForward
	InputCommandFinishComposition
	InputCommandCycleKanaVariant
	InputCommandCommitReading
	InputCommandBackspaceSegment
	InputCommandMoveLeftSegment
	InputCommandMoveRightSegment
	InputCommandCommitRawWithoutLearning
	InputCommandOpenCandidateList
	InputCommandConversionLeft
	InputCommandConversionRight
	InputCommandCancelAfterHostCommit
	InputCommandFinishOnFocusLoss
)
const (
	InputCommandNextPage InputCommand = 100 + iota
	InputCommandPreviousPage
	InputCommandNextCandidate
	InputCommandPreviousCandidate
	InputCommandFirstCandidate
	InputCommandLastCandidate
	InputCommandFirstCandidateOrHome
)

type InputSelectOp uint32

const (
	InputSelect InputSelectOp = iota
	InputSelectAny
	InputSelectPin
	InputSelectRemove
	InputSelectFixPosition
	InputSelectClearPosition
)

type InputMode uint32

const (
	InputModeChinesePunct InputMode = 1 + iota
	InputModePairedPunct
	InputModePunctLock
	InputModeEnglish
	InputModeWidth
	InputModeMultilingual
	InputModeNineKey
	InputModeKeyGrid
	InputModeCapsLock
	InputModePageSize
	InputModePrivateSession
	InputModeLifecycle
)

type KeyGrid uint32

const (
	KeyGridNone KeyGrid = iota
	KeyGridNineKey
	KeyGridFourteenKey
	KeyGridNineKeyShuangpin
	KeyGridEighteenKey
	KeyGridEighteenKeyShuangpin
)
const (
	LifecycleFeedback          uint32 = 1
	LifecycleCommitObserveOnly uint32 = 4
	LifecycleHostHoldsPieces   uint32 = 8
)

type FieldTraits uint32

const (
	TraitSecure FieldTraits = 1 << iota
	TraitPrivate
	TraitNoSpellcheck
	TraitFullscreen
	TraitVoiceActive
	TraitHostEnglish
	TraitElevated
	TraitKnown FieldTraits = 1 << 31
)

type FocusOp uint32

const (
	FocusIn FocusOp = iota
	FocusOut
	FocusActivate
	FocusDeactivate
	FocusTraits
)

type InputFlags uint32

const (
	InputHandled InputFlags = 1 << iota
	InputAllowsFallback
	InputViewChanged
	InputHasCommit
	InputHasCursorSuffix
	InputCountsAsTyping
	InputCommitScriptConversion
	InputHasDiagnostic
)
const (
	SoundCueNone uint32 = iota
	SoundCueKey
	SoundCueCommit
)
const (
	CommitSourceSelection uint32 = iota
	CommitSourceRaw
	CommitSourceHeldFlush
	CommitSourceSchemeText
	CommitSourceFocusLoss
)

type InputViewFlags uint32

const (
	ViewPrediction InputViewFlags = 1 << iota
	ViewRequiresCandidateSelection
	ViewChineseText
	ViewScriptConversion
	ViewNineKey
	ViewGridComposing
	ViewDedicatedEnglish
	ViewFocused
	ViewCandidateListOpen
	ViewCaretEditSuffix
	ViewFullwidth
	ViewMicrosoftShuangpin
	ViewAnsweredByPinyinFallback
	ViewGridHelpcodeAvailable
	ViewNineKeySingleCharacter
)

type InputCandidateFlags uint32

const (
	InputCandidateHighlighted InputCandidateFlags = 1 << iota
	InputCandidateCorrected
	InputCandidateConfidentCorrection
	InputCandidateTranslationReserved
)
const NoRow uint32 = ^uint32(0)

const (
	TypingEventOther uint32 = iota
	TypingEventSpace
	TypingEventEnter
	TypingEventBackspace
	TypingEventCommit
	TypingEventDelete
)
const (
	TypingEventRepeat  uint32 = 256
	TypingEventQuiet   uint32 = 512
	TypingComboMask    uint32 = 65535
	TypingTierUp       uint32 = 1 << 16
	TypingStyleMask    uint32 = 7 << 17
	TypingStyleShift   uint32 = 17
	TypingTierSoundDue uint32 = 1 << 20
)
const (
	TypingStyleOff uint32 = iota
	TypingStyleFlash
	TypingStyleSparks
	TypingStylePowerMode
)

type GridKeyOp uint32

const (
	GridKey GridKeyOp = iota
	GridHelpcodeBegin
	GridHelpcodeExact
	GridHelpcodeClear
	GridHelpcodeGroup
)

type NineKeyOp uint32

const (
	NineKeyChooseSpelling NineKeyOp = iota
	NineKeySetFilter
)
