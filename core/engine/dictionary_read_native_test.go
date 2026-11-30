//go:build engine

package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"msime/core/dictionary/query"
)

func TestDictionaryReaderHoldsLeaseBetweenCallsAndRejectsUseAfterClose(t *testing.T) {
	selected := engineTestOpen(t, os.Getenv("MSIME_ENGINE_LIB"))
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := query.Paths{EnabledSchemes: []string{"quanpin"}}
	for i, field := range []*string{&paths.Resources, &paths.UserData, &paths.Cache, &paths.Dictionaries} {
		*field = filepath.Join(root, string(rune('a'+i)))
		if err := os.Mkdir(*field, 0700); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := selected.OpenDictionaryReader(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	request := query.ReadRequest{Operation: "personal", Kind: "quick_phrase", Limit: 10}
	for i := 0; i < 2; i++ {
		page, err := reader.Read(request)
		if err != nil || len(page.Entries) != 0 || !page.Available {
			t.Fatalf("page=%+v err=%v", page, err)
		}
		engineTestChild(t, "lease-peer", []string{"MSIME_ENGINE_TEST_USER=" + paths.UserData, "MSIME_ENGINE_TEST_DICTIONARIES=" + paths.Dictionaries, "MSIME_ENGINE_TEST_BUSY=1"})
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(request); !errors.Is(err, query.ErrRead) {
		t.Fatalf("read after close: %v", err)
	}
	engineTestChild(t, "lease-peer", []string{"MSIME_ENGINE_TEST_USER=" + paths.UserData, "MSIME_ENGINE_TEST_DICTIONARIES=" + paths.Dictionaries})
}
