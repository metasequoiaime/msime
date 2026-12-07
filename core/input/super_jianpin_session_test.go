// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type superJianpinCandidateFake struct {
	*fakeSession
	view       msimeengine.InputView
	candidates json.RawMessage
	delegated  bool
}

func (s *superJianpinCandidateFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *superJianpinCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	s.delegated = true
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *superJianpinCandidateFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return s.candidates, nil
}

func TestSuperJianpinSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &superJianpinCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 12, LocalMode: msimeengine.LocalModeSuperJianpin, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":12,"candidates":[{"id":{"index":1},"text":"你好","code":"Jnhao","source":0}]}`),
	}
	candidate, err := NewSuperJianpinSession(base).Candidate(12, 0)
	if err != nil || candidate.Text != "你好" || candidate.Code != "Jnhao" || candidate.Seat != 1 || candidate.Source != msimeengine.SourceDatabase {
		t.Fatalf("candidate = %#v, err = %v", candidate, err)
	}
	if base.delegated {
		t.Fatal("candidate was delegated")
	}
}

func TestSuperJianpinSessionDelegatesBadSnapshot(t *testing.T) {
	base := &superJianpinCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 12, LocalMode: msimeengine.LocalModeSuperJianpin, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":11,"candidates":[]}`),
	}
	candidate, err := NewSuperJianpinSession(base).Candidate(12, 0)
	if err != nil || candidate.Text != "delegated" || !base.delegated {
		t.Fatalf("candidate = %#v, err = %v, delegated = %v", candidate, err, base.delegated)
	}
}
