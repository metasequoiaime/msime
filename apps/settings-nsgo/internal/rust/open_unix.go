//go:build (darwin && !ios) || (linux && !android)

package rust

import (
	"fmt"

	"github.com/ebitengine/purego"
)

// unixLibrary is a library opened with dlopen.
type unixLibrary uintptr

// openLibrary dlopens path with RTLD_NOW|RTLD_LOCAL, so a missing symbol fails here rather than at the first call and the library's symbols do not leak into the global namespace.
func openLibrary(path string) (library, error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("rust: dlopen %s: %w", path, err)
	}
	return unixLibrary(h), nil
}

func (l unixLibrary) lookup(name string) (uintptr, error) {
	return purego.Dlsym(uintptr(l), name)
}

func (l unixLibrary) close() error {
	return purego.Dlclose(uintptr(l))
}
