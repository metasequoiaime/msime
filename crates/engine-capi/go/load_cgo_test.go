// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build cgo && (msime_engine_static || ios)

package msimeengine

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// In the static variant the library is linked into the test binary (CGO_LDFLAGS=-L<directory of libmsime_engine.a or libmsime_engine.so>), so every test of the package runs against it: MSIME_ENGINE_LIB is set to the test binary, the image the functions live in, which is what Open's path names in this variant.
func TestMain(m *testing.M) {
	executable, err := os.Executable()
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("MSIME_ENGINE_LIB", executable); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// headerFunctions 列出正式头文件声明的全部函数；包含原 v1 的 38 项与 ABI 1.2 的 44 项。
func headerFunctions(t *testing.T) []string {
	t.Helper()
	header, err := os.ReadFile(filepath.Join("..", "include", "msime_engine.h"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, match := range regexp.MustCompile(`\b(msime_engine_[a-z_0-9]+)\(`).FindAllSubmatch(header, -1) {
		names = append(names, string(match[1]))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func TestStaticLookupResolvesEveryHeaderFunction(t *testing.T) {
	names := headerFunctions(t)
	if len(names) != 82 {
		t.Fatalf("the header declares %d functions, the binding is written for 82: %v", len(names), names)
	}
	handle, err := loadLibrary(os.Getenv("MSIME_ENGINE_LIB"))
	if err != nil {
		t.Fatal(err)
	}
	addresses := map[uintptr]string{}
	for _, name := range names {
		address, err := lookupSymbol(handle, name)
		if err != nil {
			t.Errorf("lookupSymbol(%s): %v", name, err)
			continue
		}
		if address == 0 {
			t.Errorf("lookupSymbol(%s) = 0", name)
			continue
		}
		if other, ok := addresses[address]; ok {
			t.Errorf("%s and %s resolve to the same address %#x", name, other, address)
		}
		addresses[address] = name
	}
}

func TestStaticLookupRefusesUnknownNamesAndHandles(t *testing.T) {
	handle, err := loadLibrary(os.Getenv("MSIME_ENGINE_LIB"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "msime_engine_", "msime_engine_abi_version_", "msime_engine_abi_versio", "msime_client_call"} {
		if address, err := lookupSymbol(handle, name); err == nil {
			t.Errorf("lookupSymbol(%q) = %#x, want an error", name, address)
		}
	}
	if _, err := lookupSymbol(handle+1, "msime_engine_abi_version"); err == nil {
		t.Error("lookupSymbol accepted a handle loadLibrary did not return")
	}
}

func TestStaticOpenNamesTheLinkedImage(t *testing.T) {
	if _, err := Open("libmsime_engine.a"); err == nil {
		t.Error("Open accepted a relative path")
	}
	lib := library(t)
	if lib.Path() != os.Getenv("MSIME_ENGINE_LIB") {
		t.Errorf("Path() = %q, want the test binary %q", lib.Path(), os.Getenv("MSIME_ENGINE_LIB"))
	}
	if major, minor := lib.ABIVersion()>>16, lib.ABIVersion()&0xffff; major != ABIMajor || minor < ABIMinor {
		t.Errorf("linked library has ABI %d.%d, the binding needs %d.%d", major, minor, ABIMajor, ABIMinor)
	}
	if lib.Version() == "" {
		t.Error("msime_engine_version is empty")
	}
}
