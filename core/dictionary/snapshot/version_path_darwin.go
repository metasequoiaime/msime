//go:build !ios

package snapshot

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

var snapshotRealpath = sync.OnceValues(func() (func(*byte, *byte) *byte, error) {
	symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, "realpath")
	if err != nil {
		return nil, err
	}
	var realpath func(*byte, *byte) *byte
	purego.RegisterFunc(&realpath, symbol)
	return realpath, nil
})

// macOS 的 realpath 会恢复大小写不敏感卷上的实际拼写，与 Rust 的规范路径一致。
func canonicalVersionPath(path string) (string, error) {
	input, err := unix.BytePtrFromString(path)
	if err != nil {
		return "", err
	}
	realpath, err := snapshotRealpath()
	if err != nil {
		return "", err
	}
	var buffer [unix.PathMax]byte
	if realpath(input, &buffer[0]) == nil {
		return "", errors.New("realpath failed")
	}
	return unix.ByteSliceToString(buffer[:]), nil
}
