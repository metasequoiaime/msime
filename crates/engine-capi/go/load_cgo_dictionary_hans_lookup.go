// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"
typedef struct { const char *name; void *address; } msime_engine_go_dictionary_hans_lookup_symbol;
#define MSIME_ENGINE_GO_DICTIONARY_HANS_LOOKUP_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_dictionary_hans_lookup_symbol msime_engine_go_dictionary_hans_lookup_symbols[] = {
    MSIME_ENGINE_GO_DICTIONARY_HANS_LOOKUP_SYMBOL(msime_engine_dictionary_hans_lookup),
};
static void *msime_engine_go_dictionary_hans_lookup_lookup(const char *name, size_t length) {
    for (size_t i = 0; i < sizeof msime_engine_go_dictionary_hans_lookup_symbols / sizeof msime_engine_go_dictionary_hans_lookup_symbols[0]; i++) {
        const msime_engine_go_dictionary_hans_lookup_symbol *symbol = &msime_engine_go_dictionary_hans_lookup_symbols[i];
        if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) return symbol->address;
    }
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_dictionary_hans_lookup_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
