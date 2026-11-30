//go:build hostlib && ((darwin && !ios) || (linux && !android))

package crosslang_test

// The same-process scenarios: core/prefs from goroutines against libmsime_host_api loaded into this process with purego and called through msime_client_call from other goroutines, as the settings process holds a Go and a Rust writer of preferences.json at once. From the repository root:
//
//	rbuild --pull target/debug/libmsime_host_api.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-api --features dispatch-test
//	MSIME_HOST_LIBRARY=$PWD/target/debug/libmsime_host_api.dylib GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags hostlib -race -run '^TestCrosslangHostlib' ./core/prefs/crosslang/
//
// On Linux: rbuild sh scripts/go-core-linux-docker.sh --oracle host-api-lib -- go test -tags hostlib -race ./core/prefs/crosslang/
//
// The library is loaded once per process and never unloaded. Windows is not built here: its run needs the user's machine. With the tag and without MSIME_HOST_LIBRARY the tests fail rather than skip.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// crosslangMaxEnvelope bounds the scan for the terminating NUL of an envelope.
const crosslangMaxEnvelope = 256 << 20

// crosslangLibrary is libmsime_host_api with msime_client_call and msime_client_string_free bound. Both return or take *byte rather than uintptr, so no uintptr is ever turned back into a pointer.
type crosslangLibrary struct {
	clientCall func(method *byte, methodLength uintptr, params *byte, paramsLength uintptr) *byte
	stringFree func(*byte)
}

var crosslangLoaded struct {
	once    sync.Once
	library *crosslangLibrary
	err     error
}

func crosslangOpenLibrary(t *testing.T) *crosslangLibrary {
	t.Helper()
	path := os.Getenv("MSIME_HOST_LIBRARY")
	if path == "" || !filepath.IsAbs(path) {
		t.Fatal("MSIME_HOST_LIBRARY must be the absolute path of a libmsime_host_api built with --features dispatch-test")
	}
	crosslangLoaded.once.Do(func() {
		crosslangLoaded.library, crosslangLoaded.err = crosslangLoadLibrary(path)
	})
	if crosslangLoaded.err != nil {
		t.Fatal(crosslangLoaded.err)
	}
	return crosslangLoaded.library
}

// crosslangLoadLibrary dlopens path with RTLD_NOW|RTLD_LOCAL and binds the two exports.
func crosslangLoadLibrary(path string) (*crosslangLibrary, error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("dlopen %s: %w", path, err)
	}
	library := &crosslangLibrary{}
	for _, bound := range []struct {
		function any
		name     string
	}{
		{&library.clientCall, "msime_client_call"},
		{&library.stringFree, "msime_client_string_free"},
	} {
		address, err := purego.Dlsym(handle, bound.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", bound.name, err)
		}
		purego.RegisterFunc(bound.function, address)
	}
	return library, nil
}

// crosslangBytes is the (pointer, length) pair a C buffer parameter takes for data; nil and 0 for none.
func crosslangBytes(data []byte) (*byte, uintptr) {
	if len(data) == 0 {
		return nil, 0
	}
	return unsafe.SliceData(data), uintptr(len(data))
}

// call is msime_client_call on the calling goroutine's thread; the envelope is copied out and released with msime_client_string_free.
func (l *crosslangLibrary) call(method string, params []byte) (crosslangEnvelope, error) {
	name := []byte(method)
	namePointer, nameLength := crosslangBytes(name)
	paramsPointer, paramsLength := crosslangBytes(params)
	out := l.clientCall(namePointer, nameLength, paramsPointer, paramsLength)
	runtime.KeepAlive(name)
	runtime.KeepAlive(params)
	if out == nil {
		return crosslangEnvelope{}, errors.New("msime_client_call returned null")
	}
	defer l.stringFree(out)
	length := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(out), length)) != 0 {
		length++
		if length > crosslangMaxEnvelope {
			return crosslangEnvelope{}, errors.New("msime_client_call returned an unterminated envelope")
		}
	}
	return crosslangDecodeEnvelope([]byte(unsafe.String(out, length)))
}

func TestCrosslangHostlibCompareAndSwap(t *testing.T) {
	crosslangCompareAndSwap(t, crosslangOpenLibrary(t))
}

func TestCrosslangHostlibExclusion(t *testing.T) {
	crosslangExclusion(t, crosslangOpenLibrary(t))
}

func TestCrosslangHostlibClipboardCaptures(t *testing.T) {
	crosslangClipboardCaptures(t, crosslangOpenLibrary(t))
}

func TestCrosslangHostlibClipboardAgainstSaves(t *testing.T) {
	crosslangClipboardAgainstSaves(t, crosslangOpenLibrary(t))
}
