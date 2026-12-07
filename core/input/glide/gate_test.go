// SPDX-License-Identifier: GPL-3.0-only

package glide

import (
	"testing"

	msimeengine "msime/engine-go"
)

func TestImplicitCommitActions(t *testing.T) {
	for _, kind := range []ActionKind{ActionFinish, ActionFinishOnFocusLoss, ActionPunctuation, ActionPunctuationASCII} {
		if !IsImplicitCommit(Action{Kind: kind}) {
			t.Errorf("kind %d was not implicit", kind)
		}
	}
	for _, command := range []msimeengine.InputCommand{msimeengine.InputCommandCommitRaw, msimeengine.InputCommandCommitRawWithoutLearning, msimeengine.InputCommandCommitReading} {
		if !IsImplicitCommit(Action{Kind: ActionCommand, Command: command}) {
			t.Errorf("command %d was not implicit", command)
		}
	}
}

func TestOtherActionsDoNotImplicitlyCommit(t *testing.T) {
	for _, kind := range []ActionKind{ActionCommand, ActionKind(99)} {
		if IsImplicitCommit(Action{Kind: kind, Command: msimeengine.InputCommandBackspace}) {
			t.Errorf("kind %d was implicit", kind)
		}
	}
	for _, command := range []msimeengine.InputCommand{msimeengine.InputCommandBackspace, msimeengine.InputCommandCommitCandidate, msimeengine.InputCommandCancel, msimeengine.InputCommandNextPage} {
		if IsImplicitCommit(Action{Kind: ActionCommand, Command: command}) {
			t.Errorf("command %d was implicit", command)
		}
	}
}
