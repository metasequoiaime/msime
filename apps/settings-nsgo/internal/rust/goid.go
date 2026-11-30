package rust

import (
	"bytes"
	"runtime"
	"strconv"
)

// goid returns the current goroutine's id, parsed from the header runtime.Stack writes ("goroutine 18 [running]:"). It is used for one thing only: asserting that blocking calls never run on the NSGo graph goroutine. It returns 0 if the header cannot be parsed, which disables the assertion rather than failing calls.
func goid() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	line := bytes.TrimPrefix(buf[:n], []byte("goroutine "))
	end := bytes.IndexByte(line, ' ')
	if end <= 0 {
		return 0
	}
	id, err := strconv.ParseUint(string(line[:end]), 10, 64)
	if err != nil {
		return 0
	}
	return id
}
