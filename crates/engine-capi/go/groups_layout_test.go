// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"testing"
	"unsafe"
)

func TestRemainingGroupLayoutsMatchTheCABI(t *testing.T) {
	var settled cSettledResult
	var storage cScriptStorage
	for _, field := range []struct {
		name      string
		got, want uintptr
	}{
		{"settled size", unsafe.Sizeof(settled), 32},
		{"settled status", unsafe.Offsetof(settled.status), 4},
		{"settled token", unsafe.Offsetof(settled.token), 8},
		{"settled moved", unsafe.Offsetof(settled.moved), 16},
		{"settled current", unsafe.Offsetof(settled.current), 20},
		{"settled view", unsafe.Offsetof(settled.viewChanged), 24},
		{"settled padding", unsafe.Offsetof(settled.padding), 28},
		{"storage size", unsafe.Sizeof(storage), 32},
		{"storage context", unsafe.Offsetof(storage.context), 8},
		{"storage read", unsafe.Offsetof(storage.read), 16},
		{"storage write", unsafe.Offsetof(storage.write), 24},
	} {
		if field.got != field.want {
			t.Errorf("%s = %d, want %d", field.name, field.got, field.want)
		}
	}
}
