package resources

import "testing"

func TestResourcePackSetReturnsDirectLockFormats(t *testing.T) {
	for _, id := range []string{"japanese", "wubi", "language-dictionaries", "handwriting", "settled-model", "local-translation", "offline-glosses", "pronunciations", "target-pronunciations", "rerank-model-small"} {
		set, ok := ResourcePackSet(id)
		if !ok || len(set.Artifacts) == 0 {
			t.Fatalf("pack %q = ok %v, artifacts %d", id, ok, len(set.Artifacts))
		}
		if err := set.Validate(); err != nil {
			t.Fatalf("pack %q: %v", id, err)
		}
	}
	if _, ok := ResourcePackSet("voice-runtime"); ok {
		t.Fatal("archive lock unexpectedly exposed as direct resource set")
	}
}

func TestKnownResourcePackIncludesCurrentFormatsButRejectsUnknown(t *testing.T) {
	for _, id := range []string{"grammar-model-wanxiang", "voice-runtime", "japanese"} {
		if !KnownResourcePack(id) {
			t.Fatalf("known resource pack %q was rejected", id)
		}
	}
	if KnownResourcePack("unknown") {
		t.Fatal("unknown resource pack was accepted")
	}
}

func TestEveryKnownResourcePackHasGoVerificationSet(t *testing.T) {
	for _, status := range ResourcePackStatuses(t.TempDir()) {
		if _, ok := ResourcePackVerificationSet(status.ID); !ok {
			t.Fatalf("known resource pack %q has no Go verification set", status.ID)
		}
	}
}
