// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"
static void *msime_engine_go_build_info_lookup(const char *name, size_t length) {
    const char *symbol = "msime_engine_build_info";
    if (strlen(symbol) == length && memcmp(symbol, name, length) == 0) return (void *)&msime_engine_build_info;
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_build_info_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
