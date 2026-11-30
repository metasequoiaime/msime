//go:build unix

package online

import "testing"

func TestCloudClipboardValidationKeepsProviderOperationBoundary(t *testing.T) {
	if got := ValidateCloudClipboardRequest([]byte(`{"operation":"devices"}`)); got != "" {
		t.Fatalf("devices validation = %q", got)
	}
	if got := ValidateCloudClipboardRequest([]byte(`{"operation":"add","text":"safe\u0000text"}`)); got == "" {
		t.Fatal("accepted a NUL in clipboard text")
	}
	if got := ValidateCloudClipboardRequest([]byte(`{"operation":"approve","device_id":"abcd"}`)); got == "" {
		t.Fatal("accepted a short device id")
	}
}
