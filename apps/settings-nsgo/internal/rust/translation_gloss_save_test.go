//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"strings"
	"testing"
)

func TestHostAPITranslationGlossSaverForwardsBuffersAndEnvelope(t *testing.T) {
	var requestLength, userDataLength uintptr
	response := append([]byte(`{"ok":true,"value":{"saved":1}}`), 0)
	host := &hostAPITransport{
		free: func(pointer *byte) {
			if pointer == nil {
				t.Fatal("free received nil")
			}
		},
		translationGlossSave: func(_ *byte, requestSize uintptr, _ *byte, userDataSize uintptr) *byte {
			requestLength, userDataLength = requestSize, userDataSize
			return &response[0]
		},
	}
	answer, err := (hostAPITranslationGlossSaver{host: host}).SaveTranslationGloss([]byte(`{"target_language":"en"}`), "/synthetic/user")
	if err != nil || string(answer) != strings.TrimSuffix(string(response), "\x00") {
		t.Fatalf("answer = %q, err=%v", answer, err)
	}
	if requestLength != 24 || userDataLength != uintptr(len("/synthetic/user")) {
		t.Fatalf("buffer lengths = %d, %d", requestLength, userDataLength)
	}
}
