package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// startServer listens on a fresh endpoint, serves with allowed, and stops the server when the test ends.
func startServer(t testing.TB, allowed string) (*Server, string) {
	t.Helper()
	endpoint := testEndpoint(t)
	l, err := Listen(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Allowed: allowed}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	t.Cleanup(func() {
		l.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return after the listener closed")
		}
	})
	return s, endpoint
}

func roundTrip(c net.Conn, r *bufio.Reader, req Request) (Reply, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Reply{}, err
	}
	frame, err := AppendFrame(nil, body)
	if err != nil {
		return Reply{}, err
	}
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return Reply{}, err
	}
	if _, err := c.Write(frame); err != nil {
		return Reply{}, err
	}
	raw, err := ReadFrame(r, nil)
	if err != nil {
		return Reply{}, err
	}
	var reply struct {
		ID       uint64 `json:"id"`
		Envelope struct {
			OK    bool            `json:"ok"`
			Value json.RawMessage `json:"value"`
			Error string          `json:"error"`
		} `json:"envelope"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return Reply{}, err
	}
	return Reply{ID: reply.ID, Envelope: Envelope{OK: reply.Envelope.OK, Value: reply.Envelope.Value, Error: reply.Envelope.Error}}, nil
}

func TestEchoFrame(t *testing.T) {
	frame, err := AppendFrame(nil, []byte(`{"id":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{8, 0, 0, 0, '{', '"', 'i', 'd', '"', ':', '1', '}'}; !bytes.Equal(frame, want) {
		t.Fatalf("frame = %v, want %v", frame, want)
	}
	body, err := ReadFrame(bytes.NewReader(frame), nil)
	if err != nil || string(body) != `{"id":1}` {
		t.Fatalf("ReadFrame = %q, %v", body, err)
	}
	if _, err := AppendFrame(nil, make([]byte, MaxFrame+1)); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("AppendFrame over 1 MiB: %v", err)
	}
	if _, err := AppendFrame(nil, make([]byte, MaxFrame)); err != nil {
		t.Fatalf("AppendFrame at exactly 1 MiB: %v", err)
	}
	// The announced length is checked before any body byte is read or allocated.
	if _, err := ReadFrame(bytes.NewReader([]byte{0x01, 0x00, 0x10, 0x00}), nil); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("ReadFrame of a 1 MiB + 1 header: %v", err)
	}
	if _, err := ReadFrame(bytes.NewReader([]byte{4, 0, 0, 0, '{'}), nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadFrame of a truncated body: %v", err)
	}
	if _, err := ReadFrame(bytes.NewReader(nil), nil); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadFrame at a clean end: %v", err)
	}
}

func TestEchoServer(t *testing.T) {
	self, err := CurrentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	s, endpoint := startServer(t, self)
	c, err := Dial(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)

	reply, err := roundTrip(c, r, Request{ID: 7, Method: "dispatch.describe"})
	if err != nil {
		t.Fatal(err)
	}
	var d Describe
	if err := json.Unmarshal(reply.Envelope.Value.(json.RawMessage), &d); err != nil || reply.ID != 7 || !reply.Envelope.OK || d.ABI != 3 || d.Dispatch != 1 {
		t.Fatalf("describe = %+v %+v %v", reply, d, err)
	}

	for _, size := range []int{256, 4 << 10, 64 << 10} {
		data := strings.Repeat("水杉输入法msime-ipc-", size/25)
		params, _ := json.Marshal(EchoParams{Data: data})
		reply, err := roundTrip(c, r, Request{ID: uint64(size), Method: "echo", Params: params})
		if err != nil {
			t.Fatalf("echo %d: %v", size, err)
		}
		var got EchoParams
		if err := json.Unmarshal(reply.Envelope.Value.(json.RawMessage), &got); err != nil || reply.ID != uint64(size) || got.Data != data {
			t.Fatalf("echo %d: id %d, %d bytes back, %v", size, reply.ID, len(got.Data), err)
		}
	}

	reply, err = roundTrip(c, r, Request{ID: 9, Method: "no.such.method"})
	if err != nil || reply.Envelope.OK || reply.Envelope.Error != "unknown_method" {
		t.Fatalf("unknown method = %+v, %v", reply, err)
	}
	reply, err = roundTrip(c, r, Request{ID: 10, Method: "echo", Params: json.RawMessage(`[1]`)})
	if err != nil || reply.Envelope.OK || reply.Envelope.Error != "invalid_params" {
		t.Fatalf("bad params = %+v, %v", reply, err)
	}
	if s.Rejected() != 0 {
		t.Fatalf("Rejected = %d for this process's own identity", s.Rejected())
	}
}

// The server allows a different uid (Unix) or SID (Windows) than this process runs as, so the kernel-reported identity of the connecting test client does not match and the connection is closed before any frame is answered.
func TestEchoRejectsOtherPeer(t *testing.T) {
	s, endpoint := startServer(t, otherIdentity(t))
	c, err := Dial(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err = roundTrip(c, bufio.NewReader(c), Request{ID: 1, Method: "dispatch.describe"})
	if err == nil {
		t.Fatal("a peer with another identity got a reply")
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.Rejected() != 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if s.Rejected() != 1 {
		t.Fatalf("Rejected = %d, want 1 (read error was %v)", s.Rejected(), err)
	}
}
