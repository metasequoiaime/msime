//go:build ios

package rust

/*
#cgo CFLAGS: -I${SRCDIR}/../../../../crates/host-api/include
#include <stdlib.h>
#include <string.h>
#include "msime_client.h"

// The generic dispatch entry of wire contract v1. msime_client.h declares it too once the dispatch section is appended; repeating the prototype here keeps this file compiling against older headers and turns any drift from the contract into a conflicting-types error.
char *msime_client_call(const uint8_t *method, size_t method_length, const uint8_t *params, size_t params_length);
*/
import "C"

import (
	"context"
	"errors"
	"sync/atomic"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// cgoTransport calls msime_client_call directly. The symbols stay undefined in the Go c-archive and are resolved when MSIMEApp links libmsime_host_api.a, so exactly one copy of the Rust core is in the app.
type cgoTransport struct {
	closed atomic.Bool
}

func (t *cgoTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.closed.Load() {
		return nil, ErrClosed
	}
	m := C.CBytes([]byte(method))
	defer C.free(m)
	var p unsafe.Pointer
	if len(params) > 0 {
		p = C.CBytes(params)
		defer C.free(p)
	}
	out := C.msime_client_call((*C.uint8_t)(m), C.size_t(len(method)), (*C.uint8_t)(p), C.size_t(len(params)))
	if out == nil {
		return nil, errors.New("rust: msime_client_call returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

func (t *cgoTransport) Close() error {
	t.closed.Store(true)
	return nil
}

// platformTransport is the iOS transport: cgo into the app's statically linked Rust core.
func platformTransport(hostenv.Env, *core.Scope) (Transport, error) {
	return &cgoTransport{}, nil
}
