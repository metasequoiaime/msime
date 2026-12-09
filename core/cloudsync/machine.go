package cloudsync

// SectionMachine 是云同步单个分类的无副作用状态机。驱动执行 Step
// 指定的网络或本机动作，再把结果作为 Event 传回。状态机不读写文件、不联网，
// 因此设置、常用语和词库可以共用同一套状态转移。

type OutcomeKind string

const (
	OutcomeSynced      OutcomeKind = "synced"
	OutcomeUnchanged   OutcomeKind = "unchanged"
	OutcomeSkipped     OutcomeKind = "skipped"
	OutcomeFailed      OutcomeKind = "failed"
	OutcomeNeedsChoice OutcomeKind = "needs_choice"
)

type SectionOutcome struct {
	Outcome OutcomeKind
	Reason  string
}

func newOutcome(outcome OutcomeKind, reason string) SectionOutcome {
	return SectionOutcome{Outcome: outcome, Reason: reason}
}

type HTTPFailure struct {
	Status            *uint16
	Code              *string
	RetryAfterSeconds *uint64
}

type EventKind uint8

const (
	eventFetched EventKind = iota + 1
	eventLocalRead
	eventWritten
	eventHTTPFailed
	eventLocalFailed
	eventEmptySnapshot
)

type Event struct {
	Kind     EventKind
	Probe    CloudProbe
	Local    LocalProbe
	Revision int64
	Failure  *HTTPFailure
	Reason   string
}

func Fetched(probe CloudProbe) *Event { return &Event{Kind: eventFetched, Probe: probe} }

func LocalRead(local LocalProbe) *Event { return &Event{Kind: eventLocalRead, Local: local} }

func Written(revision int64) *Event { return &Event{Kind: eventWritten, Revision: revision} }

func HTTPFailed(failure HTTPFailure) *Event {
	return &Event{Kind: eventHTTPFailed, Failure: &failure}
}

func LocalFailed(reason string) *Event {
	return &Event{Kind: eventLocalFailed, Reason: reason}
}

func EmptySnapshot() *Event { return &Event{Kind: eventEmptySnapshot} }

type WriteTarget string

const (
	WriteCloud          WriteTarget = "cloud"
	WriteSaved          WriteTarget = "saved"
	WriteMergeIntoLocal WriteTarget = "merge_into_local"
)

type SectionCommit struct {
	Cursor          int64
	ClearDirty      bool
	MarkDirty       bool
	ResetCleared    bool
	ClearActivation bool
	Mode            Mode
}

type StepKind uint8

const (
	StepFetch StepKind = iota + 1
	StepReadLocal
	StepNeedsChoice
	StepPut
	StepWriteLocal
	StepCommit
	StepDone
)

type Step struct {
	Kind         StepKind
	Mode         Mode
	ChoiceReason ChoiceReason
	WriteTarget  WriteTarget
	Commit       SectionCommit
	Outcome      SectionOutcome
}

type machinePhase uint8

const (
	phaseStart machinePhase = iota
	phaseFetching
	phaseReading
	phasePutting
	phaseRefetching
	phaseWriting
	phaseCommitting
	phaseFinished
)

type SectionMachine struct {
	input          SectionInput
	phase          machinePhase
	probe          *CloudProbe
	local          *LocalProbe
	mode           Mode
	awaitingChoice bool
	retries        uint32
	failure        *HTTPFailure
	outcome        *SectionOutcome
}

func NewSectionMachine(input SectionInput) *SectionMachine {
	return &SectionMachine{input: input, phase: phaseStart, mode: ModeNone}
}

func (m *SectionMachine) Section() Section { return m.input.Section }

func (m *SectionMachine) Mode() Mode { return m.mode }

func (m *SectionMachine) Probe() (CloudProbe, bool) {
	if m.probe == nil {
		return CloudProbe{}, false
	}
	return *m.probe, true
}

func (m *SectionMachine) AwaitingChoice() bool { return m.awaitingChoice }

func (m *SectionMachine) Failure() (HTTPFailure, bool) {
	if m.failure == nil {
		return HTTPFailure{}, false
	}
	return *m.failure, true
}

func (m *SectionMachine) Outcome() (SectionOutcome, bool) {
	if m.outcome == nil {
		return SectionOutcome{}, false
	}
	return *m.outcome, true
}

func (m *SectionMachine) done(outcome OutcomeKind, reason string) Step {
	value := newOutcome(outcome, reason)
	m.phase = phaseFinished
	m.outcome = &value
	return Step{Kind: StepDone, Outcome: value}
}

func (m *SectionMachine) failed(failure HTTPFailure) Step {
	reason := "network"
	if failure.Code != nil {
		reason = *failure.Code
	} else if failure.Status != nil {
		reason = "http"
	}
	m.failure = &failure
	return m.done(OutcomeFailed, reason)
}

func (m *SectionMachine) dictionary() bool { return m.input.Section == SectionDictionary }

func (m *SectionMachine) clearedNow(cloud CloudProbe) bool {
	if m.dictionary() {
		return m.input.Cursor != nil && CloudChanged(m.input.Cursor, cloud.Revision) && cloud.ResetAndEmpty
	}
	return CloudCleared(m.input.BasePresent, m.input.Cursor, cloud.Revision, !cloud.HasData)
}

func (m *SectionMachine) ask(reason ChoiceReason) Step {
	value := newOutcome(OutcomeNeedsChoice, string(reason))
	m.phase = phaseFinished
	m.outcome = &value
	return Step{Kind: StepNeedsChoice, ChoiceReason: reason}
}

func (m *SectionMachine) decide(cloud CloudProbe, local LocalProbe) (Mode, ChoiceReason, bool) {
	changed := CloudChanged(m.input.Cursor, cloud.Revision)
	m.awaitingChoice = m.input.Cleared || m.clearedNow(cloud)
	if m.input.Cursor != nil && !m.awaitingChoice {
		if m.dictionary() && local.Activation == SnapshotLost {
			if local.HasData {
				return ModeMerge, "", true
			}
			return ModeDownload, "", true
		}
		return Incremental(changed, m.input.Dirty || local.ContentDirty), "", true
	}
	reason := ChoiceFirstRun
	if m.awaitingChoice {
		reason = ChoiceCloudCleared
	}
	if !cloud.HasData && !m.awaitingChoice {
		if local.HasData {
			return ModeUpload, "", true
		}
		return ModeNone, "", true
	}
	if m.input.Choice == nil {
		return ModeNone, reason, false
	}
	choice := *m.input.Choice
	if choice == ChoiceUseCloud && UseCloudProtected(cloud.Revision, cloud.HasData, local.HasData) {
		choice = ChoiceMerge
	}
	mode, _ := FirstRun(true, &choice)
	if m.dictionary() {
		mode, _ = DictionaryFirstRun(true, local.HasData, &choice)
	}
	return mode, "", true
}

func (m *SectionMachine) commit(cursor int64) Step {
	m.phase = phaseCommitting
	waiting := m.local != nil && m.local.Activation == SnapshotWaiting
	return Step{Kind: StepCommit, Commit: SectionCommit{
		Cursor:          cursor,
		ClearDirty:      !(m.dictionary() && (m.mode == ModeDownload || m.mode == ModeMerge)),
		MarkDirty:       m.dictionary() && m.mode == ModeMerge,
		ResetCleared:    m.awaitingChoice,
		ClearActivation: m.dictionary() && m.mode != ModeDownload && !waiting,
		Mode:            m.mode,
	}}
}

func (m *SectionMachine) act(local LocalProbe) Step {
	revision := int64(0)
	if m.probe != nil {
		revision = m.probe.Revision
	}
	switch {
	case m.mode == ModeNone:
		return m.commit(revision)
	case m.dictionary() && local.Activation == SnapshotWaiting:
		return m.done(OutcomeSkipped, "dictionary_pending")
	case m.mode == ModeDownload:
		m.phase = phaseWriting
		return Step{Kind: StepWriteLocal, WriteTarget: WriteCloud}
	case m.mode == ModeMerge && m.dictionary():
		m.phase = phaseWriting
		return Step{Kind: StepWriteLocal, WriteTarget: WriteMergeIntoLocal}
	case m.mode == ModeUpload && m.dictionary() && local.UploadBlocked:
		return m.done(OutcomeSkipped, "dictionary_pending")
	default:
		m.phase = phasePutting
		return Step{Kind: StepPut, Mode: m.mode}
	}
}

// Next 返回驱动应执行的下一步。首次调用和每次 Commit 之后传 nil，
// 其余调用传入上一步的结果。
func (m *SectionMachine) Next(event *Event) Step {
	switch {
	case m.phase == phaseStart && event == nil:
		m.phase = phaseFetching
		return Step{Kind: StepFetch}
	case m.phase == phaseFetching && event != nil && event.Kind == eventFetched:
		probe := event.Probe
		m.probe = &probe
		m.phase = phaseReading
		return Step{Kind: StepReadLocal}
	case (m.phase == phaseFetching || m.phase == phaseRefetching || m.phase == phasePutting) && event != nil && event.Kind == eventHTTPFailed && !(m.phase == phasePutting && m.conflictRetry(event.Failure)):
		failure := HTTPFailure{}
		if event.Failure != nil {
			failure = *event.Failure
		}
		return m.failed(failure)
	case m.phase == phasePutting && event != nil && event.Kind == eventHTTPFailed:
		m.retries++
		m.mode = ModeMerge
		m.phase = phaseRefetching
		return Step{Kind: StepFetch}
	case m.phase == phaseReading && event != nil && event.Kind == eventLocalRead:
		local := event.Local
		m.local = &local
		if m.probe == nil {
			return m.done(OutcomeFailed, "unexpected_event")
		}
		mode, reason, complete := m.decide(*m.probe, local)
		if !complete {
			return m.ask(reason)
		}
		m.mode = mode
		return m.act(local)
	case m.phase == phaseRefetching && event != nil && event.Kind == eventFetched:
		probe := event.Probe
		m.probe = &probe
		if !m.awaitingChoice && m.clearedNow(probe) {
			m.awaitingChoice = true
			return m.ask(ChoiceCloudCleared)
		}
		if m.dictionary() {
			m.phase = phaseWriting
			return Step{Kind: StepWriteLocal, WriteTarget: WriteMergeIntoLocal}
		}
		m.phase = phasePutting
		return Step{Kind: StepPut, Mode: ModeMerge}
	case m.phase == phasePutting && event != nil && event.Kind == eventWritten:
		if m.dictionary() {
			return m.commit(event.Revision)
		}
		m.phase = phaseWriting
		if m.probe != nil {
			probe := *m.probe
			probe.Revision = event.Revision
			m.probe = &probe
		}
		return Step{Kind: StepWriteLocal, WriteTarget: WriteSaved}
	case m.phase == phaseWriting && event != nil && event.Kind == eventWritten:
		return m.commit(event.Revision)
	case m.phase == phaseWriting && event != nil && event.Kind == eventEmptySnapshot && m.dictionary() && m.mode == ModeDownload && m.local != nil && m.local.HasData:
		m.mode = ModeMerge
		return Step{Kind: StepWriteLocal, WriteTarget: WriteMergeIntoLocal}
	case event != nil && event.Kind == eventLocalFailed && m.phase != phaseFinished:
		return m.done(OutcomeFailed, event.Reason)
	case m.phase == phaseCommitting && event == nil:
		if m.mode == ModeNone {
			return m.done(OutcomeUnchanged, "")
		}
		return m.done(OutcomeSynced, "")
	case m.phase == phaseFinished:
		if m.outcome == nil {
			return m.done(OutcomeFailed, "")
		}
		return Step{Kind: StepDone, Outcome: *m.outcome}
	default:
		return m.done(OutcomeFailed, "unexpected_event")
	}
}

func (m *SectionMachine) conflictRetry(failure *HTTPFailure) bool {
	if failure == nil || m.retries >= MaxConflictRetries {
		return false
	}
	return IsConflict(failure.Status, failure.Code)
}
