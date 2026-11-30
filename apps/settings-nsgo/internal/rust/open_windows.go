//go:build windows

package rust

import (
	"fmt"
	"syscall"
)

// windowsLibrary is a DLL loaded with LoadLibraryEx through syscall.LoadDLL.
type windowsLibrary struct{ dll *syscall.DLL }

// openLibrary loads the DLL at path. Its procedures are bound with purego.RegisterFunc, which supports Windows, rather than syscall.Proc.Call, whose uintptr results would have to be converted back to pointers.
func openLibrary(path string) (library, error) {
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, fmt.Errorf("rust: LoadDLL %s: %w", path, err)
	}
	return windowsLibrary{dll: dll}, nil
}

func (l windowsLibrary) lookup(name string) (uintptr, error) {
	proc, err := l.dll.FindProc(name)
	if err != nil {
		return 0, err
	}
	return proc.Addr(), nil
}

func (l windowsLibrary) close() error {
	return l.dll.Release()
}
