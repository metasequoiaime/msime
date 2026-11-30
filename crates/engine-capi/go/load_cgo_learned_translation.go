// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"
typedef struct { const char *name; void *address; } msime_engine_go_learned_translation_symbol;
#define MSIME_ENGINE_GO_LEARNED_TRANSLATION_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_learned_translation_symbol msime_engine_go_learned_translation_symbols[] = {
    MSIME_ENGINE_GO_LEARNED_TRANSLATION_SYMBOL(msime_engine_learned_translation),
};
static void *msime_engine_go_learned_translation_lookup(const char *name, size_t length) {
    for (size_t i = 0; i < sizeof msime_engine_go_learned_translation_symbols / sizeof msime_engine_go_learned_translation_symbols[0]; i++) {
        const msime_engine_go_learned_translation_symbol *symbol = &msime_engine_go_learned_translation_symbols[i];
        if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) return symbol->address;
    }
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_learned_translation_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
