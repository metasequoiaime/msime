//go:build unix

package boundedio

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestBoundedioStreamPastTheLimitIsTooLarge covers a file whose metadata size passed the check but which yields more than maximum bytes when read, as a file growing between the two does: a FIFO reports size 0 and then streams 8 bytes past a limit of 5. The read stops at maximum+1 and reports tooLarge, as Rust maps its InvalidData error.
func TestBoundedioStreamPastTheLimitIsTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stream")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		writer, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			written <- err
			return
		}
		_, err = writer.Write([]byte("abcdefgh"))
		if closeErr := writer.Close(); err == nil {
			err = closeErr
		}
		written <- err
	}()
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := ReadBoundedFile(reader, 5, func() error { return boundedioErrTooLarge })
	if err != boundedioErrTooLarge || data != nil {
		t.Fatalf("got %q, %v; want too large", data, err)
	}
	// Drain so the writer is never left blocked, then collect its result.
	buf := make([]byte, 16)
	for {
		if n, _ := reader.Read(buf); n == 0 {
			break
		}
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}
