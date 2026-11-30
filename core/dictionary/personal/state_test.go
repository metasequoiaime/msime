package personal

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
)

func TestStoreEnqueueImportWritesCompatibleState(t *testing.T) {
	root := filepath.Join(t.TempDir(), "PersonalDictionary")
	store := New(root)
	words := []Word{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10000}}
	if err := store.EnqueueImport(words, "collections-synthetic"); err != nil {
		t.Fatal(err)
	}
	state, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Requests) != 1 || state.Requests[0].Status != "pending" || state.Requests[0].ID != "collections-synthetic-0" {
		t.Fatalf("state = %#v", state)
	}
	data, err := os.ReadFile(filepath.Join(root, "sync.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded State
	if err := sjson.Unmarshal(data, &decoded); err != nil || !validState(decoded) {
		t.Fatalf("sync.json = %s, err=%v", data, err)
	}
}

func TestStoreEnqueueImportRejectsCapacityAndConflicts(t *testing.T) {
	root := filepath.Join(t.TempDir(), "PersonalDictionary")
	store := New(root)
	words := make([]Word, maxActiveRequests)
	for index := range words {
		words[index] = Word{Kind: "english", Key: "word" + string(rune('a'+index%26)) + string(rune('a'+index/26)), Value: "词", Weight: 1}
	}
	if err := store.EnqueueImport(words, "batch"); err != nil {
		t.Fatal(err)
	}
	if err := store.EnqueueImport([]Word{{Kind: "pinyin", Key: "ni", Value: "你", Weight: 1}}, "next"); err != ErrTooMany {
		t.Fatalf("capacity error = %v", err)
	}
	conflictStore := New(filepath.Join(t.TempDir(), "PersonalDictionary"))
	if err := conflictStore.EnqueueImport([]Word{{Kind: "english", Key: "worda", Value: "词", Weight: 1}}, "first"); err != nil {
		t.Fatal(err)
	}
	if err := conflictStore.EnqueueImport([]Word{{Kind: "english", Key: "worda", Value: "词", Weight: 1}}, "conflict"); err != ErrConflict {
		t.Fatalf("conflict error = %v", err)
	}
}

func TestStoreReadsLegacyDigitQuickPhraseCode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "PersonalDictionary")
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("unexpected directory state: %v", err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"version":1,"requests":[{"id":"legacy-1","replacement":{"kind":"quickPhrase","key":"a1","value":"合成","weight":1},"status":"pending"}],"entries":[],"hasMore":false,"pageOffset":0,"requestedPageOffset":0,"refreshId":"legacy-refresh"}`)
	if err := os.WriteFile(filepath.Join(root, "sync.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(root).Read(); err != nil {
		t.Fatal(err)
	}
}

func TestStoreAcknowledgesAlreadyPresentReceipts(t *testing.T) {
	root := filepath.Join(t.TempDir(), "PersonalDictionary")
	store := New(root)
	if err := store.EnqueueImport([]Word{{Kind: "pinyin", Key: "ni", Value: "你", Weight: 1}}, "request"); err != nil {
		t.Fatal(err)
	}
	state, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	state.AlreadyPresent = []string{"pinyin:2:ni你", "pinyin:2:ha好"}
	data, err := sjson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sync.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.AcknowledgeAlreadyPresent(map[string]struct{}{"pinyin:2:ni你": {}}); err != nil {
		t.Fatal(err)
	}
	state, err = store.Read()
	if err != nil || len(state.AlreadyPresent) != 1 || state.AlreadyPresent[0] != "pinyin:2:ha好" {
		t.Fatalf("state = %#v, err=%v", state, err)
	}
}
