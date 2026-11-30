// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <string.h>
#include "msime_engine.h"
static void *msime_engine_go_script_health_lookup(const char *name, size_t length) {
    const char *adopt = "msime_engine_input_scripts_health_adopt";
    const char *flush = "msime_engine_input_scripts_health_flush";
    if (strlen(adopt) == length && memcmp(adopt, name, length) == 0) return (void *)&msime_engine_input_scripts_health_adopt;
    if (strlen(flush) == length && memcmp(flush, name, length) == 0) return (void *)&msime_engine_input_scripts_health_flush;
    const char *close = "msime_engine_input_free_with_script_health";
    if (strlen(close) == length && memcmp(close, name, length) == 0) return (void *)&msime_engine_input_free_with_script_health;
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_script_health_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
