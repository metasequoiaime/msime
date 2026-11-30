// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"

// 与 Go 布局测试一起核对正式 C 头，不能只让两份 Go 常数互相作证。
_Static_assert(sizeof(msime_engine_settled_result) == 32, "settled result size");
_Static_assert(offsetof(msime_engine_settled_result, token) == 8, "settled token offset");
_Static_assert(offsetof(msime_engine_settled_result, moved) == 16, "settled moved offset");
_Static_assert(offsetof(msime_engine_settled_result, current) == 20, "settled current offset");
_Static_assert(offsetof(msime_engine_settled_result, view_changed) == 24, "settled view offset");
_Static_assert(sizeof(msime_engine_script_storage) == 32, "script storage size");
_Static_assert(offsetof(msime_engine_script_storage, context) == 8, "storage context offset");
_Static_assert(offsetof(msime_engine_script_storage, read) == 16, "storage read offset");
_Static_assert(offsetof(msime_engine_script_storage, write) == 24, "storage write offset");

typedef struct { const char *name; void *address; } msime_engine_go_group_symbol;
#define GROUP_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_group_symbol msime_engine_go_group_symbols[] = {
	GROUP_SYMBOL(msime_engine_input_new_with_tables),
	GROUP_SYMBOL(msime_engine_input_pending_query),
	GROUP_SYMBOL(msime_engine_input_apply_online),
	GROUP_SYMBOL(msime_engine_input_clear_online),
	GROUP_SYMBOL(msime_engine_input_set_ai_credential),
	GROUP_SYMBOL(msime_engine_rerank_mount),
	GROUP_SYMBOL(msime_engine_rerank_unmount),
	GROUP_SYMBOL(msime_engine_input_settled_start),
	GROUP_SYMBOL(msime_engine_input_settled_poll),
	GROUP_SYMBOL(msime_engine_input_settled_rerank),
	GROUP_SYMBOL(msime_engine_input_tables_set),
	GROUP_SYMBOL(msime_engine_input_scripts_set),
	GROUP_SYMBOL(msime_engine_scripts_enable),
	GROUP_SYMBOL(msime_engine_spool_open),
	GROUP_SYMBOL(msime_engine_spool_record),
	GROUP_SYMBOL(msime_engine_spool_flush),
	GROUP_SYMBOL(msime_engine_preferences_read),
	GROUP_SYMBOL(msime_engine_preferences_patch),
	GROUP_SYMBOL(msime_engine_quiesce_state),
	GROUP_SYMBOL(msime_engine_typing_fields),
};

static void *msime_engine_go_group_lookup(const char *name, size_t length) {
	for (size_t i = 0; i < sizeof msime_engine_go_group_symbols / sizeof msime_engine_go_group_symbols[0]; i++) {
		const msime_engine_go_group_symbol *symbol = &msime_engine_go_group_symbols[i];
		if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) return symbol->address;
	}
	return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_group_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
