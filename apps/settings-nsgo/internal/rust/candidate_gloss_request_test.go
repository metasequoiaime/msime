//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import "testing"

func TestHostAPICandidateGlossProcessorForwardsBuffers(t *testing.T) {
	var requestLength, resourcesLength uintptr
	response := append([]byte(`{"ok":true,"value":{"generation":7}}`), 0)
	host := &hostAPITransport{
		free: func(*byte) {},
		candidateGlossRequest: func(_ *byte, requestSize uintptr, _ *byte, resourcesSize uintptr) *byte {
			requestLength, resourcesLength = requestSize, resourcesSize
			return &response[0]
		},
	}
	answer, err := (hostAPICandidateGlossProcessor{host: host}).ProcessCandidateGloss([]byte(`{"generation":7}`), "/synthetic/resources")
	if err != nil || string(answer) != `{"ok":true,"value":{"generation":7}}` {
		t.Fatalf("answer = %q, err=%v", answer, err)
	}
	if requestLength != 16 || resourcesLength != uintptr(len("/synthetic/resources")) {
		t.Fatalf("buffer lengths = %d, %d", requestLength, resourcesLength)
	}
}
