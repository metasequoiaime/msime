// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

//! WP0-D spike (`.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md`, 2.4): a library that links msime-engine-capi as an rlib and exports its own `msime_client_*` functions, standing in for libmsime_host_api during the transition. Nothing here names the 38 `msime_engine_*` functions for export; whether they appear in the cdylib and the staticlib anyway is what the spike measures (`docs/measurements/2026-11-go-core-p0/dual-export.md`).
//!
//! The functions below call into engine-capi so that a host can check that both symbol sets reach the same engine: a session made with `msime_engine_session_new` is driven through `msime_client_spike_key_char`, and the thread-local error it leaves is read back through `msime_engine_last_error`.

// The workspace denies unsafe code; this crate is a C ABI boundary like engine-capi, and every pointer it forwards is a contract the compiler cannot check.
#![allow(unsafe_code)]

use msime_engine_capi::{msime_engine_result, msime_engine_session};

/// The ABI version engine-capi reports, read through this library's own symbol set.
#[no_mangle]
pub extern "C" fn msime_client_spike_engine_abi_version() -> u32 {
    msime_engine_capi::msime_engine_abi_version()
}

/// The address of the `msime_engine_key_char` this library's client code calls. A host compares it with the address its loader resolves for the exported `msime_engine_key_char`: equal means one implementation in one image, not a second copy.
#[no_mangle]
pub extern "C" fn msime_client_spike_engine_key_char_address() -> usize {
    msime_engine_capi::msime_engine_key_char as *const () as usize
}

/// `msime_engine_key_char` reached through the client symbol set, on a session the host created through the engine symbol set.
///
/// # Safety
/// Same as `msime_engine_key_char`: `session` is a live handle from `msime_engine_session_new` of this library, and `result` is NULL or writable under the `struct_size` rule.
#[no_mangle]
pub unsafe extern "C" fn msime_client_spike_key_char(
    session: *mut msime_engine_session,
    character: u8,
    flags: u32,
    result: *mut msime_engine_result,
) -> i32 {
    // SAFETY: the caller's contract is the one msime_engine_key_char documents.
    unsafe { msime_engine_capi::msime_engine_key_char(session, character, flags, result) }
}
