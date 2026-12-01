package sync

import "testing"

func TestConfigSpaceIDIsStableAndBoundToURLAndUsername(t *testing.T) {
	want := "f3dcecd0ebb011d8db615fd43636fe66"
	if got := ConfigSpaceID("https://dav.example.test/dav", "synthetic@example.test"); got != want {
		t.Fatalf("space = %q, want %q", got, want)
	}
	if ConfigSpaceID("https://dav.example.test/other", "synthetic@example.test") == want || ConfigSpaceID("https://dav.example.test/dav", "other@example.test") == want {
		t.Fatal("space ignored its configuration inputs")
	}
}
