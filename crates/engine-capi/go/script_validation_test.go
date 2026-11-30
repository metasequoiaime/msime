// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestScriptValidationOlderABIDoesNotAcceptModule(t *testing.T) {
	old := &Library{path: "synthetic-old", abi: 1<<16 | 14}
	issue, err := old.ValidateScriptModule(nil, ScriptDeclaration{Hooks: []string{"commit"}, MemoryPages: 1})
	if issue != nil || !errors.Is(err, StatusUnsupported) {
		t.Fatalf("old ABI validation = %#v, %v", issue, err)
	}
}

func TestScriptValidationRealLibrary(t *testing.T) {
	lib := library(t)
	module, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "script-validation-trap-init.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	declaration := ScriptDeclaration{Hooks: []string{"commit"}, MemoryPages: 1}
	issue, err := lib.ValidateScriptModule(module, declaration)
	if errors.Is(err, StatusUnsupported) {
		if os.Getenv("MSIME_REQUIRE_SCRIPT_VALIDATION") == "1" {
			t.Fatal("real validation was required but unavailable")
		}
		t.Skip("库没有 ABI 1.15 桌面脚本校验")
	}
	if err != nil || issue != nil {
		t.Fatalf("trap-on-init module should validate without running: %#v, %v", issue, err)
	}
	for _, tc := range []struct {
		module []byte
		pages  uint32
		reason string
	}{
		{nil, 1, "not_binary"}, {[]byte("(module)"), 1, "not_binary"},
		{make([]byte, 256*1024+1), 1, "too_large"},
		{module, 0, "memory_pages"}, {module, 65, "memory_pages"},
		{[]byte{0, 'a', 's', 'm', 1, 0, 0, 0}, 1, "missing_memory"},
	} {
		declaration.MemoryPages = tc.pages
		issue, err := lib.ValidateScriptModule(tc.module, declaration)
		if err != nil || issue == nil || issue.Reason != tc.reason || issue.Detail == "" {
			t.Fatalf("validation reason %s: %#v, %v", tc.reason, issue, err)
		}
	}
	declaration.MemoryPages = 1
	declaration.Permissions = []string{"future"}
	if issue, err := lib.ValidateScriptModule(module, declaration); issue != nil || !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("unknown capability: %#v, %v", issue, err)
	}
	declaration.Permissions = nil
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for range 10 {
				if issue, err := lib.ValidateScriptModule(module, declaration); err != nil || issue != nil {
					t.Errorf("concurrent validation: %#v, %v", issue, err)
				}
			}
		})
	}
	workers.Wait()
}
