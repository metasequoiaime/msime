// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type japaneseSessionFake struct {
	*fakeSession
	view       msimeengine.InputView
	candidates json.RawMessage
	delegated  bool
}

func (s *japaneseSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *japaneseSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	s.delegated = true
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *japaneseSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return s.candidates, nil
}

func TestJapaneseSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &japaneseSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     9,
			LocalMode:      msimeengine.LocalModeTemporaryJapanese,
			CandidateCount: 1,
		},
		candidates: json.RawMessage(`{"generation":9,"candidates":[{"id":{"index":4},"text":"合成","code":"ごうせい","source":13}]}`),
	}
	candidate, err := NewJapaneseSession(base).Candidate(9, 0)
	if err != nil || candidate.Text != "合成" || candidate.Code != "ごうせい" || candidate.Seat != 4 || candidate.Source != msimeengine.SourceMixedJapanese {
		t.Fatalf("candidate = %#v, err = %v", candidate, err)
	}
	if base.delegated {
		t.Fatal("candidate was delegated")
	}
}

func TestJapaneseSessionDelegatesOtherModesAndBadSnapshots(t *testing.T) {
	for _, mode := range []msimeengine.LocalMode{msimeengine.LocalModeNone, msimeengine.LocalModeEmoji} {
		base := &japaneseSessionFake{
			fakeSession: &fakeSession{},
			view:        msimeengine.InputView{Generation: 9, LocalMode: mode, CandidateCount: 1},
			candidates:  json.RawMessage(`{"generation":8,"candidates":[]}`),
		}
		candidate, err := NewJapaneseSession(base).Candidate(9, 0)
		if err != nil || candidate.Text != "delegated" || !base.delegated {
			t.Fatalf("mode %d candidate = %#v, err = %v, delegated = %v", mode, candidate, err, base.delegated)
		}
	}
}
