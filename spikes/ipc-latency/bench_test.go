package ipc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// echoBody is an echo request of exactly size bytes, built like the C++ client builds its requests.
func echoBody(id, size int) []byte {
	prefix := fmt.Sprintf(`{"id":%d,"method":"echo","params":{"data":"`, id)
	suffix := `"}}`
	n := size - len(prefix) - len(suffix)
	unit := "水杉输入法msime-ipc-"
	data := strings.Repeat(unit, n/len(unit)) + strings.Repeat("x", n%len(unit))
	return []byte(prefix + data + suffix)
}

var sizes = []int{256, 4 << 10, 64 << 10}

// BenchmarkEchoHandle is the server's per-frame CPU cost without any transport: decode the request, decode the params, encode the reply.
func BenchmarkEchoHandle(b *testing.B) {
	for _, size := range sizes {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			body := echoBody(1, size)
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			b.SetBytes(int64(size))
			for b.Loop() {
				var req Request
				if err := json.Unmarshal(body, &req); err != nil {
					b.Fatal(err)
				}
				if _, err := encode(enc, &buf, Reply{ID: req.ID, Envelope: handle(req)}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkEchoRoundTrip is the same round trip as the C++ client's, from a Go client, so both clients can be compared on one machine.
func BenchmarkEchoRoundTrip(b *testing.B) {
	self, err := CurrentIdentity()
	if err != nil {
		b.Fatal(err)
	}
	for _, size := range sizes {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			_, endpoint := startServer(b, self)
			c, err := Dial(endpoint)
			if err != nil {
				b.Fatal(err)
			}
			defer c.Close()
			r := bufio.NewReaderSize(c, 64<<10)
			frame, _ := AppendFrame(nil, echoBody(1, size))
			var in []byte
			b.SetBytes(int64(size))
			for b.Loop() {
				if _, err := c.Write(frame); err != nil {
					b.Fatal(err)
				}
				if in, err = ReadFrame(r, in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
