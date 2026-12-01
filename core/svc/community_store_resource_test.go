package svc

import (
	"context"
	"strings"
	"testing"
)

func TestCommunityStoreResourceReadUsesGoBoundary(t *testing.T) {
	rust := &communityStoreRustFake{}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_list","kind":"dictionary","scope":"","search":"","offset":0}}`)}, &Deps{Rust: rust})
	if string(raw) != `{"error":"community_unavailable","ok":false}` || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
	invalid := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_list","kind":"unknown","scope":"","search":"","offset":0}}`)}, &Deps{Rust: rust})
	if !strings.Contains(string(invalid), "community_invalid") || rust.called("community") {
		t.Fatalf("invalid response=%s calls=%v", invalid, rust.calls)
	}
}
