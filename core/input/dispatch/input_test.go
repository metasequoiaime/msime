package dispatch

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/input"
	"msime/core/prefs"
	"msime/core/wire"
	msimeengine "msime/engine-go"
)

type wireInputSession struct {
	closed bool
}

func TestSmartPunctuationMethodsUseCurrentSessionView(t *testing.T) {
	preferences, err := json.Marshal(prefs.DefaultPreferences())
	if err != nil {
		t.Fatal(err)
	}
	host := append([]byte(`{"preferences":`), preferences...)
	host = append(host, '}')
	registry := input.NewRegistry(func([]byte) (input.Session, error) { return &wireInputSession{}, nil })
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, registry)
	open, err := core.Call(context.Background(), "input_session_open", append([]byte(`{"host_json":`), append(host, '}')...))
	if err != nil || string(open) != `{"ok":true,"value":{"session":1}}` {
		t.Fatalf("open = %s, %v", open, err)
	}
	arm, err := core.Call(context.Background(), "input_session_smart_punctuation_arm", []byte(`{"session":1,"request":{"ascii":44,"commit":",","timestamp_ms":10,"editor_generation":1,"auto_closed_pair":false}}`))
	if err != nil || !bytes.Contains(arm, []byte(`"repeat"`)) || !bytes.Contains(arm, []byte(`"ascii":44`)) {
		t.Fatalf("arm = %s, %v", arm, err)
	}
}

func (s *wireInputSession) Close() error         { s.closed = true; return nil }
func (*wireInputSession) Reload([]byte) error    { return nil }
func (*wireInputSession) SetTables([]byte) error { return nil }
func (*wireInputSession) Key(msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{Flags: msimeengine.InputHandled}, nil
}
func (*wireInputSession) Command(msimeengine.InputCommand) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) Select(uint64, uint32, msimeengine.InputSelectOp, int32) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) SelectEdge(uint64, uint32, msimeengine.Edge) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) View() (msimeengine.InputView, error) { return msimeengine.InputView{}, nil }
func (*wireInputSession) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{}, nil
}
func (*wireInputSession) ViewJSON() (json.RawMessage, error) {
	return json.RawMessage(`{"generation":0}`), nil
}
func (*wireInputSession) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`[]`), nil
}
func (*wireInputSession) SetMode(_ msimeengine.InputMode, value int64) (int64, error) {
	return value, nil
}
func (*wireInputSession) Focus(msimeengine.Field) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) ResetCache() error                    { return nil }
func (*wireInputSession) TakeEvents() (json.RawMessage, error) { return json.RawMessage(`[]`), nil }
func (*wireInputSession) SetKeyGeometry([]byte) error          { return nil }
func (*wireInputSession) GridKey(rune, msimeengine.GridKeyOp) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) NineKey(msimeengine.NineKeyOp, uint64, uint32, []byte) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) BalancePaired(string) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{}, nil
}
func (*wireInputSession) TypingEffect(uint32) (uint32, error) { return 7, nil }
func (*wireInputSession) PendingQuery(msimeengine.OnlineKind) (json.RawMessage, error) {
	return json.RawMessage(`{"generation":4}`), nil
}
func (*wireInputSession) ApplyOnline(uint64, msimeengine.OnlineKind, []byte) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{Generation: 5}, nil
}
func (*wireInputSession) ClearOnline(msimeengine.OnlineKind) (msimeengine.InputResult, error) {
	return msimeengine.InputResult{Generation: 6}, nil
}
func (*wireInputSession) SetAICredential([]byte) error { return nil }
func (*wireInputSession) StartSettled() (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledPending, Token: 9}, nil
}
func (*wireInputSession) PollSettled(uint64, bool) (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledContinue}, nil
}
func (*wireInputSession) RerankSettled() (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledDone}, nil
}

func TestInputMethodsUseRegistrySessionNumbers(t *testing.T) {
	var session *wireInputSession
	tablesSession := &wireInputSession{}
	registry := input.NewRegistryWithFactories(func([]byte) (input.Session, error) {
		session = &wireInputSession{}
		return session, nil
	}, func(host, tables []byte) (input.Session, error) {
		if string(host) != `{"api_version":1}` || string(tables) != `{"command_table":[]}` {
			t.Fatalf("factory received host %s and tables %s", host, tables)
		}
		return tablesSession, nil
	})
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, registry)

	open, err := core.Call(context.Background(), "input_session_open", []byte(`{"host_json":{"api_version":1}}`))
	if err != nil || string(open) != `{"ok":true,"value":{"session":1}}` {
		t.Fatalf("open = %s, %v", open, err)
	}
	openTables, err := core.Call(context.Background(), "input_session_open", []byte(`{"host_json":{"api_version":1},"tables_json":{"command_table":[]}}`))
	if err != nil || string(openTables) != `{"ok":true,"value":{"session":2}}` {
		t.Fatalf("open with tables = %s, %v", openTables, err)
	}
	closeTables, err := core.Call(context.Background(), "input_session_close", []byte(`{"session":2}`))
	if err != nil || string(closeTables) != `{"ok":true,"value":null}` || !tablesSession.closed || session.closed {
		t.Fatalf("close with tables = %s, %v, closed=%v", closeTables, err, tablesSession.closed)
	}
	key, err := core.Call(context.Background(), "input_session_key", []byte(`{"session":1,"event":{"kind":0,"codepoint":110}}`))
	if err != nil || string(key) != `{"ok":true,"value":{"answer":0,"caret":0,"commit":"","commit_cursor_suffix":"","commit_local_mode":0,"commit_scheme":0,"commit_source":0,"diagnostic":"","efficiency_rank":0,"flags":1,"generation":0,"preedit":"","selected_position":0,"sound_cue":0,"tail_chars":0,"typing_effect":0}}` {
		t.Fatalf("key = %s, %v", key, err)
	}
	tables, err := core.Call(context.Background(), "input_session_set_tables", []byte(`{"session":1,"tables":{}}`))
	if err != nil || string(tables) != `{"ok":true,"value":null}` {
		t.Fatalf("tables = %s, %v", tables, err)
	}
	reload, err := core.Call(context.Background(), "input_session_reload", []byte(`{"session":1,"preferences":{}}`))
	if err != nil || string(reload) != `{"ok":true,"value":null}` {
		t.Fatalf("reload = %s, %v", reload, err)
	}
	view, err := core.Call(context.Background(), "input_session_view", []byte(`{"session":1}`))
	if err != nil || string(view) != `{"ok":true,"value":{"generation":0}}` {
		t.Fatalf("view = %s, %v", view, err)
	}
	command, err := core.Call(context.Background(), "input_session_command", []byte(`{"session":1,"command":3}`))
	commandEnvelope, commandParseErr := wire.ParseEnvelope(command)
	if err != nil || commandParseErr != nil || !commandEnvelope.OK {
		t.Fatalf("command = %s, %v", command, err)
	}
	selection, err := core.Call(context.Background(), "input_session_select", []byte(`{"session":1,"generation":0,"index":0,"op":0}`))
	selectionEnvelope, selectionParseErr := wire.ParseEnvelope(selection)
	if err != nil || selectionParseErr != nil || !selectionEnvelope.OK {
		t.Fatalf("select = %s, %v", selection, err)
	}
	candidate, err := core.Call(context.Background(), "input_session_candidate", []byte(`{"session":1,"generation":0,"row":0}`))
	candidateEnvelope, candidateParseErr := wire.ParseEnvelope(candidate)
	if err != nil || candidateParseErr != nil || !candidateEnvelope.OK {
		t.Fatalf("candidate = %s, %v", candidate, err)
	}
	candidates, err := core.Call(context.Background(), "input_session_candidates", []byte(`{"session":1,"start":0,"count":0}`))
	if err != nil || string(candidates) != `{"ok":true,"value":[]}` {
		t.Fatalf("candidates = %s, %v", candidates, err)
	}
	edge, err := core.Call(context.Background(), "input_session_select_edge", []byte(`{"session":1,"generation":0,"index":0,"edge":0}`))
	edgeEnvelope, edgeParseErr := wire.ParseEnvelope(edge)
	if err != nil || edgeParseErr != nil || !edgeEnvelope.OK {
		t.Fatalf("select edge = %s, %v", edge, err)
	}
	mode, err := core.Call(context.Background(), "input_session_set_mode", []byte(`{"session":1,"mode":12,"value":1}`))
	if err != nil || string(mode) != `{"ok":true,"value":{"applied":1}}` {
		t.Fatalf("mode = %s, %v", mode, err)
	}
	focus, err := core.Call(context.Background(), "input_session_focus", []byte(`{"session":1,"op":0,"traits":0}`))
	focusEnvelope, focusParseErr := wire.ParseEnvelope(focus)
	if err != nil || focusParseErr != nil || !focusEnvelope.OK {
		t.Fatalf("focus = %s, %v", focus, err)
	}
	reset, err := core.Call(context.Background(), "input_session_reset_cache", []byte(`{"session":1}`))
	if err != nil || string(reset) != `{"ok":true,"value":null}` {
		t.Fatalf("reset = %s, %v", reset, err)
	}
	events, err := core.Call(context.Background(), "input_session_events", []byte(`{"session":1}`))
	if err != nil || string(events) != `{"ok":true,"value":[]}` {
		t.Fatalf("events = %s, %v", events, err)
	}
	geometry, err := core.Call(context.Background(), "input_session_set_key_geometry", []byte(`{"session":1,"geometry":{"keys":[]}}`))
	if err != nil || string(geometry) != `{"ok":true,"value":null}` {
		t.Fatalf("geometry = %s, %v", geometry, err)
	}
	grid, err := core.Call(context.Background(), "input_session_grid_key", []byte(`{"session":1,"key":97,"op":0}`))
	gridEnvelope, gridParseErr := wire.ParseEnvelope(grid)
	if err != nil || gridParseErr != nil || !gridEnvelope.OK {
		t.Fatalf("grid = %s, %v", grid, err)
	}
	balance, err := core.Call(context.Background(), "input_session_balance_paired", []byte(`{"session":1,"opening":"<"}`))
	balanceEnvelope, balanceParseErr := wire.ParseEnvelope(balance)
	if err != nil || balanceParseErr != nil || !balanceEnvelope.OK {
		t.Fatalf("balance = %s, %v", balance, err)
	}
	nine, err := core.Call(context.Background(), "input_session_nine_key", []byte(`{"session":1,"op":0,"generation":0,"index":0,"arg":null}`))
	nineEnvelope, nineParseErr := wire.ParseEnvelope(nine)
	if err != nil || nineParseErr != nil || !nineEnvelope.OK {
		t.Fatalf("nine key = %s, %v", nine, err)
	}
	pending, err := core.Call(context.Background(), "input_session_pending_query", []byte(`{"session":1,"kind":0}`))
	if err != nil || string(pending) != `{"ok":true,"value":{"generation":4}}` {
		t.Fatalf("pending query = %s, %v", pending, err)
	}
	aiRequest, err := core.Call(context.Background(), "input_session_ai_request", []byte(`{"session":1,"query":{"ai_eligible":false}}`))
	if err != nil || string(aiRequest) != `{"ok":true,"value":null}` {
		t.Fatalf("AI request = %s, %v", aiRequest, err)
	}
	applyOnline, err := core.Call(context.Background(), "input_session_apply_online", []byte(`{"session":1,"generation":4,"kind":0,"document":{"op":"resolve"}}`))
	applyEnvelope, applyParseErr := wire.ParseEnvelope(applyOnline)
	if err != nil || applyParseErr != nil || !applyEnvelope.OK {
		t.Fatalf("apply online = %s, %v", applyOnline, err)
	}
	applyTranslations, err := core.Call(context.Background(), "input_session_apply_online", []byte(`{"session":1,"generation":4,"kind":2,"document":[{"text":"合成","translation":"synthetic"}]}`))
	applyTranslationsEnvelope, applyTranslationsParseErr := wire.ParseEnvelope(applyTranslations)
	if err != nil || applyTranslationsParseErr != nil || !applyTranslationsEnvelope.OK {
		t.Fatalf("apply translations = %s, %v", applyTranslations, err)
	}
	credential, err := core.Call(context.Background(), "input_session_set_ai_credential", []byte(`{"session":1,"token":"synthetic-token"}`))
	if err != nil || string(credential) != `{"ok":true,"value":null}` {
		t.Fatalf("AI credential = %s, %v", credential, err)
	}
	settled, err := core.Call(context.Background(), "input_session_settled_start", []byte(`{"session":1}`))
	if err != nil || string(settled) != `{"ok":true,"value":{"current":false,"moved":false,"status":"pending","token":9}}` {
		t.Fatalf("settled start = %s, %v", settled, err)
	}
	effect, err := core.Call(context.Background(), "input_session_typing_effect", []byte(`{"session":1,"event":0}`))
	if err != nil || string(effect) != `{"ok":true,"value":{"answer":7}}` {
		t.Fatalf("typing effect = %s, %v", effect, err)
	}
	closed, err := core.Call(context.Background(), "input_session_close", []byte(`{"session":1}`))
	if err != nil || string(closed) != `{"ok":true,"value":null}` || !session.closed {
		t.Fatalf("close = %s, %v, closed=%v", closed, err, session.closed)
	}
}
