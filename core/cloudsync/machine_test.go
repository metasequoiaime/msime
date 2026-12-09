package cloudsync

import "testing"

type machineTrace struct {
	steps  []Step
	puts   []Mode
	writes []WriteTarget
	commit *SectionCommit
}

func driveMachine(input SectionInput, cloud CloudProbe, local LocalProbe, puts []error, refetch CloudProbe) machineTrace {
	machine := NewSectionMachine(input)
	trace := machineTrace{}
	fetched := false
	revision := cloud.Revision
	step := machine.Next(nil)
	for range 32 {
		trace.steps = append(trace.steps, step)
		var event *Event
		switch step.Kind {
		case StepFetch:
			probe := cloud
			if fetched {
				probe = refetch
			}
			fetched = true
			revision = probe.Revision
			event = Fetched(probe)
		case StepReadLocal:
			event = LocalRead(local)
		case StepPut:
			trace.puts = append(trace.puts, step.Mode)
			if len(puts) == 0 {
				revision++
				event = Written(revision)
				break
			}
			err := puts[0]
			puts = puts[1:]
			if err == nil {
				revision++
				event = Written(revision)
			} else {
				failure := HTTPFailure{Status: pointer(uint16(409)), Code: pointer("revision_conflict")}
				event = HTTPFailed(failure)
			}
		case StepWriteLocal:
			trace.writes = append(trace.writes, step.WriteTarget)
			event = Written(revision)
		case StepCommit:
			commit := step.Commit
			trace.commit = &commit
		case StepNeedsChoice, StepDone:
			return trace
		}
		step = machine.Next(event)
	}
	panic("machine did not finish")
}

func pointer[T any](value T) *T { return &value }

func machineInput(section Section, cursor *int64) SectionInput {
	return SectionInput{Section: section, Cursor: cursor, BasePresent: cursor != nil}
}

func machineCloud(revision int64, hasData bool) CloudProbe {
	return CloudProbe{Revision: revision, HasData: hasData}
}

func machineLocal(hasData bool) LocalProbe {
	return LocalProbe{HasData: hasData, Activation: SnapshotIdle}
}

func conflictError() error { return errConflict{} }

type errConflict struct{}

func (errConflict) Error() string { return "conflict" }

func TestSectionMachineFirstRunAndIncrementalModes(t *testing.T) {
	trace := driveMachine(machineInput(SectionSettings, nil), machineCloud(3, true), machineLocal(true), nil, machineCloud(3, true))
	if len(trace.puts) != 0 || len(trace.writes) != 0 || trace.steps[len(trace.steps)-1].ChoiceReason != ChoiceFirstRun {
		t.Fatalf("first-run choice trace = %#v", trace)
	}

	cursor := int64(5)
	input := machineInput(SectionPhrases, &cursor)
	input.Dirty = true
	trace = driveMachine(input, machineCloud(5, true), machineLocal(true), nil, machineCloud(5, true))
	if len(trace.puts) != 1 || trace.puts[0] != ModeUpload {
		t.Fatalf("incremental upload = %#v", trace)
	}
	if trace.commit == nil || trace.commit.Mode != ModeUpload || trace.commit.Cursor != 6 {
		t.Fatalf("upload commit = %#v", trace.commit)
	}
}

func TestSectionMachineConflictRetryAndFailure(t *testing.T) {
	cursor := int64(5)
	input := machineInput(SectionPhrases, &cursor)
	input.Dirty = true
	trace := driveMachine(input, machineCloud(5, true), machineLocal(true), []error{conflictError(), conflictError()}, machineCloud(6, true))
	if len(trace.puts) != 3 || trace.puts[0] != ModeUpload || trace.puts[1] != ModeMerge || trace.puts[2] != ModeMerge {
		t.Fatalf("conflict retry puts = %#v", trace.puts)
	}
	if trace.commit == nil || trace.commit.Cursor != 7 || trace.commit.Mode != ModeMerge {
		t.Fatalf("conflict retry commit = %#v", trace.commit)
	}

	trace = driveMachine(input, machineCloud(5, true), machineLocal(true), []error{conflictError(), conflictError(), conflictError()}, machineCloud(6, true))
	last := trace.steps[len(trace.steps)-1]
	if last.Kind != StepDone || last.Outcome.Outcome != OutcomeFailed || last.Outcome.Reason != "revision_conflict" {
		t.Fatalf("conflict exhaustion = %#v", last)
	}
}

func TestSectionMachineCloudClearedAndDictionaryRules(t *testing.T) {
	cursor := int64(5)
	input := machineInput(SectionPhrases, &cursor)
	trace := driveMachine(input, machineCloud(6, false), machineLocal(true), nil, machineCloud(6, false))
	if trace.steps[len(trace.steps)-1].ChoiceReason != ChoiceCloudCleared {
		t.Fatalf("cloud-cleared prompt = %#v", trace)
	}

	choice := ChoiceUseCloud
	input.Cleared = true
	input.Choice = &choice
	trace = driveMachine(input, machineCloud(6, false), machineLocal(true), nil, machineCloud(6, false))
	if len(trace.puts) != 1 || trace.puts[0] != ModeMerge || trace.commit == nil || !trace.commit.ResetCleared {
		t.Fatalf("cloud-cleared merge = %#v", trace)
	}

	dictionary := machineInput(SectionDictionary, &cursor)
	dictionary.Dirty = true
	lost := machineLocal(true)
	lost.Activation = SnapshotLost
	trace = driveMachine(dictionary, machineCloud(5, true), lost, nil, machineCloud(5, true))
	if len(trace.puts) != 0 || len(trace.writes) != 1 || trace.writes[0] != WriteMergeIntoLocal || trace.commit == nil || !trace.commit.MarkDirty {
		t.Fatalf("lost dictionary snapshot = %#v", trace)
	}

	waiting := machineLocal(true)
	waiting.Activation = SnapshotWaiting
	trace = driveMachine(dictionary, machineCloud(6, true), waiting, nil, machineCloud(6, true))
	if len(trace.puts) != 0 || len(trace.writes) != 0 || trace.steps[len(trace.steps)-1].Outcome.Reason != "dictionary_pending" {
		t.Fatalf("waiting dictionary snapshot = %#v", trace)
	}
}

func TestSectionMachineEmptySnapshotDoesNotReplaceWords(t *testing.T) {
	choice := ChoiceUseCloud
	input := machineInput(SectionDictionary, nil)
	input.Choice = &choice
	machine := NewSectionMachine(input)
	if step := machine.Next(nil); step.Kind != StepFetch {
		t.Fatalf("first step = %#v", step)
	}
	machine.Next(Fetched(machineCloud(4, true)))
	if step := machine.Next(LocalRead(machineLocal(true))); step.Kind != StepWriteLocal || step.WriteTarget != WriteCloud {
		t.Fatalf("download step = %#v", step)
	}
	if step := machine.Next(EmptySnapshot()); step.Kind != StepWriteLocal || step.WriteTarget != WriteMergeIntoLocal || machine.Mode() != ModeMerge {
		t.Fatalf("empty snapshot step = %#v", step)
	}
}

func TestSectionMachineUnexpectedAndLocalFailures(t *testing.T) {
	machine := NewSectionMachine(machineInput(SectionPhrases, nil))
	machine.Next(nil)
	step := machine.Next(Written(1))
	if step.Kind != StepDone || step.Outcome.Outcome != OutcomeFailed || step.Outcome.Reason != "unexpected_event" {
		t.Fatalf("unexpected event = %#v", step)
	}

	machine = NewSectionMachine(machineInput(SectionPhrases, nil))
	machine.Next(nil)
	machine.Next(Fetched(machineCloud(0, false)))
	step = machine.Next(LocalFailed("phrases_storage"))
	if step.Kind != StepDone || step.Outcome.Reason != "phrases_storage" {
		t.Fatalf("local failure = %#v", step)
	}

	machine = NewSectionMachine(machineInput(SectionPhrases, nil))
	machine.Next(nil)
	status := uint16(429)
	code := "rate_limit_exceeded"
	step = machine.Next(HTTPFailed(HTTPFailure{Status: &status, Code: &code}))
	if step.Kind != StepDone || step.Outcome.Outcome != OutcomeFailed || step.Outcome.Reason != "rate_limit_exceeded" {
		t.Fatalf("http failure = %#v", step)
	}
	if failure, ok := machine.Failure(); !ok || failure.Status == nil || *failure.Status != 429 {
		t.Fatalf("recorded http failure = %#v, %v", failure, ok)
	}
}
