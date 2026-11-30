// Package ipc is a throwaway spike of the core-ipc/v1 transport (design section 3.5): a u32 little-endian length prefix followed by UTF-8 JSON, served over a Unix stream socket on macOS and Linux and a named pipe on Windows, with the peer's uid or SID checked on every accepted connection.
package ipc

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxFrame is the largest frame body core-ipc/v1 accepts; larger content travels as a path.
const MaxFrame = 1 << 20

// ErrFrameTooLarge is returned when a peer announces or a caller builds a frame over MaxFrame.
var ErrFrameTooLarge = errors.New("ipc: frame exceeds 1 MiB")

// Request is the client-to-core frame.
type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Reply carries a wire v1 envelope back for one request.
type Reply struct {
	ID       uint64   `json:"id"`
	Envelope Envelope `json:"envelope"`
}

// Envelope matches the wire v1 envelope produced by crates/host-api: {"ok":true,"value":...} or {"ok":false,"error":code}.
type Envelope struct {
	OK    bool   `json:"ok"`
	Value any    `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

// ReadFrame reads one length-prefixed frame body. It rejects an oversized length before allocating.
func ReadFrame(r io.Reader, buf []byte) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(header[:])
	if n > MaxFrame {
		return nil, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, n)
	}
	if cap(buf) < int(n) {
		buf = make([]byte, n)
	}
	buf = buf[:n]
	if _, err := io.ReadFull(r, buf); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return buf, nil
}

// AppendFrame appends the length prefix and body to dst so the frame goes out in one write.
func AppendFrame(dst, body []byte) ([]byte, error) {
	if len(body) > MaxFrame {
		return dst, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, len(body))
	}
	dst = binary.LittleEndian.AppendUint32(dst, uint32(len(body)))
	return append(dst, body...), nil
}
