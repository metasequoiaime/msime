package boundedio

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var boundedioErrTooLarge = errors.New("document too large")

// boundedioCountingReader records how many bytes were taken from it, to pin that a bounded read stops at maximum+1.
type boundedioCountingReader struct {
	r    io.Reader
	read int
}

func (c *boundedioCountingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += n
	return n, err
}

// boundedioFailingReader returns its data and then a non-EOF error.
type boundedioFailingReader struct {
	data []byte
	err  error
}

func (f *boundedioFailingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

func TestBoundedioReadBounded(t *testing.T) {
	cases := []struct {
		name    string
		size    int
		maximum uint64
		wantErr bool
	}{
		{"empty within zero", 0, 0, false},
		{"one over zero", 1, 0, true},
		{"exactly at the limit", 4096, 4096, false},
		{"one over the limit", 4097, 4096, true},
		{"far over the limit", 1 << 20, 10, true},
		{"under the limit", 3, 10, false},
		{"saturating maximum", 100, math.MaxUint64, false},
		{"maximum above int64", 100, math.MaxInt64 + 1, false},
	}
	for _, c := range cases {
		data := bytes.Repeat([]byte{'x'}, c.size)
		reader := &boundedioCountingReader{r: bytes.NewReader(data)}
		got, err := ReadBounded(reader, c.maximum)
		if c.wantErr {
			if !errors.Is(err, ErrExceededLimit) || got != nil {
				t.Errorf("%s: got %d bytes, err %v; want ErrExceededLimit", c.name, len(got), err)
			}
			if uint64(reader.read) > c.maximum+1 {
				t.Errorf("%s: read %d bytes, more than maximum+1", c.name, reader.read)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: got %d bytes, err %v; want the %d bytes", c.name, len(got), err, c.size)
		}
	}
	if ErrExceededLimit.Error() != "reader exceeded byte limit" {
		t.Errorf("ErrExceededLimit message = %q", ErrExceededLimit.Error())
	}
}

func TestBoundedioReadBoundedPassesThroughReadErrors(t *testing.T) {
	failure := errors.New("disk on fire")
	_, err := ReadBounded(&boundedioFailingReader{data: []byte("abc"), err: failure}, 10)
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the reader's error", err)
	}
}

func boundedioWriteFile(t *testing.T, content []byte) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "document.json")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func TestBoundedioReadBoundedFile(t *testing.T) {
	tooLarge := func() error { return boundedioErrTooLarge }
	for _, c := range []struct {
		name    string
		size    int
		maximum uint64
		wantErr error
	}{
		{"empty", 0, 0, nil},
		{"at the limit", 1024, 1024, nil},
		{"one over the limit", 1025, 1024, boundedioErrTooLarge},
		{"over a zero limit", 1, 0, boundedioErrTooLarge},
		{"larger than the initial buffer", 70000, 70000, nil},
	} {
		content := []byte(strings.Repeat("中", c.size/3) + strings.Repeat("a", c.size%3))
		got, err := ReadBoundedFile(boundedioWriteFile(t, content), c.maximum, tooLarge)
		if err != c.wantErr {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
			continue
		}
		if err == nil && !bytes.Equal(got, content) {
			t.Errorf("%s: read %d bytes, want %d", c.name, len(got), len(content))
		}
	}
}

// TestBoundedioOversizedFileIsRejectedBeforeReading pins the order of the Rust checks: the size from metadata is checked first, so an oversized file is never read.
func TestBoundedioOversizedFileIsRejectedBeforeReading(t *testing.T) {
	file := boundedioWriteFile(t, []byte("0123456789"))
	if _, err := ReadBoundedFile(file, 5, func() error { return boundedioErrTooLarge }); err != boundedioErrTooLarge {
		t.Fatalf("err = %v, want too large", err)
	}
	offset, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if offset != 0 {
		t.Fatalf("file offset = %d after an oversized read, want 0", offset)
	}
}

func TestBoundedioReadBoundedFileWithMapsIOErrors(t *testing.T) {
	file := boundedioWriteFile(t, []byte("abc"))
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	var mapped error
	_, err := ReadBoundedFileWith(file, 10, func() error { return boundedioErrTooLarge }, func(err error) error {
		mapped = err
		return errors.New("mapped: " + err.Error())
	})
	if mapped == nil || !errors.Is(mapped, os.ErrClosed) {
		t.Fatalf("ioError got %v, want the stat error of a closed file", mapped)
	}
	if err == nil || !strings.HasPrefix(err.Error(), "mapped: ") {
		t.Fatalf("err = %v, want the mapped error", err)
	}
	// ReadBoundedFile returns the I/O error itself, as Rust's E::from does.
	if _, err := ReadBoundedFile(file, 10, func() error { return boundedioErrTooLarge }); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("ReadBoundedFile err = %v, want os.ErrClosed", err)
	}
}

// TestBoundedioReadErrorAfterStatIsAnIOError covers a file whose stat succeeds but whose read fails: a directory opened as a file.
func TestBoundedioReadErrorAfterStatIsAnIOError(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	called := false
	_, err = ReadBoundedFileWith(dir, 1<<20, func() error { return boundedioErrTooLarge }, func(err error) error {
		called = true
		return err
	})
	if err == nil || err == boundedioErrTooLarge || !called {
		t.Fatalf("err = %v (ioError called %v), want an I/O error through ioError", err, called)
	}
}
