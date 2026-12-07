// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type quickPhraseCandidateFake struct {
	*fakeSession
	view       msimeengine.InputView
	candidates json.RawMessage
	delegated  bool
}

func (s *quickPhraseCandidateFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *quickPhraseCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	s.delegated = true
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *quickPhraseCandidateFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return s.candidates, nil
}

func TestQuickPhraseSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &quickPhraseCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 11, LocalMode: msimeengine.LocalModeQuickPhrase, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":11,"candidates":[{"id":{"index":2},"text":"合成短语","code":"hecheng","source":5}]}`),
	}
	candidate, err := NewQuickPhraseSession(base).Candidate(11, 0)
	if err != nil || candidate.Text != "合成短语" || candidate.Code != "hecheng" || candidate.Seat != 2 || candidate.Source != msimeengine.SourceQuickPhrase {
		t.Fatalf("candidate = %#v, err = %v", candidate, err)
	}
	if base.delegated {
		t.Fatal("candidate was delegated")
	}
}

func TestQuickPhraseSessionDelegatesOtherModes(t *testing.T) {
	base := &quickPhraseCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 11, LocalMode: msimeengine.LocalModeNone, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":11,"candidates":[]}`),
	}
	candidate, err := NewQuickPhraseSession(base).Candidate(11, 0)
	if err != nil || candidate.Text != "delegated" || !base.delegated {
		t.Fatalf("candidate = %#v, err = %v, delegated = %v", candidate, err, base.delegated)
	}
}
