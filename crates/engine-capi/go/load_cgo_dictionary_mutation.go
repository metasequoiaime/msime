// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <string.h>
#include "msime_engine.h"
typedef struct { const char *name; void *address; } msime_engine_go_dictionary_mutation_symbol;
#define MSIME_ENGINE_GO_DICTIONARY_MUTATION_SYMBOL(f) { #f, (void *)&f }
static const msime_engine_go_dictionary_mutation_symbol msime_engine_go_dictionary_mutation_symbols[] = {
    MSIME_ENGINE_GO_DICTIONARY_MUTATION_SYMBOL(msime_engine_dictionary_entry),
    MSIME_ENGINE_GO_DICTIONARY_MUTATION_SYMBOL(msime_engine_dictionary_writer_open),
    MSIME_ENGINE_GO_DICTIONARY_MUTATION_SYMBOL(msime_engine_dictionary_writer_apply),
    MSIME_ENGINE_GO_DICTIONARY_MUTATION_SYMBOL(msime_engine_dictionary_writer_close),
};
static void *msime_engine_go_dictionary_mutation_lookup(const char *name, size_t length) {
    for (size_t i=0;i<sizeof msime_engine_go_dictionary_mutation_symbols/sizeof msime_engine_go_dictionary_mutation_symbols[0];i++) {
        const msime_engine_go_dictionary_mutation_symbol *s=&msime_engine_go_dictionary_mutation_symbols[i];
        if (strlen(s->name)==length && memcmp(s->name,name,length)==0) return s->address;
    }
    return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_dictionary_mutation_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
