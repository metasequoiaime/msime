package credentials

import (
	"strings"
	"testing"
	"uuid"
)

func TestDoubaoAuthHeadersSelectModeAndTrimValues(t *testing.T) {
	for _, test := range []struct {
		mode   string
		legacy bool
	}{
		{"api_key", false}, {"legacy", true}, {"", false},
	} {
		headers, ok := DoubaoAuthHeaders(test.mode, "synthetic-app", " synthetic-token ", " fixture-resource ")
		wantHeaders := 3
		if test.legacy {
			wantHeaders = 4
		}
		if !ok || len(headers) != wantHeaders {
			t.Fatalf("mode %q: headers=%v ok=%v", test.mode, headers, ok)
		}
		if _, err := uuid.Parse(headers[1][1]); err != nil {
			t.Fatalf("request id = %q: %v", headers[1][1], err)
		}
		seen := map[string]string{}
		for _, header := range headers {
			seen[header[0]] = header[1]
		}
		if (seen["x-api-key"] != "") == test.legacy || (seen["x-api-app-key"] != "") != test.legacy {
			t.Fatalf("mode %q headers = %v", test.mode, seen)
		}
		if seen["x-api-resource-id"] != "fixture-resource" {
			t.Fatalf("resource = %q", seen["x-api-resource-id"])
		}
	}
}

func TestDoubaoAuthHeadersRejectMalformedCredentialsWithoutEchoingThem(t *testing.T) {
	for _, value := range []string{"", "***", "<stored>", "injected\r\nheader", "密钥"} {
		if headers, ok := DoubaoAuthHeaders("api_key", "ignored", value, "resource"); ok || headers != nil {
			t.Fatalf("token %q accepted: %v", value, headers)
		}
	}
	if headers, ok := DoubaoAuthHeaders("legacy", "应用", "synthetic-token", "resource"); ok || headers != nil {
		t.Fatalf("non-ASCII app id accepted: %v", headers)
	}
	if headers, ok := DoubaoAuthHeaders("unknown", "app", "synthetic-token", "resource"); ok || headers != nil {
		t.Fatalf("unknown mode accepted: %v", headers)
	}
	if _, ok := DoubaoAuthHeaders("api_key", "ignored", strings.Repeat("x", 8193), "resource"); ok {
		t.Fatal("oversize token accepted")
	}
}
