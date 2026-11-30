/* This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/. */

/* WP0-D: link the spike's static library into a C program that names functions of both symbol sets, the way an iOS app links libmsime_host_api.a and engine-go's cgo variant names msime_engine_*. Exits 0 when the msime_engine_key_char the program links is the one the client code calls and the ABI versions agree. */
#include <stdint.h>
#include <stdio.h>

typedef struct msime_engine_session msime_engine_session;
typedef struct msime_engine_result msime_engine_result;

uint32_t msime_engine_abi_version(void);
int32_t msime_engine_key_char(msime_engine_session *session, uint8_t character, uint32_t flags, msime_engine_result *result);
uint32_t msime_client_spike_engine_abi_version(void);
uintptr_t msime_client_spike_engine_key_char_address(void);

int main(void) {
    uintptr_t linked = (uintptr_t)&msime_engine_key_char;
    uintptr_t called = msime_client_spike_engine_key_char_address();
    printf("abi: engine %#x, client %#x\n", msime_engine_abi_version(), msime_client_spike_engine_abi_version());
    printf("msime_engine_key_char: linked at %#lx, called by the client code at %#lx\n", (unsigned long)linked, (unsigned long)called);
    return linked == called && msime_engine_abi_version() == msime_client_spike_engine_abi_version() ? 0 : 1;
}
