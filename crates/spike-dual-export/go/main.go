// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Command roundtrip is the WP0-D check that one library built from crates/spike-dual-export serves both symbol sets from one engine. It opens the library with engine-go, types "nihao" and commits 你好 through the msime_engine_* functions, then reaches the same engine through the library's own msime_client_spike_* functions: the key_char address they call is the exported one, a session made through msime_engine_session_new accepts keys through msime_client_spike_key_char, and the thread-local error that call leaves is the one msime_engine_last_error reads.
//
//	go run . -lib /abs/path/libspike_dual_export.dylib
//
// It builds the fixture dictionary with python3 ../../engine-capi/tests/fixture/make_fixture.py into a fresh temporary directory, removed on exit, and exits non-zero on the first failed check. Where no python3 runs beside the program (a Windows binary under Wine), -prebuilt names a directory make_fixture.py already filled, which is copied into the temporary directory instead.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	msimeengine "msime/engine-go"
)

func main() {
	libPath := flag.String("lib", "", "absolute path of the spike library (libspike_dual_export.dylib, .so or spike_dual_export.dll)")
	fixture := flag.String("fixture", filepath.Join("..", "..", "engine-capi", "tests", "fixture", "make_fixture.py"), "make_fixture.py of engine-capi")
	prebuilt := flag.String("prebuilt", "", "a directory make_fixture.py already filled, copied instead of running python3")
	flag.Parse()
	if err := run(*libPath, *fixture, *prebuilt); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("PASS")
}

func run(libPath, fixture, prebuilt string) error {
	root, err := os.MkdirTemp("", "spike-dual-export-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	resources := filepath.Join(root, "resources")
	if prebuilt != "" {
		if err := os.CopyFS(resources, os.DirFS(prebuilt)); err != nil {
			return fmt.Errorf("copy the prebuilt fixture %s: %w", prebuilt, err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, "python3", fixture, resources).CombinedOutput(); err != nil {
			return fmt.Errorf("python3 %s: %v\n%s", fixture, err, output)
		}
	}

	lib, err := msimeengine.Open(libPath)
	if err != nil {
		return err
	}
	fmt.Printf("engine-go opened %s: abi %#x, version %s\n", lib.Path(), lib.ABIVersion(), lib.Version())
	paths := msimeengine.Paths{Resources: resources, UserData: filepath.Join(root, "user"), Cache: filepath.Join(root, "cache")}
	if paths.Dictionaries, err = lib.PrepareRuntime(paths, "fixture"); err != nil {
		return err
	}
	session, err := lib.NewSession(msimeengine.Options{Paths: paths, Scheme: "quanpin"})
	if err != nil {
		return err
	}
	defer func() {
		_ = session.Close()
		_ = lib.FlushLearning(msimeengine.FlushStopThread)
		_ = lib.CloseDatabases()
	}()

	// 1. The key_char round trip through engine-go alone.
	for _, key := range []byte("nihao") {
		result, err := session.KeyChar(key, 0)
		if err != nil {
			return err
		}
		if !result.Handled {
			return fmt.Errorf("key %q was not handled", key)
		}
	}
	state, err := session.State()
	if err != nil {
		return err
	}
	page, err := session.Candidates(state.Revision, 0, 5)
	if err != nil {
		return err
	}
	if state.EditingText != "nihao" || len(page) == 0 || page[0].Word != "你好" {
		return fmt.Errorf("after nihao: editing %q, candidates %v", state.EditingText, page)
	}
	committed, err := session.Select(state.Revision, 0)
	if err != nil {
		return err
	}
	if !committed.HasCommit || committed.Commit != "你好" {
		return fmt.Errorf("select committed %+v", committed)
	}
	fmt.Printf("engine-go key_char round trip: typed nihao, preedit %q, first candidate %q, select committed %q\n", state.Preedit, page[0].Word, committed.Commit)

	// 2. The library's own symbol set, looked up through a second load of the same file.
	handle, err := openAgain(libPath)
	if err != nil {
		return fmt.Errorf("load %s again: %w", libPath, err)
	}
	var (
		clientABI       func() uint32
		clientKeyCharFn func() uintptr
		clientKeyChar   func(session uintptr, character uint8, flags uint32, result unsafe.Pointer) int32
		engineLastError func() *byte
		exportedKeyChar uintptr
		bindings        = []struct {
			name string
			fptr any
		}{
			{"msime_client_spike_engine_abi_version", &clientABI},
			{"msime_client_spike_engine_key_char_address", &clientKeyCharFn},
			{"msime_client_spike_key_char", &clientKeyChar},
			{"msime_engine_last_error", &engineLastError},
		}
	)
	for _, b := range bindings {
		address, err := symbol(handle, b.name)
		if err != nil {
			return fmt.Errorf("symbol %s: %w", b.name, err)
		}
		purego.RegisterFunc(b.fptr, address)
	}
	if exportedKeyChar, err = symbol(handle, "msime_engine_key_char"); err != nil {
		return fmt.Errorf("symbol msime_engine_key_char: %w", err)
	}
	if got := clientABI(); got != lib.ABIVersion() {
		return fmt.Errorf("msime_client_spike_engine_abi_version %#x, msime_engine_abi_version %#x", got, lib.ABIVersion())
	}
	internal := clientKeyCharFn()
	fmt.Printf("msime_engine_key_char: exported at %#x, called by the client code at %#x\n", exportedKeyChar, internal)
	if internal != exportedKeyChar {
		return fmt.Errorf("the client code calls a different msime_engine_key_char (%#x) from the exported one (%#x)", internal, exportedKeyChar)
	}

	// 3. A session made through msime_engine_session_new, driven through msime_client_spike_key_char. engine-go keeps the handle unexported; reading it is enough for this check.
	sessionHandle := uintptr(reflect.ValueOf(session).Elem().FieldByName("handle").Uint())
	for _, key := range []byte("ma") {
		if status := clientKeyChar(sessionHandle, key, 0, nil); status != 0 {
			return fmt.Errorf("msime_client_spike_key_char(%q) returned %d", key, status)
		}
	}
	after, err := session.State()
	if err != nil {
		return err
	}
	if after.EditingText != "ma" {
		return fmt.Errorf("after ma through the client symbols, engine-go reads editing text %q", after.EditingText)
	}
	fmt.Printf("msime_client_spike_key_char typed \"ma\" into the engine-go session; msime_engine_state_get reads editing text %q\n", after.EditingText)

	// 4. The thread-local last error: set by a call through the client symbols, read through the engine symbols on the same thread.
	runtime.LockOSThread()
	status := clientKeyChar(sessionHandle, 0x01, 0, nil)
	message := cString(engineLastError())
	runtime.UnlockOSThread()
	const want = "key_char takes one printable ASCII character or Tab"
	if status != int32(msimeengine.StatusInvalidArgument) || !strings.Contains(message, want) {
		return fmt.Errorf("msime_client_spike_key_char(0x01) returned %d, msime_engine_last_error %q", status, message)
	}
	fmt.Printf("msime_client_spike_key_char(0x01) returned %d; msime_engine_last_error on the same thread: %q\n", status, message)
	return nil
}

// cString copies a NUL-terminated string the library lends.
func cString(text *byte) string {
	if text == nil {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(text), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(text, n))
}
