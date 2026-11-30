// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

func inputFixture(t *testing.T) (*fixture, map[string]any) {
	t.Helper()
	_ = testLibrary(t)
	f := newFixture(t)
	// 夹具用正式字段表的 full/当前平台出厂值；preferences.doc 有必填项，不能把空对象当作出厂配置。
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "contracts", "preferences", "typing-fields.json"))
	if err != nil {
		t.Fatal(err)
	}
	var defaults struct {
		Fields []struct {
			Key     string
			Default struct {
				Default    json.RawMessage
				ByPlatform map[string]json.RawMessage `json:"by_platform"`
				ByEdition  map[string]json.RawMessage `json:"by_edition"`
			}
		}
	}
	if err := json.Unmarshal(data, &defaults); err != nil {
		t.Fatal(err)
	}
	platform := runtime.GOOS
	if platform == "darwin" {
		platform = "macos"
	}
	preferences := map[string]json.RawMessage{}
	for _, field := range defaults.Fields {
		value := field.Default.Default
		if edition, ok := field.Default.ByEdition["full"]; ok {
			value = edition
		}
		if current, ok := field.Default.ByPlatform[platform]; ok {
			value = current
		}
		preferences[field.Key] = value
	}
	return f, map[string]any{
		"api_version": 1, "paths": f.paths, "surface": "desktop", "statistics": false,
		"preferences": map[string]any{"doc": map[string]any{"format_version": 1, "revision": 1, "preferences": preferences}},
		"host":        map[string]any{"keyboard_reranker": false},
	}
}

func openInput(t *testing.T, f *fixture, document map[string]any) *InputSession {
	t.Helper()
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.lib.NewInputSession(encoded)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := s.Focus(Field{Op: FocusIn}); err != nil {
		t.Fatal(err)
	}
	return s
}

func inputType(t *testing.T, s *InputSession, text string) InputResult {
	t.Helper()
	var result InputResult
	for _, character := range text {
		var err error
		result, err = s.Key(KeyEvent{Kind: InputKeyChar, Codepoint: character})
		if err != nil {
			t.Fatal(err)
		}
		if result.Flags&InputHandled == 0 {
			t.Fatalf("%q was not handled: %+v", character, result)
		}
	}
	return result
}

func inputView(t *testing.T, s *InputSession) InputView {
	t.Helper()
	v, err := s.View()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestInputTypesAndCommitsWithCopiedOutputs(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	typed := inputType(t, s, "nihao")
	v := inputView(t, s)
	if v.EditingText != "nihao" || v.CandidateCount == 0 || v.Flags&ViewFocused == 0 {
		t.Fatalf("view = %+v", v)
	}
	candidate, err := s.Candidate(v.Generation, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "你好" || candidate.Row != 0 || candidate.Generation != v.Generation || candidate.Flags&InputCandidateHighlighted == 0 {
		t.Fatalf("candidate = %+v", candidate)
	}
	result, err := s.Select(v.Generation, candidate.Seat, InputSelect, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags&InputHasCommit == 0 || result.Commit != "你好" || result.CommitScheme != SchemeQuanpin || result.CommitSource != CommitSourceSelection {
		t.Fatalf("commit = %+v", result)
	}
	for range 20 {
		inputType(t, s, "n")
		if _, err := s.Command(InputCommandCancel); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	if v.EditingText != "nihao" || candidate.Text != "你好" || result.Commit != "你好" || typed.Preedit == "" {
		t.Fatal("a returned string did not survive later calls and Close")
	}
	if _, err := s.View(); !errors.Is(err, ErrClosed) {
		t.Fatalf("view after Close = %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInputJSONAndCandidateGeneration(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	inputType(t, s, "nihao")
	v := inputView(t, s)
	text, err := s.ViewJSON()
	if err != nil {
		t.Fatal(err)
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal(text, &view); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"generation", "preedit", "editing_text", "candidates", "page", "page_size", "nine_key_spellings"} {
		if _, ok := view[key]; !ok {
			t.Errorf("ViewJSON missing %s: %s", key, text)
		}
	}
	rows, err := s.CandidatesJSON(0, 0)
	if err != nil || !json.Valid(rows) || !strings.Contains(string(rows), "你好") {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
	inputType(t, s, "n")
	for _, call := range []func() error{
		func() error { _, err := s.Candidate(v.Generation, 0); return err },
		func() error { _, err := s.Select(v.Generation, 0, InputSelectAny, 0); return err },
		func() error { _, err := s.SelectEdge(v.Generation, 0, EdgeFirstHan); return err },
	} {
		if err := call(); !errors.Is(err, StatusStale) {
			t.Errorf("old generation = %v, want stale", err)
		}
	}
}

func TestInputWrongThreadIsReturnedByTheRealCABI(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	handle, err := workerCall(s.worker, func() uintptr { return s.handle })
	if err != nil {
		t.Fatal(err)
	}
	foreign := make(chan error, 2)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		view := cInputView{structSize: uint32(unsafe.Sizeof(cInputView{}))}
		foreign <- f.lib.call("msime_engine_input_view", func() int32 { return s.functions.view(handle, &view) })
		foreign <- f.lib.call("msime_engine_input_free", func() int32 { return s.functions.free(handle) })
	}()
	for range 2 {
		err := <-foreign
		var detail *Error
		if !errors.Is(err, StatusWrongThread) || !errors.As(err, &detail) || !strings.Contains(detail.Message, "owner thread") {
			t.Fatalf("foreign C call = %#v", err)
		}
	}
	inputType(t, s, "nihao")
	if _, err := s.Command(InputCommandCommitCandidate); err != nil {
		t.Fatal(err)
	}
}

func TestInputErrorsReadTLSOnTheWorker(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_, err := s.Command(InputCommand(^uint32(0)))
				var detail *Error
				if !errors.Is(err, StatusUnsupported) || !errors.As(err, &detail) || detail.Function != "msime_engine_input_command" || detail.Message == "" {
					t.Errorf("command error = %#v", err)
					return
				}
				if _, err := s.View(); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestInputFlushAllKeepsSeveralOwnersUsable(t *testing.T) {
	f, doc := inputFixture(t)
	first, second := openInput(t, f, doc), openInput(t, f, doc)
	inputType(t, first, "nihao")
	inputType(t, second, "ni")
	if err := f.lib.FlushAll(); err != nil {
		t.Fatal(err)
	}
	if got := inputView(t, first).EditingText; got != "nihao" {
		t.Fatal(got)
	}
	if got := inputView(t, second).EditingText; got != "ni" {
		t.Fatal(got)
	}
	if _, err := first.Command(InputCommandCommitCandidate); err != nil {
		t.Fatal(err)
	}
	if err := f.lib.FlushAll(); err != nil {
		t.Fatal(err)
	}
}

func TestInputFocusEventsModesAndTypingEffect(t *testing.T) {
	f, doc := inputFixture(t)
	doc["typing_effect"] = map[string]any{"style": TypingStyleSparks, "combo_counter": true, "tier_sound": true}
	s := openInput(t, f, doc)
	if applied, err := s.SetMode(InputModeLifecycle, int64(LifecycleFeedback)); err != nil || applied != int64(LifecycleFeedback) {
		t.Fatalf("lifecycle = %d, %v", applied, err)
	}
	if applied, err := s.SetMode(InputModePageSize, 10); err != nil || applied < 1 || applied > 10 {
		t.Fatalf("page size = %d, %v", applied, err)
	}
	for _, field := range []Field{{Op: FocusTraits, Traits: TraitKnown}, {Op: FocusActivate}, {Op: FocusIn}, {Op: FocusOut}, {Op: FocusDeactivate}} {
		result, err := s.Focus(field)
		if err != nil {
			t.Fatal(err)
		}
		if field.Op == FocusTraits && result.Answer != uint32(TraitKnown) {
			t.Fatalf("traits = %+v", result)
		}
		if (field.Op == FocusActivate || field.Op == FocusDeactivate) && result.Answer != 1 {
			t.Fatalf("activation = %+v", result)
		}
	}
	events, err := s.TakeEvents()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"traits_changed", "activated", "focus_in", "focus_out", "deactivated"} {
		if !strings.Contains(string(events), `"type":"`+name+`"`) {
			t.Errorf("missing %s in %s", name, events)
		}
	}
	if empty, err := s.TakeEvents(); err != nil || string(empty) != "[]" {
		t.Fatalf("drained events = %s, %v", empty, err)
	}
	var answer uint32
	for range 10 {
		answer, err = s.TypingEffect(TypingEventOther)
		if err != nil {
			t.Fatal(err)
		}
	}
	if answer&TypingComboMask != 10 || answer&TypingTierUp == 0 || (answer&TypingStyleMask)>>TypingStyleShift != TypingStyleSparks {
		t.Fatalf("typing bits = %#x", answer)
	}
	if answer, err := s.TypingEffect(TypingEventCommit); err != nil || answer&TypingComboMask != 10 {
		t.Fatalf("commit effect = %#x, %v", answer, err)
	}
	if answer, err := s.TypingEffect(TypingEventDelete); err != nil || answer&TypingComboMask != 0 {
		t.Fatalf("delete effect = %#x, %v", answer, err)
	}
}

func TestInputG2SubsetRunsThroughTheOwner(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	if err := s.SetKeyGeometry(nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []KeyEvent{{Kind: InputKeyTouch, Codepoint: 'n'}, {Kind: InputKeyPunct, Codepoint: ','}, {Kind: InputKeyPunctASCII, Codepoint: '.'}, {Kind: InputKeyPress, Press: KeyClassOther}} {
		if _, err := s.Key(key); err != nil {
			t.Fatal(err)
		}
	}
	for op := GridKey; op <= GridHelpcodeGroup; op++ {
		if _, err := s.GridKey('a', op); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.BalancePaired("<"); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Command(InputCommandCancel); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMode(InputModeNineKey, 1); err != nil {
		t.Fatal(err)
	}
	inputType(t, s, "64")
	view := inputView(t, s)
	if _, err := s.NineKey(NineKeyChooseSpelling, view.Generation, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NineKey(NineKeySetFilter, view.Generation, 0, nil); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("reserved filter = %v", err)
	}
}

func TestInputReloadUsesTheOriginalDocumentAndNilReread(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	envelope, err := json.Marshal(doc["preferences"].(map[string]any)["doc"])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(envelope); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload([]byte{}); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("empty document = %v", err)
	}
	// doc 来源不能重读目录；nil 必须保留 NULL 与空文档的区别，错误由真实 runtime 给出。
	if err := s.Reload(nil); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("nil reread of doc source = %v", err)
	}
	inputType(t, s, "nihao")
}

// 这里模拟 ABI 的一次可重试 free 失败，验证 Go 的关闭事务；真实 scripts 存储回调失败由 P34/P36 集成后联测。
func TestInputCloseFailureKeepsTheRealHandleAndWorker(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	original := s.functions
	functions := *original
	failed := false
	functions.free = func(handle uintptr) int32 {
		if !failed {
			failed = true
			return int32(StatusStorage)
		}
		return original.free(handle)
	}
	s.functions = &functions
	if err := s.Close(); !errors.Is(err, StatusStorage) {
		t.Fatalf("first Close = %v", err)
	}
	inputType(t, s, "nihao")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.View(); !errors.Is(err, ErrClosed) {
		t.Fatalf("view after retry = %v", err)
	}
}

func TestInputAllGroupSymbolsResolveToDistinctAddresses(t *testing.T) {
	lib := testLibrary(t)
	handle, err := loadLibrary(lib.Path())
	if err != nil {
		t.Fatal(err)
	}
	_, symbols := inputGroup.table()
	if len(symbols) != 21 {
		t.Fatalf("input group has %d symbols", len(symbols))
	}
	addresses := map[uintptr]string{}
	for _, symbol := range symbols {
		address, err := lookupSymbol(handle, symbol.name)
		if err != nil || address == 0 {
			t.Fatalf("%s = %#x, %v", symbol.name, address, err)
		}
		if previous, ok := addresses[address]; ok {
			t.Errorf("%s and %s share %#x", previous, symbol.name, address)
		}
		addresses[address] = symbol.name
	}
}

func TestInputCloseSerializesWithConcurrentMethods(t *testing.T) {
	f, doc := inputFixture(t)
	s := openInput(t, f, doc)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				if _, err := s.View(); err != nil && !errors.Is(err, ErrClosed) {
					t.Error(err)
					return
				}
			}
		})
	}
	for range 4 {
		wg.Go(func() {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	select {
	case <-s.worker.done:
	default:
		t.Fatal("Close did not end the worker")
	}
}
