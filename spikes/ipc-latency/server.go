package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"sync/atomic"
)

// Describe is what dispatch.describe answers; a client refuses a core that does not report abi 3 and dispatch 1.
type Describe struct {
	ABI      int      `json:"abi"`
	Dispatch int      `json:"dispatch"`
	Methods  []string `json:"methods"`
}

// EchoParams is the params object of the spike's echo method.
type EchoParams struct {
	Data string `json:"data"`
}

// Server answers dispatch.describe and echo on every connection whose peer identity equals Allowed.
type Server struct {
	// Allowed is the only peer identity served: the decimal effective uid on macOS and Linux, the user SID string on Windows.
	Allowed string

	rejected atomic.Int64
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
	closed   bool
	wg       sync.WaitGroup
}

// Rejected reports how many connections were closed because the peer was not Allowed or its identity could not be read.
func (s *Server) Rejected() int64 { return s.rejected.Load() }

// Serve accepts connections until l is closed, then closes every open connection and waits for their goroutines.
func (s *Server) Serve(l net.Listener) error {
	for {
		c, err := l.Accept()
		if err != nil {
			s.closeAll()
			s.wg.Wait()
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		if !s.track(c) {
			c.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.untrack(c)
			s.serveConn(c)
		}()
	}
}

func (s *Server) track(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if s.conns == nil {
		s.conns = make(map[net.Conn]struct{})
	}
	s.conns[c] = struct{}{}
	return true
}

func (s *Server) untrack(c net.Conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	c.Close()
}

func (s *Server) closeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for c := range s.conns {
		c.Close()
	}
}

func (s *Server) serveConn(c net.Conn) {
	peer, err := PeerIdentity(c)
	if err != nil || peer != s.Allowed {
		s.rejected.Add(1)
		return
	}
	r := bufio.NewReaderSize(c, 64<<10)
	var in, out []byte
	var encoded bytes.Buffer
	enc := json.NewEncoder(&encoded)
	enc.SetEscapeHTML(false)
	for {
		body, err := ReadFrame(r, in)
		if err != nil {
			return
		}
		in = body[:0]
		var req Request
		if err := json.Unmarshal(body, &req); err != nil {
			return
		}
		payload, err := encode(enc, &encoded, Reply{ID: req.ID, Envelope: handle(req)})
		if err != nil {
			return
		}
		out, err = AppendFrame(out[:0], payload)
		if errors.Is(err, ErrFrameTooLarge) {
			payload, _ = encode(enc, &encoded, Reply{ID: req.ID, Envelope: Envelope{Error: "reply_too_large"}})
			out, _ = AppendFrame(out[:0], payload)
		}
		if _, err := c.Write(out); err != nil {
			return
		}
	}
}

// encode writes v without HTML escaping, as serde_json does, and returns the bytes without the Encoder's trailing newline. The slice is valid until the next call.
func encode(enc *json.Encoder, buf *bytes.Buffer, v any) ([]byte, error) {
	buf.Reset()
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func handle(req Request) Envelope {
	switch req.Method {
	case "dispatch.describe":
		return Envelope{OK: true, Value: Describe{ABI: 3, Dispatch: 1, Methods: []string{"dispatch.describe", "echo"}}}
	case "echo":
		var p EchoParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return Envelope{Error: "invalid_params"}
		}
		return Envelope{OK: true, Value: p}
	default:
		return Envelope{Error: "unknown_method"}
	}
}
