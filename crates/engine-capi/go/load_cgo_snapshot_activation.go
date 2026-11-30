// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include "msime_engine.h"
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		if name == "msime_engine_snapshot_activate" {
			return C.msime_engine_snapshot_activate
		}
		return nil
	})
}
