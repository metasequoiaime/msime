//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"errors"
	"unsafe"
)

// maxEnvelope bounds the scan for a returned C string's terminator. The largest documented value (an ai_skin_generate result) is near 30 MiB, so 256 MiB only stops a runaway scan over memory that is not a C string.
const maxEnvelope = 256 << 20

// takeCString copies the NUL-terminated string p into Go memory and releases p with free at once, so no C memory outlives the call. A nil p means the library failed to allocate its reply.
func takeCString(p *byte, free func(*byte)) ([]byte, error) {
	if p == nil {
		return nil, errors.New("rust: host library returned a null envelope")
	}
	defer free(p)
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
		if n > maxEnvelope {
			return nil, errors.New("rust: host library returned an unterminated envelope")
		}
	}
	return []byte(unsafe.String(p, n)), nil
}

// bytesArg returns the pointer and length a (ptr, len) C parameter takes for b: nil and 0 for an empty buffer, which the contract reads as null.
func bytesArg(b []byte) (*byte, uintptr) {
	if len(b) == 0 {
		return nil, 0
	}
	return unsafe.SliceData(b), uintptr(len(b))
}
