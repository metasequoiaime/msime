// SPDX-License-Identifier: MPL-2.0

//go:build cgo && (msime_engine_static || ios)

package msimeengine

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#cgo linux LDFLAGS: -lm
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include "msime_engine.h"

// 与 Go 布局测试使用相同的 64 位 ABI 数值，由真实头文件的 C 编译器同时核验。
#define INPUT_SIZE(type, size) _Static_assert(sizeof(type) == size, #type " size")
#define INPUT_OFFSET(type, field, offset) _Static_assert(offsetof(type, field) == offset, #type "." #field)
INPUT_SIZE(msime_engine_key_event, 40);
INPUT_OFFSET(msime_engine_key_event, struct_size, 0);
INPUT_OFFSET(msime_engine_key_event, kind, 4);
INPUT_OFFSET(msime_engine_key_event, codepoint, 8);
INPUT_OFFSET(msime_engine_key_event, modifiers, 12);
INPUT_OFFSET(msime_engine_key_event, press, 16);
INPUT_OFFSET(msime_engine_key_event, caps_lock, 20);
INPUT_OFFSET(msime_engine_key_event, context_before, 24);
INPUT_OFFSET(msime_engine_key_event, geometry_id, 28);
INPUT_OFFSET(msime_engine_key_event, x, 32);
INPUT_OFFSET(msime_engine_key_event, y, 36);
INPUT_SIZE(msime_engine_input_result, 120);
INPUT_OFFSET(msime_engine_input_result, struct_size, 0);
INPUT_OFFSET(msime_engine_input_result, status, 4);
INPUT_OFFSET(msime_engine_input_result, generation, 8);
INPUT_OFFSET(msime_engine_input_result, caret, 16);
INPUT_OFFSET(msime_engine_input_result, selected_position, 20);
INPUT_OFFSET(msime_engine_input_result, efficiency_rank, 24);
INPUT_OFFSET(msime_engine_input_result, tail_chars, 28);
INPUT_OFFSET(msime_engine_input_result, sound_cue, 32);
INPUT_OFFSET(msime_engine_input_result, typing_effect, 36);
INPUT_OFFSET(msime_engine_input_result, commit_source, 40);
INPUT_OFFSET(msime_engine_input_result, commit_scheme, 44);
INPUT_OFFSET(msime_engine_input_result, commit_local_mode, 48);
INPUT_OFFSET(msime_engine_input_result, answer, 52);
INPUT_OFFSET(msime_engine_input_result, commit, 56);
INPUT_OFFSET(msime_engine_input_result, commit_cursor_suffix, 72);
INPUT_OFFSET(msime_engine_input_result, preedit, 88);
INPUT_OFFSET(msime_engine_input_result, diagnostic, 104);
INPUT_SIZE(msime_engine_input_view_data, 240);
INPUT_OFFSET(msime_engine_input_view_data, struct_size, 0);
INPUT_OFFSET(msime_engine_input_view_data, flags, 4);
INPUT_OFFSET(msime_engine_input_view_data, generation, 8);
INPUT_OFFSET(msime_engine_input_view_data, scheme, 16);
INPUT_OFFSET(msime_engine_input_view_data, local_mode, 20);
INPUT_OFFSET(msime_engine_input_view_data, key_grid, 24);
INPUT_OFFSET(msime_engine_input_view_data, caret_byte, 28);
INPUT_OFFSET(msime_engine_input_view_data, preedit_caret, 32);
INPUT_OFFSET(msime_engine_input_view_data, conversion_focus_start, 36);
INPUT_OFFSET(msime_engine_input_view_data, conversion_focus_end, 40);
INPUT_OFFSET(msime_engine_input_view_data, page, 44);
INPUT_OFFSET(msime_engine_input_view_data, page_size, 48);
INPUT_OFFSET(msime_engine_input_view_data, page_count, 52);
INPUT_OFFSET(msime_engine_input_view_data, candidate_count, 56);
INPUT_OFFSET(msime_engine_input_view_data, highlighted, 60);
INPUT_OFFSET(msime_engine_input_view_data, preedit, 64);
INPUT_OFFSET(msime_engine_input_view_data, editing_text, 80);
INPUT_OFFSET(msime_engine_input_view_data, phrase_prefix, 96);
INPUT_OFFSET(msime_engine_input_view_data, reading, 112);
INPUT_OFFSET(msime_engine_input_view_data, display_reading, 128);
INPUT_OFFSET(msime_engine_input_view_data, conversion, 144);
INPUT_OFFSET(msime_engine_input_view_data, caret_edit_prefix, 160);
INPUT_OFFSET(msime_engine_input_view_data, spelling_symbols, 176);
INPUT_OFFSET(msime_engine_input_view_data, nine_key_reading, 192);
INPUT_OFFSET(msime_engine_input_view_data, nine_key_strokes, 208);
INPUT_OFFSET(msime_engine_input_view_data, grid_helpcode_display, 224);
INPUT_SIZE(msime_engine_input_candidate_data, 112);
INPUT_OFFSET(msime_engine_input_candidate_data, struct_size, 0);
INPUT_OFFSET(msime_engine_input_candidate_data, flags, 4);
INPUT_OFFSET(msime_engine_input_candidate_data, generation, 8);
INPUT_OFFSET(msime_engine_input_candidate_data, row, 16);
INPUT_OFFSET(msime_engine_input_candidate_data, seat, 20);
INPUT_OFFSET(msime_engine_input_candidate_data, source, 24);
INPUT_OFFSET(msime_engine_input_candidate_data, fixed_position, 28);
INPUT_OFFSET(msime_engine_input_candidate_data, text, 32);
INPUT_OFFSET(msime_engine_input_candidate_data, code, 48);
INPUT_OFFSET(msime_engine_input_candidate_data, annotation, 64);
INPUT_OFFSET(msime_engine_input_candidate_data, translation, 80);
INPUT_OFFSET(msime_engine_input_candidate_data, script_annotation, 96);
INPUT_SIZE(msime_engine_field, 12);
INPUT_OFFSET(msime_engine_field, struct_size, 0);
INPUT_OFFSET(msime_engine_field, op, 4);
INPUT_OFFSET(msime_engine_field, traits, 8);

typedef struct { const char *name; void *address; } msime_engine_go_input_symbol;
#define INPUT_SYMBOL(function) { #function, (void *)&function }
static const msime_engine_go_input_symbol msime_engine_go_input_symbols[] = {
	INPUT_SYMBOL(msime_engine_input_new),
	INPUT_SYMBOL(msime_engine_input_free),
	INPUT_SYMBOL(msime_engine_flush_all),
	INPUT_SYMBOL(msime_engine_input_reload),
	INPUT_SYMBOL(msime_engine_input_key),
	INPUT_SYMBOL(msime_engine_input_command),
	INPUT_SYMBOL(msime_engine_input_select),
	INPUT_SYMBOL(msime_engine_input_select_edge),
	INPUT_SYMBOL(msime_engine_input_view),
	INPUT_SYMBOL(msime_engine_input_candidate),
	INPUT_SYMBOL(msime_engine_input_view_json),
	INPUT_SYMBOL(msime_engine_input_candidates_json),
	INPUT_SYMBOL(msime_engine_input_set_mode),
	INPUT_SYMBOL(msime_engine_input_focus),
	INPUT_SYMBOL(msime_engine_input_reset_cache),
	INPUT_SYMBOL(msime_engine_input_take_events),
	INPUT_SYMBOL(msime_engine_input_typing_effect),
	INPUT_SYMBOL(msime_engine_input_set_key_geometry),
	INPUT_SYMBOL(msime_engine_input_grid_key),
	INPUT_SYMBOL(msime_engine_input_nine_key),
	INPUT_SYMBOL(msime_engine_input_balance_paired),
};

static void *msime_engine_go_input_lookup(const char *name, size_t length) {
	for (size_t i = 0; i < sizeof msime_engine_go_input_symbols / sizeof msime_engine_go_input_symbols[0]; i++) {
		const msime_engine_go_input_symbol *symbol = &msime_engine_go_input_symbols[i];
		if (strlen(symbol->name) == length && memcmp(symbol->name, name, length) == 0) { return symbol->address; }
	}
	return NULL;
}
*/
import "C"

import "unsafe"

func init() {
	registerLinkedTable(func(name string) unsafe.Pointer {
		return C.msime_engine_go_input_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
	})
}
