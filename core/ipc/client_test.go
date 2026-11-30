package ipc

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"msime/core/wire"
)

func pipeClient(t *testing.T, description []byte, send func(net.Conn)) (*Client, error) {
	t.Helper()
	left, right := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer right.Close()
		_ = right.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := readFrame(right); err != nil {
			return
		}
		if writeFrame(right, encodeResponse(1, description)) != nil {
			return
		}
		if send != nil {
			send(right)
		}
	}()
	t.Cleanup(func() { _ = left.Close(); <-done })
	return connect(context.Background(), left)
}

func TestClientRejectsIncompatibleHandshake(t *testing.T) {
	for _, raw := range []string{
		`{"ok":true,"value":{"abi":2,"dispatch":1}}`,
		`{"ok":true,"value":{"abi":3,"dispatch":2}}`,
		`{"ok":false,"error":"unavailable"}`,
	} {
		client, err := pipeClient(t, []byte(raw), nil)
		if err == nil {
			_ = client.Close()
			t.Fatal("incompatible server accepted", raw)
		}
	}
}

func TestClientRejectsUnissuedIDsAmbiguousRepliesAndPushOverflow(t *testing.T) {
	for _, invalid := range []string{
		`{"id":2,"envelope":{"ok":true,"value":null}}`,
		`{"id":1,"id":2,"envelope":{"ok":true,"value":null}}`,
		`{"id":1,"envelope":[]}`,
		`{"event":"synthetic","data":null,"unknown":1}`,
		"overflow",
	} {
		t.Run(invalid, func(t *testing.T) {
			client, err := pipeClient(t, wire.EncodeOK(map[string]int{"abi": wire.ABI, "dispatch": wire.Dispatch}), func(conn net.Conn) {
				if invalid != "overflow" {
					_ = writeFrame(conn, []byte(invalid))
					return
				}
				for range 65 {
					if writeFrame(conn, []byte(`{"event":"synthetic","data":null}`)) != nil {
						return
					}
				}
				var wait [1]byte
				_, _ = conn.Read(wait[:])
			})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			select {
			case <-client.done:
			case <-time.After(time.Second):
				t.Fatal("malicious or overflowing server survived")
			}
			client.mu.Lock()
			failure := client.err
			client.mu.Unlock()
			if !errors.Is(failure, ErrProtocol) {
				t.Fatal(failure)
			}
		})
	}
}

func TestRequestEncoderRejectsLossyUTF8(t *testing.T) {
	for _, value := range []struct {
		method string
		params []byte
	}{
		{"\xff", nil}, {"echo", []byte("\"\xff\"")},
	} {
		if _, err := encodeRequest(1, value.method, value.params); !errors.Is(err, ErrProtocol) {
			t.Fatal(err)
		}
	}
}
