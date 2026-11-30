// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"
typedef struct { const char *name; void *address; } msime_engine_go_script_validation_symbol;
#define MSIME_ENGINE_GO_SCRIPT_VALIDATION_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_script_validation_symbol msime_engine_go_script_validation_symbols[] = {
    MSIME_ENGINE_GO_SCRIPT_VALIDATION_SYMBOL(msime_engine_script_validate),
};
static void *msime_engine_go_script_validation_lookup(const char *name, size_t length) {
    for (size_t i = 0; i < sizeof msime_engine_go_script_validation_symbols / sizeof msime_engine_go_script_validation_symbols[0]; i++) {
        const msime_engine_go_script_validation_symbol *symbol = &msime_engine_go_script_validation_symbols[i];
        if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) return symbol->address;
    }
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_script_validation_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
