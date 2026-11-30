// Package boundedio is the Go port of crates/client-base/src/bounded_io.rs: reads of local client-core documents that never hold more than a fixed number of bytes in memory.
package boundedio

import (
	"errors"
	"io"
	"math"
	"os"
)

// ErrExceededLimit is what ReadBounded returns when the reader holds more than the limit; the message is the Rust io::Error's.
var ErrExceededLimit = errors.New("reader exceeded byte limit")

// ReadBounded reads r to its end, failing with ErrExceededLimit as soon as it has read more than maximum bytes. It never reads more than maximum+1 bytes from r.
func ReadBounded(r io.Reader, maximum uint64) ([]byte, error) {
	return readBoundedWithCapacity(r, maximum, 0)
}

func readBoundedWithCapacity(r io.Reader, maximum uint64, capacity int) ([]byte, error) {
	// Rust takes maximum.saturating_add(1) bytes; io.LimitReader counts in int64, which no file reaches.
	limit := int64(math.MaxInt64)
	if maximum < math.MaxInt64 {
		limit = int64(maximum) + 1
	}
	limited := io.LimitReader(r, limit)
	// One byte past the expected size lets the read that reports the end land without growing the buffer.
	if capacity < math.MaxInt {
		capacity++
	}
	data := make([]byte, 0, max(capacity, 512))
	for {
		if len(data) == cap(data) {
			data = append(data, 0)[:len(data)]
		}
		n, err := limited.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if uint64(len(data)) > maximum {
		return nil, ErrExceededLimit
	}
	return data, nil
}

// ReadBoundedFile reads at most maximum bytes of file, reporting an oversized document through tooLarge and returning every other I/O failure unchanged.
func ReadBoundedFile(file *os.File, maximum uint64, tooLarge func() error) ([]byte, error) {
	return ReadBoundedFileWith(file, maximum, tooLarge, func(err error) error { return err })
}

// ReadBoundedFileWith reads at most maximum bytes of file. A file whose size is above maximum fails with tooLarge() before anything is read, as does one that grows past maximum while it is read; a failure to stat or read the file fails with ioError(err).
func ReadBoundedFileWith(file *os.File, maximum uint64, tooLarge func() error, ioError func(error) error) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, ioError(err)
	}
	fileSize := uint64(info.Size())
	if fileSize > maximum {
		return nil, tooLarge()
	}
	capacity := 0
	if fileSize <= math.MaxInt {
		capacity = int(fileSize)
	}
	data, err := readBoundedWithCapacity(file, maximum, capacity)
	switch {
	case err == nil:
		return data, nil
	case errors.Is(err, ErrExceededLimit):
		return nil, tooLarge()
	default:
		return nil, ioError(err)
	}
}
