// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	msimeengine "msime/engine-go"
)

type fakeSession struct {
	mu       sync.Mutex
	closeErr error
	closed   bool
	keys     []msimeengine.KeyEvent
}

func (s *fakeSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closeErr != nil {
		return s.closeErr
	}
	s.closed = true
	return nil
}

func (s *fakeSession) Reload([]byte) error    { return nil }
func (s *fakeSession) SetTables([]byte) error { return nil }
func (s *fakeSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return msimeengine.InputResult{}, msimeengine.ErrClosed
	}
	s.keys = append(s.keys, event)
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) Command(msimeengine.InputCommand) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) Select(uint64, uint32, msimeengine.InputSelectOp, int32) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) SelectEdge(uint64, uint32, msimeengine.Edge) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) View() (msimeengine.InputView, error) { return msimeengine.InputView{}, nil }
func (s *fakeSession) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{}, nil
}
func (s *fakeSession) ViewJSON() (json.RawMessage, error)                     { return nil, nil }
func (s *fakeSession) CandidatesJSON(uint32, uint32) (json.RawMessage, error) { return nil, nil }
func (s *fakeSession) SetMode(msimeengine.InputMode, int64) (int64, error)    { return 0, nil }
func (s *fakeSession) Focus(msimeengine.Field) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) ResetCache() error                    { return nil }
func (s *fakeSession) TakeEvents() (json.RawMessage, error) { return nil, nil }
func (s *fakeSession) SetKeyGeometry([]byte) error          { return nil }
func (s *fakeSession) GridKey(rune, msimeengine.GridKeyOp) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) NineKey(msimeengine.NineKeyOp, uint64, uint32, []byte) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (s *fakeSession) BalancePaired(string) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*fakeSession) TypingEffect(uint32) (uint32, error) { return 0, nil }

type capabilitySession struct {
	*fakeSession
	token []byte
}

func (*capabilitySession) PendingQuery(msimeengine.OnlineKind) (json.RawMessage, error) {
	return json.RawMessage(`{"generation":7}`), nil
}

func (*capabilitySession) ApplyOnline(uint64, msimeengine.OnlineKind, []byte) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{Generation: 8}, nil
}

func (*capabilitySession) ClearOnline(msimeengine.OnlineKind) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{Generation: 9}, nil
}

func (s *capabilitySession) SetAICredential(token []byte) error {
	s.token = append([]byte(nil), token...)
	return nil
}

func (*capabilitySession) StartSettled() (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledPending, Token: 11}, nil
}

func (*capabilitySession) PollSettled(uint64, bool) (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledContinue}, nil
}

func (*capabilitySession) RerankSettled() (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledDone, Moved: true}, nil
}

func TestRegistryCopiesHostDocumentAndSerializesClose(t *testing.T) {
	var got []byte
	fake := &fakeSession{}
	registry := NewRegistry(func(hostJSON []byte) (Session, error) {
		got = append([]byte(nil), hostJSON...)
		return fake, nil
	})
	host := []byte("host")
	id, err := registry.Open(host)
	if err != nil {
		t.Fatal(err)
	}
	host[0] = 'X'
	if string(got) != "host" {
		t.Fatalf("factory saw %q after caller mutation", got)
	}
	if _, err := registry.Key(id, msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'n'}); err != nil {
		t.Fatal(err)
	}
	if len(fake.keys) != 1 || fake.keys[0].Codepoint != 'n' {
		t.Fatalf("keys = %#v", fake.keys)
	}
	if registry.Len() != 1 {
		t.Fatalf("Len = %d, want 1", registry.Len())
	}
	if err := registry.Close(id); err != nil {
		t.Fatal(err)
	}
	if !fake.closed || registry.Len() != 0 {
		t.Fatalf("close state = %v, len = %d", fake.closed, registry.Len())
	}
	if err := registry.Do(id, func(Session) error { return nil }); !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("Do after close = %v", err)
	}
}

func TestRegistryOptionalInputCapabilities(t *testing.T) {
	fake := &capabilitySession{fakeSession: &fakeSession{}}
	registry := NewRegistry(func([]byte) (Session, error) { return fake, nil })
	id, err := registry.Open([]byte("host"))
	if err != nil {
		t.Fatal(err)
	}
	query, err := registry.PendingQuery(id, msimeengine.OnlineCloud)
	if err != nil || string(query) != `{"generation":7}` {
		t.Fatalf("pending query = %s, %v", query, err)
	}
	result, err := registry.ApplyOnline(id, 7, msimeengine.OnlineCloud, []byte(`{"ok":true}`))
	if err != nil || result.Generation != 8 {
		t.Fatalf("apply online = %#v, %v", result, err)
	}
	if err := registry.SetAICredential(id, []byte("token")); err != nil || string(fake.token) != "token" {
		t.Fatalf("credential = %q, %v", fake.token, err)
	}
	started, err := registry.StartSettled(id)
	if err != nil || started.Token != 11 {
		t.Fatalf("settled start = %#v, %v", started, err)
	}
	if _, err := registry.PollSettled(id, 11, false); err != nil {
		t.Fatal(err)
	}
	finished, err := registry.RerankSettled(id)
	if err != nil || !finished.Moved {
		t.Fatalf("settled rerank = %#v, %v", finished, err)
	}
}

func TestRegistryRetainsSessionWhenCloseFails(t *testing.T) {
	closeErr := errors.New("synthetic storage failure")
	fake := &fakeSession{closeErr: closeErr}
	registry := NewRegistry(func([]byte) (Session, error) { return fake, nil })
	id, err := registry.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(id); !errors.Is(err, closeErr) {
		t.Fatalf("first close = %v", err)
	}
	if registry.Len() != 1 {
		t.Fatalf("failed close removed session, len = %d", registry.Len())
	}
	if err := registry.Do(id, func(session Session) error {
		_, err := session.View()
		return err
	}); err != nil {
		t.Fatalf("session after failed close = %v", err)
	}
	fake.closeErr = nil
	if err := registry.Close(id); err != nil {
		t.Fatalf("retry close = %v", err)
	}
}

func TestRegistryRejectsInvalidOperations(t *testing.T) {
	if _, err := NewRegistry(nil).Open(nil); err == nil {
		t.Fatal("nil factory accepted")
	}
	registry := NewRegistry(func([]byte) (Session, error) { return nil, nil })
	if _, err := registry.Open(nil); err == nil {
		t.Fatal("nil session accepted")
	}
	if err := registry.Do(0, func(Session) error { return nil }); !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("zero id = %v", err)
	}
	if err := registry.Do(1, nil); err == nil {
		t.Fatal("nil operation accepted")
	}
}

func TestRegistryWithTablesCopiesBothDocuments(t *testing.T) {
	var gotHost, gotTables []byte
	fake := &fakeSession{}
	registry := NewRegistryWithTables(func(hostJSON, tablesJSON []byte) (Session, error) {
		gotHost = append([]byte(nil), hostJSON...)
		gotTables = append([]byte(nil), tablesJSON...)
		return fake, nil
	})
	host, tables := []byte("host"), []byte("tables")
	if _, err := registry.Open(host); err == nil {
		t.Fatal("plain Open accepted by tables registry")
	}
	id, err := registry.OpenWithTables(host, tables)
	if err != nil {
		t.Fatal(err)
	}
	host[0], tables[0] = 'X', 'X'
	if string(gotHost) != "host" || string(gotTables) != "tables" {
		t.Fatalf("factory saw host=%q tables=%q", gotHost, gotTables)
	}
	if err := registry.Close(id); err != nil {
		t.Fatal(err)
	}
}
