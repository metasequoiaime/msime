// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build cgo && (msime_engine_static || ios)

package msimeengine

// The cgo variant for programs that link the C library instead of loading it: an iOS app's Go c-archive (with libmsime_engine.a, or during the transition the libmsime_host_api.a that already re-exports msime_engine_*) and Android's :core c-shared library (with libmsime_engine.so as a DT_NEEDED dependency). The 38 functions are resolved by the linker, here and in the final link, and Library calls them through the same purego bindings as the dlopen variant, so the Library API does not change.
//
// The variant is selected by cgo && (msime_engine_static || ios), and load_unix.go and load_windows.go carry the exact negation, so one loader is always built. Android's build passes -tags msime_engine_static. iOS needs no tag: an iOS app cannot dlopen the engine, GOOS=ios requires cgo, and nsgo build -embed -target ios replaces the go build -tags with its own (nsgoembed, plus ios for the Mac Catalyst slices, which are GOOS=darwin), so a tag the app sets would never reach that build; the ios build tag is set for GOOS=ios and for those Catalyst slices alike.
//
// Open loads nothing in this variant: its path must still be absolute and name an existing file, the image the functions are linked into (os.Executable() for an executable or an iOS app, the c-shared library's own path on Android), which Path and error messages report. The library to link is -lmsime_engine; the build supplies its directory with CGO_LDFLAGS=-L<dir> when Go runs the final link itself (c-shared, an executable, go test). A c-archive leaves the symbols undefined and the host's link resolves them.
//
// This file's C table holds the 38 functions of ABI 1.1. A function group of a later ABI minor version (groups.go) brings its own load_cgo_<group>.go with the same build constraint: a cgo preamble that includes msime_engine.h, a static table of the group's functions built with the same { name, &function } entries, and a lookup function, all with names unique to the group (for example msime_engine_go_<group>_lookup, since cgo generates one package-wide wrapper per C name a file uses), plus an init() that passes a Go function calling that lookup to registerLinkedTable. lookupSymbol searches every registered table, so this file does not change when a group is added.

/*
#cgo CFLAGS: -I${SRCDIR}/../include
#cgo LDFLAGS: -lmsime_engine
#include <stddef.h>
#include <string.h>
#include "msime_engine.h"

typedef struct {
	const char *name;
	void *address;
} msime_engine_go_symbol;

#define MSIME_ENGINE_GO_SYMBOL(function) { #function, (void *)&function }

static const msime_engine_go_symbol msime_engine_go_symbols[] = {
	MSIME_ENGINE_GO_SYMBOL(msime_engine_abi_version),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_version),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_last_error),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_string_free),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_set_log_callback),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_prepare_runtime),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_prepare_runtime_for),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_flush_learning),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_release_caches),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_close_databases),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_preload_model),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_user_dict_list),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_user_dict_validate),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_user_dict_edit),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_reset_learning),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_reset_learning_for),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_session_new),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_session_free),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_switch_scheme),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_set_int),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_set_string),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_reset_context),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_key_char),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_candidate_key),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_key_punct),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_command),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_set_caret),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_state_get),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_candidate_get),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_expand_candidates),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_state_json),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_select),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_select_edge),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_finish),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_pin),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_remove),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_fix_position),
	MSIME_ENGINE_GO_SYMBOL(msime_engine_clear_position),
};

// The address of the linked function called name (length bytes, not NUL-terminated), or NULL when the table has none.
static void *msime_engine_go_lookup(const char *name, size_t length) {
	for (size_t i = 0; i < sizeof msime_engine_go_symbols / sizeof msime_engine_go_symbols[0]; i++) {
		const char *candidate = msime_engine_go_symbols[i].name;
		if (strlen(candidate) == length && memcmp(candidate, name, length) == 0) {
			return msime_engine_go_symbols[i].address;
		}
	}
	return NULL;
}
*/
import "C"

import (
	"fmt"
	"os"
	"unsafe"
)

// linkedImage is the handle loadLibrary returns: there is no library handle, the functions are part of the program.
const linkedImage uintptr = 1

// linkedTables are the lookups of the C symbol tables linked into the program, the ABI 1.1 table first and then one per group file in registration order. Each returns the address of the function called name, or nil when its table has none.
var linkedTables = []func(name string) unsafe.Pointer{lookupV1}

func init() { staticVariant = true }

// registerLinkedTable adds a group's C symbol table to the ones lookupSymbol searches. Group files call it from init(), before any Open.
func registerLinkedTable(lookup func(name string) unsafe.Pointer) {
	linkedTables = append(linkedTables, lookup)
}

func lookupV1(name string) unsafe.Pointer {
	return C.msime_engine_go_lookup((*C.char)(unsafe.Pointer(unsafe.StringData(name))), C.size_t(len(name)))
}

func loadLibrary(path string) (uintptr, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, err
	}
	return linkedImage, nil
}

func lookupSymbol(handle uintptr, name string) (uintptr, error) {
	if handle != linkedImage {
		return 0, fmt.Errorf("handle %#x is not the linked image", handle)
	}
	for _, lookup := range linkedTables {
		if address := lookup(name); address != nil {
			return uintptr(address), nil
		}
	}
	return 0, fmt.Errorf("%s is not linked into this program", name)
}
