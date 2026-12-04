// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <string.h>
#include "msime_engine.h"
typedef struct { const char *name; void *address; } msime_engine_go_dictionary_habits_merge_symbol;
#define MSIME_ENGINE_GO_DICTIONARY_HABITS_MERGE_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_dictionary_habits_merge_symbol msime_engine_go_dictionary_habits_merge_symbols[] = {
	MSIME_ENGINE_GO_DICTIONARY_HABITS_MERGE_SYMBOL(msime_engine_dictionary_learning_habits_merge),
};
static void *msime_engine_go_dictionary_habits_merge_lookup(const char *name, size_t length) {
	for (size_t i = 0; i < sizeof msime_engine_go_dictionary_habits_merge_symbols / sizeof msime_engine_go_dictionary_habits_merge_symbols[0]; i++) {
		const msime_engine_go_dictionary_habits_merge_symbol *symbol = &msime_engine_go_dictionary_habits_merge_symbols[i];
		if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) return symbol->address;
	}
	return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_dictionary_habits_merge_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
