// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

type callbackStore struct {
	mu                    sync.Mutex
	session               *InputSession
	reads, writes         int
	fail, refused, panics bool
	readFailure           string
	ids                   []string
	epochs                []uint64
	data                  [][]byte
	reentry               []error
	native                []int32
}

func (c *callbackStore) Read(id string) ([]byte, uint64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	c.ids = append(c.ids, id)
	c.checkReentry()
	switch c.readFailure {
	case "error":
		return nil, 0, errors.New("synthetic read failure")
	case "panic":
		panic("synthetic read panic")
	case "oversized":
		return make([]byte, 1024*1024), 17, nil
	}
	return []byte("seed"), 17, nil
}

func (c *callbackStore) checkReentry() {
	_, err := c.session.View()
	c.reentry = append(c.reentry, err, c.session.Flush(), c.session.Close(), c.session.SetScripts([]byte(`{"packs":[]}`), nil))
	var out *byte
	c.native = append(c.native, c.session.functions.viewJSON(c.session.handle, &out))
}

func (c *callbackStore) Write(id string, epoch uint64, data []byte) (StorageWriteResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes++
	c.ids = append(c.ids, id)
	c.epochs = append(c.epochs, epoch)
	c.data = append(c.data, data)
	c.checkReentry()
	if c.panics {
		panic("synthetic callback failure")
	}
	if c.fail {
		return StorageSaved, errors.New("synthetic storage failure")
	}
	if c.refused {
		return StorageRefused, nil
	}
	return StorageSaved, nil
}

func scriptPack(t *testing.T) []byte {
	t.Helper()
	module, err := os.ReadFile("testdata/storage.wasm")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(module)
	integers := make([]uint32, len(module))
	for i, b := range module {
		integers[i] = uint32(b)
	}
	return groupJSON(t, map[string]any{"packs": []any{map[string]any{
		"id": "memo", "hash": hex.EncodeToString(digest[:]), "module": integers,
		"declaration": map[string]any{"permissions": []string{"persist_data"}, "hooks": []string{"input"}, "memory_pages": 1},
		"granted":     []string{"persist_data"},
	}}})
}

func scriptInput(t *testing.T) (*InputSession, *callbackStore) {
	return scriptInputWith(t, "")
}

func scriptInputWith(t *testing.T, readFailure string) (*InputSession, *callbackStore) {
	t.Helper()
	f, document := groupFixture(t)
	previous, err := f.lib.EnableScripts(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.lib.EnableScripts(previous); err != nil {
			t.Error(err)
		}
	})
	s := openInput(t, f, document)
	store := &callbackStore{session: s, readFailure: readFailure}
	// 失败断言也必须让后续 Close 能写回，避免测试留下 owner 线程。
	t.Cleanup(func() { store.mu.Lock(); store.fail, store.panics = false, false; store.mu.Unlock() })
	if err := s.SetScripts(scriptPack(t), store); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMode(InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Focus(Field{Op: FocusTraits, Traits: TraitKnown}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Focus(Field{Op: FocusIn}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		inputType(t, s, "n")
		if err := s.Flush(); err != nil {
			t.Fatal(err)
		}
		store.mu.Lock()
		ready := store.writes > 0
		store.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("real WASM compilation did not become ready")
		}
		if _, err := s.Command(InputCommandCancel); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return s, store
}

func TestScriptStorageReadFailuresUseEmptyEpochZeroStorage(t *testing.T) {
	for _, failure := range []string{"error", "panic", "oversized"} {
		t.Run(failure, func(t *testing.T) {
			s, store := scriptInputWith(t, failure)
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			// 后台编译可能在 readiness 循环的不同输入间完成；只允许追加的 x，不允许宿主失败读出的 seed 或非零 epoch。
			if store.reads != 1 || len(store.data) != 1 || len(store.data[0]) == 0 || len(bytes.Trim(store.data[0], "x")) != 0 || store.epochs[0] != 0 {
				t.Fatalf("read failure: reads=%d data=%q epochs=%v", store.reads, store.data, store.epochs)
			}
		})
	}
}

func TestScriptsFeatureOffKeepsTheFormalABI(t *testing.T) {
	if os.Getenv("MSIME_EXPECT_SCRIPTS_OFF") != "1" {
		t.Skip("separate feature-off library gate")
	}
	f, doc := groupFixture(t)
	if _, err := f.lib.EnableScripts(true); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("feature-off switch = %v", err)
	}
	s := openInput(t, f, doc)
	if err := s.SetScripts([]byte(`{"packs":[]}`), nil); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("feature-off scripts = %v", err)
	}
	if err := s.SetTables([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}

func assertStorageCallbacks(t *testing.T, c *callbackStore) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reads != 1 || c.writes == 0 {
		t.Fatalf("reads=%d writes=%d", c.reads, c.writes)
	}
	for _, id := range c.ids {
		if id != "memo" {
			t.Errorf("plugin ID %q", id)
		}
	}
	for _, epoch := range c.epochs {
		if epoch != 17 {
			t.Errorf("epoch %d", epoch)
		}
	}
	for _, data := range c.data {
		if !bytes.HasPrefix(data, []byte("seedx")) || len(bytes.Trim(data[4:], "x")) != 0 {
			t.Errorf("retained write = %q", data)
		}
	}
	for _, err := range c.reentry {
		if !errors.Is(err, StatusBusy) {
			t.Errorf("public callback reentry = %v", err)
		}
	}
	for _, status := range c.native {
		if status != int32(StatusBusy) {
			t.Errorf("native owner reentry = %d", status)
		}
	}
}

func TestScriptStorageOwnerFlushAndRefusal(t *testing.T) {
	s, store := scriptInput(t)
	inputType(t, s, "i")
	store.mu.Lock()
	before := store.writes
	store.refused = true
	store.mu.Unlock()
	if err := s.lib.FlushAll(); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	afterForeign := store.writes
	store.mu.Unlock()
	if afterForeign != before {
		t.Fatal("foreign flush executed an owner callback")
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	after := store.writes
	store.mu.Unlock()
	if after != before+1 {
		t.Fatalf("refused buffer retried: %d -> %d", before, after)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertStorageCallbacks(t, store)
}

func TestScriptStorageFailedCloseRetainsOwnerAndContext(t *testing.T) {
	for _, panics := range []bool{false, true} {
		t.Run(map[bool]string{false: "error", true: "panic"}[panics], func(t *testing.T) {
			s, store := scriptInput(t)
			inputType(t, s, "i")
			store.mu.Lock()
			store.fail, store.panics = !panics, panics
			store.mu.Unlock()
			binding, err := workerCall(s.worker, func() *scriptBinding { return s.scripts })
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); !errors.Is(err, StatusStorage) {
				t.Fatalf("failed close = %v", err)
			}
			if lookupScriptStorage(binding.id) != binding {
				t.Fatal("failed close discarded its context")
			}
			if _, err := s.View(); !errors.Is(err, StatusStorage) {
				t.Fatalf("closing view = %v", err)
			}
			store.mu.Lock()
			store.fail, store.panics = false, false
			store.mu.Unlock()
			if err := s.Flush(); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if lookupScriptStorage(binding.id) != nil {
				t.Fatal("successful close retained context")
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			assertStorageCallbacks(t, store)
		})
	}
}

func TestScriptStorageReplacementFailureKeepsOldBinding(t *testing.T) {
	s, old := scriptInput(t)
	inputType(t, s, "i")
	old.mu.Lock()
	old.fail = true
	old.mu.Unlock()
	binding, err := workerCall(s.worker, func() *scriptBinding { return s.scripts })
	if err != nil {
		t.Fatal(err)
	}
	next := &callbackStore{session: s}
	scriptStorageRegistry.RLock()
	registered := len(scriptStorageRegistry.bindings)
	scriptStorageRegistry.RUnlock()
	if err := s.SetScripts(scriptPack(t), next); !errors.Is(err, StatusStorage) {
		t.Fatalf("replacement = %v", err)
	}
	if lookupScriptStorage(binding.id) != binding {
		t.Fatal("replacement discarded old context")
	}
	if next.reads != 0 {
		t.Fatal("failed replacement called new storage")
	}
	scriptStorageRegistry.RLock()
	afterFailure := len(scriptStorageRegistry.bindings)
	scriptStorageRegistry.RUnlock()
	if afterFailure != registered {
		t.Fatal("failed replacement leaked a candidate context")
	}
	old.mu.Lock()
	old.fail = false
	old.mu.Unlock()
	if err := s.SetScripts(scriptPack(t), next); err != nil {
		t.Fatal(err)
	}
	if lookupScriptStorage(binding.id) != nil {
		t.Fatal("successful replacement retained old context")
	}
	if next.reads != 1 {
		t.Fatalf("replacement reads = %d", next.reads)
	}
	if err := s.SetScripts([]byte(`{"packs":[]}`), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.View(); err != nil {
		t.Fatal(err)
	}
	assertStorageCallbacks(t, old)
}

// JSON 整数字节数组必须保留原始二进制；Base64 是标准库对 []byte 的另一种编码，正式 ABI 会拒绝它。
func TestScriptPackContainsBinaryArray(t *testing.T) {
	var pack struct{ Packs []struct{ Module []uint32 } }
	if err := json.Unmarshal(scriptPack(t), &pack); err != nil {
		t.Fatal(err)
	}
	if len(pack.Packs) != 1 || len(pack.Packs[0].Module) < 8 || pack.Packs[0].Module[1] != 97 {
		t.Fatal("not a WASM binary array")
	}
}
