// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build msime_engine_lib

package msimeengine

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// Tests that need the C library carry the build tag msime_engine_lib and get it from testLibrary, which fails the test instead of skipping it when the library is not there, so a run with the tag proves the tests ran. The tests of engine_test.go predate the tag and keep their skip.

// testLibrary is the process's Library for a msime_engine_lib test: in the purego variant the library at MSIME_ENGINE_LIB, which must be set; in the static variant the test binary itself (os.Executable()), which the library is linked into.
func testLibrary(t *testing.T) *Library {
	t.Helper()
	var path string
	if staticVariant {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		path = executable
	} else {
		path = os.Getenv("MSIME_ENGINE_LIB")
		if path == "" {
			t.Fatal("MSIME_ENGINE_LIB is not set: build the library unstripped (CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi; a stripped dev build is rejected by dyld on macOS) and set MSIME_ENGINE_LIB to the absolute path of target/debug/libmsime_engine_capi.dylib (.so on Linux, msime_engine_capi.dll on Windows)")
		}
	}
	// One Library per process, shared with library() of engine_test.go.
	libraryOnce.Do(func() { sharedLib, sharedLibErr = Open(path) })
	if sharedLibErr != nil {
		t.Fatal(sharedLibErr)
	}
	if sharedLib.Path() != path {
		t.Fatalf("the process's Library was opened from %s, this test needs %s", sharedLib.Path(), path)
	}
	return sharedLib
}

func TestTestLibraryOpensTheEngine(t *testing.T) {
	lib := testLibrary(t)
	if major, minor := lib.ABIVersion()>>16, lib.ABIVersion()&0xffff; major != ABIMajor || minor < ABIMinor {
		t.Errorf("library has ABI %d.%d, the binding needs %d.%d", major, minor, ABIMajor, ABIMinor)
	}
	if lib.Version() == "" {
		t.Error("msime_engine_version is empty")
	}
}

// versionTable is a group table for the tests below, made of an ABI 1.1 function so that every library has it.
type versionTable struct {
	version func() string
}

func versionGroup(name string, minor uint32, index int, symbol string) *group {
	return &group{name: name, minor: minor, index: index, table: func() (any, []groupSymbol) {
		table := &versionTable{}
		return table, []groupSymbol{{symbol, &table.version}}
	}}
}

func TestOpenBindsTheGroupsTheLibraryHas(t *testing.T) {
	lib := testLibrary(t)
	minor := lib.ABIVersion() & 0xffff
	present := versionGroup("present", minor, 0, "msime_engine_version")
	// A group the library is too old for is not bound at all, so its symbols need not exist.
	newer := versionGroup("newer", minor+1, 1, "msime_engine_function_of_a_later_abi")
	opened, err := open(lib.Path(), []*group{present, newer})
	if err != nil {
		t.Fatal(err)
	}

	table, err := groupTable[*versionTable](opened, present, "msime_engine_version")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := table.version(), lib.Version(); got != want {
		t.Errorf("the group's msime_engine_version = %q, want %q", got, want)
	}

	_, err = groupTable[*versionTable](opened, newer, "msime_engine_function_of_a_later_abi")
	if !errors.Is(err, StatusUnsupported) {
		t.Fatalf("a group newer than the library = %v, want StatusUnsupported", err)
	}
	var engineErr *Error
	if !errors.As(err, &engineErr) || engineErr.Function != "msime_engine_function_of_a_later_abi" || !strings.Contains(engineErr.Message, "newer") {
		t.Errorf("error %v does not name the function and the group", err)
	}

	// A group registered after the Library was opened has no slot in it.
	late := versionGroup("late", 0, 5, "msime_engine_version")
	if _, err := groupTable[*versionTable](opened, late, "msime_engine_version"); !errors.Is(err, StatusUnsupported) {
		t.Errorf("a group the Library was not opened with = %v, want StatusUnsupported", err)
	}
}

func TestOpenFailsWhenAGroupTheLibraryShouldHaveIsMissing(t *testing.T) {
	lib := testLibrary(t)
	missing := versionGroup("missing", lib.ABIVersion()&0xffff, 0, "msime_engine_function_that_does_not_exist")
	if _, err := open(lib.Path(), []*group{missing}); err == nil || !strings.Contains(err.Error(), "msime_engine_function_that_does_not_exist") {
		t.Fatalf("open with a missing group function = %v, want an error naming it", err)
	}
}

// msime_engine_last_error is thread-local: a failing call and the read of its message made as two separate calls on one worker see the same thread, which is what thread-affine handles rely on.
func TestWorkerKeepsTheLibraryOnOneThread(t *testing.T) {
	lib := testLibrary(t)
	w := newWorker()
	status, err := workerCall(w, func() int32 { return lib.flushLearning(0x80) })
	if err != nil {
		t.Fatal(err)
	}
	if Status(status) != StatusUnsupported {
		t.Fatalf("msime_engine_flush_learning(0x80) = %s, want unsupported", Status(status))
	}
	for range 10 {
		message, err := workerCall(w, lib.lastError)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(message, "unknown flush flags 0x80") {
			t.Fatalf("msime_engine_last_error on the worker = %q, want the failed flush's message", message)
		}
	}
	var final string
	if err := w.close(func() { final = lib.lastError() }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(final, "unknown flush flags 0x80") {
		t.Errorf("msime_engine_last_error in the final call = %q, want the failed flush's message", final)
	}
}
