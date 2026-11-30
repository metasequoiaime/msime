// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"encoding/json"
	"fmt"
	"sync"
)

// Session is one msime_engine_session. The C library rejects overlapping calls into one session with StatusBusy and leaves the order of session_free against other threads' calls to the caller; Session takes a mutex around every call instead, so it may be shared between goroutines and Close never races a call. The library keeps no thread-local session state, so calls may come from any goroutine.
//
// Every string in a returned Result, State or Candidate is a Go copy made before the call returns, so it stays valid after the next state-changing call.
type Session struct {
	lib    *Library
	mu     sync.Mutex
	handle uintptr
}

// do runs one call on the open session under the mutex.
func (s *Session) do(function string, body func(handle uintptr) int32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 {
		return ErrClosed
	}
	return s.lib.call(function, func() int32 { return body(s.handle) })
}

// result runs one call that fills a msime_engine_result and copies it out while the borrowed strings are still valid.
func (s *Session) result(function string, body func(handle uintptr, result *cResult) int32) (Result, error) {
	var value Result
	err := s.do(function, func(handle uintptr) int32 {
		r := newResult()
		status := body(handle, &r)
		if status == int32(StatusOK) {
			value = r.goValue()
		}
		return status
	})
	return value, err
}

// Close is msime_engine_session_free: it writes the recent learning and returns the session's journal connection and dictionary lease. Later calls return ErrClosed; closing twice is a no-op.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 {
		return nil
	}
	err := s.lib.call("msime_engine_session_free", func() int32 { return s.lib.sessionFree(s.handle) })
	if err != nil {
		return err
	}
	s.handle = 0
	return nil
}

// SwitchScheme is msime_engine_switch_scheme; the scheme must be in the session's enabled_schemes.
func (s *Session) SwitchScheme(scheme Scheme) error {
	return s.do("msime_engine_switch_scheme", func(handle uintptr) int32 {
		return s.lib.switchScheme(handle, uint32(scheme))
	})
}

// SetInt is msime_engine_set_int for the integer options.
func (s *Session) SetInt(option Option, value int64) error {
	return s.do("msime_engine_set_int", func(handle uintptr) int32 {
		return s.lib.setInt(handle, uint32(option), value)
	})
}

// SetString is msime_engine_set_string for the string options.
func (s *Session) SetString(option Option, value string) error {
	return s.do("msime_engine_set_string", func(handle uintptr) int32 {
		return s.lib.setString(handle, uint32(option), stringData(value), uintptr(len(value)))
	})
}

// ResetContext is msime_engine_reset_context.
func (s *Session) ResetContext() error {
	return s.do("msime_engine_reset_context", s.lib.resetContext)
}

// KeyChar is msime_engine_key_char: one ASCII character (0x20 to 0x7E, or Tab). See the README's key routing for which keys go here.
func (s *Session) KeyChar(character byte, flags KeyFlags) (Result, error) {
	return s.result("msime_engine_key_char", func(handle uintptr, r *cResult) int32 {
		return s.lib.keyChar(handle, character, uint32(flags), r)
	})
}

// CandidateKey is msime_engine_candidate_key: an ASCII digit as a selection key on the first page.
func (s *Session) CandidateKey(digit byte) (Result, error) {
	return s.result("msime_engine_candidate_key", func(handle uintptr, r *cResult) int32 {
		return s.lib.candidateKey(handle, digit, r)
	})
}

// KeyPunct is msime_engine_key_punct: one ASCII punctuation character.
func (s *Session) KeyPunct(character byte) (Result, error) {
	return s.result("msime_engine_key_punct", func(handle uintptr, r *cResult) int32 {
		return s.lib.keyPunct(handle, character, r)
	})
}

// Command is msime_engine_command.
func (s *Session) Command(command Command) (Result, error) {
	return s.result("msime_engine_command", func(handle uintptr, r *cResult) int32 {
		return s.lib.command(handle, uint32(command), r)
	})
}

// SetCaret is msime_engine_set_caret: a byte offset into EditingText, or CaretEnd.
func (s *Session) SetCaret(caretByte int64) error {
	return s.do("msime_engine_set_caret", func(handle uintptr) int32 {
		return s.lib.setCaret(handle, caretByte)
	})
}

// State is msime_engine_state_get. It does not change the session.
func (s *Session) State() (State, error) {
	var value State
	err := s.do("msime_engine_state_get", func(handle uintptr) int32 {
		c := newState()
		status := s.lib.stateGet(handle, &c)
		if status == int32(StatusOK) {
			value = c.goValue()
		}
		return status
	})
	return value, err
}

// Candidate is msime_engine_candidate_get: row index at the given revision (StatusStale when the revision is not current).
func (s *Session) Candidate(revision uint64, index uint32) (Candidate, error) {
	var value Candidate
	err := s.do("msime_engine_candidate_get", func(handle uintptr) int32 {
		c := newCandidate()
		status := s.lib.candidateGet(handle, revision, index, &c)
		if status == int32(StatusOK) {
			value = c.goValue()
		}
		return status
	})
	return value, err
}

// Candidates reads up to count rows from start at the given revision with msime_engine_candidate_get, all under one lock so no other call can change the list in between. It stops at the end of the list; a revision that is not current is StatusStale, whatever the range.
func (s *Session) Candidates(revision uint64, start, count uint32) ([]Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 {
		return nil, ErrClosed
	}
	state := newState()
	if err := s.lib.call("msime_engine_state_get", func() int32 { return s.lib.stateGet(s.handle, &state) }); err != nil {
		return nil, err
	}
	// The library checks the revision only when a row is read, and a range past the end or of no rows reads none.
	if state.revision != revision {
		return nil, &Error{Function: "msime_engine_candidate_get", Status: StatusStale, Message: fmt.Sprintf("revision %d is stale; the candidates are at revision %d", revision, state.revision)}
	}
	end := min(uint64(start)+uint64(count), uint64(state.candidateCount))
	var rows []Candidate
	for index := uint64(start); index < end; index++ {
		c := newCandidate()
		if err := s.lib.call("msime_engine_candidate_get", func() int32 { return s.lib.candidateGet(s.handle, revision, uint32(index), &c) }); err != nil {
			return nil, err
		}
		rows = append(rows, c.goValue())
	}
	return rows, nil
}

// ExpandCandidates is msime_engine_expand_candidates: after the first page of a single-letter quanpin query, it asks for the withheld rows. grew reports that the list got longer (and the revision changed).
func (s *Session) ExpandCandidates() (grew bool, err error) {
	var value uint32
	err = s.do("msime_engine_expand_candidates", func(handle uintptr) int32 {
		return s.lib.expandCandidates(handle, &value)
	})
	return value != 0, err
}

// StateJSON is msime_engine_state_json, the whole state and every candidate for debugging. The format is not part of the ABI, so it is returned as raw JSON.
func (s *Session) StateJSON() (json.RawMessage, error) {
	var text string
	err := s.do("msime_engine_state_json", func(handle uintptr) int32 {
		var out *byte
		status := s.lib.stateJSON(handle, &out)
		if status == int32(StatusOK) {
			text = s.lib.takeString(out)
		}
		return status
	})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(text), nil
}

// Select is msime_engine_select.
func (s *Session) Select(revision uint64, index uint32) (Result, error) {
	return s.result("msime_engine_select", func(handle uintptr, r *cResult) int32 {
		return s.lib.selectCandidate(handle, revision, index, r)
	})
}

// SelectEdge is msime_engine_select_edge: commit the first or last Han character of a row.
func (s *Session) SelectEdge(revision uint64, index uint32, edge Edge) (Result, error) {
	return s.result("msime_engine_select_edge", func(handle uintptr, r *cResult) int32 {
		return s.lib.selectEdge(handle, revision, index, uint32(edge), r)
	})
}

// Finish is msime_engine_finish: end the composition from the highlighted row firstIndex.
func (s *Session) Finish(revision uint64, firstIndex uint32) (Result, error) {
	return s.result("msime_engine_finish", func(handle uintptr, r *cResult) int32 {
		return s.lib.finish(handle, revision, firstIndex, r)
	})
}

// Pin is msime_engine_pin: promote a dictionary row without committing.
func (s *Session) Pin(revision uint64, index uint32) (Result, error) {
	return s.result("msime_engine_pin", func(handle uintptr, r *cResult) int32 {
		return s.lib.pin(handle, revision, index, r)
	})
}

// Remove is msime_engine_remove: delete a row (a user word leaves the personal dictionary, a bundled one stops appearing).
func (s *Session) Remove(revision uint64, index uint32) (Result, error) {
	return s.result("msime_engine_remove", func(handle uintptr, r *cResult) int32 {
		return s.lib.remove(handle, revision, index, r)
	})
}

// FixPosition is msime_engine_fix_position: fix a row to slot 1..5.
func (s *Session) FixPosition(revision uint64, index uint32, position int32) (Result, error) {
	return s.result("msime_engine_fix_position", func(handle uintptr, r *cResult) int32 {
		return s.lib.fixPosition(handle, revision, index, position, r)
	})
}

// ClearPosition is msime_engine_clear_position.
func (s *Session) ClearPosition(revision uint64, index uint32) (Result, error) {
	return s.result("msime_engine_clear_position", func(handle uintptr, r *cResult) int32 {
		return s.lib.clearPosition(handle, revision, index, r)
	})
}
