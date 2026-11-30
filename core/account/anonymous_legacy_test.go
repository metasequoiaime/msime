package account

import (
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func legacyAnonymousOracle(t *testing.T) string {
	t.Helper()
	oracle := os.Getenv("MSIME_ACCOUNT_ANONYMOUS_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original Rust anonymous store required")
	}
	return oracle
}

func TestAnonymousSessionLegacyInteroperation(t *testing.T) {
	oracle := legacyAnonymousOracle(t)
	store := NewAnonymousSessionStorage(t.TempDir())
	for _, expiry := range []uint64{0, 1, 978307200000, 1779541767891, math.MaxUint64} {
		saved := syntheticSavedSession(t)
		saved.ExpiresAtUnixMS = expiry
		if err := store.Save(saved); err != nil {
			t.Fatal(err)
		}
		native, err := encodeSession(NativeLayout, saved)
		if err != nil {
			t.Fatal(err)
		}
		original := legacyFileOperation(t, oracle, store.files.Directory(), "anonymous_load", "native", nil, "")
		if !reflect.DeepEqual(original, goldenJSONValue(t, native)) {
			t.Fatal("original Rust read a different Go anonymous session")
		}
		legacyFileOperation(t, oracle, store.files.Directory(), "anonymous_save", "native", &saved, "")
		if loaded, err := store.Load(); err != nil || loaded == nil || !reflect.DeepEqual(*loaded, saved) {
			t.Fatalf("Go read a different original Rust anonymous session: %v", err)
		}
	}
	identity, err := AnonymousIdentityInDirectory(store.files.Directory()).Ensure()
	if err != nil || !identity.valid() {
		t.Fatal(err)
	}
	if saved := legacyFileOperation(t, oracle, store.files.Directory(), "identity_saved", "native", nil, ""); saved != true {
		t.Fatal("original Rust did not recognize the published anonymous identity")
	}
	legacyFileOperation(t, oracle, store.files.Directory(), "anonymous_clear", "native", nil, "")
	if loaded, err := store.Load(); err != nil || loaded != nil {
		t.Fatal("original Rust clear retained the Go anonymous session")
	}
	if saved, err := AnonymousIdentityInDirectory(store.files.Directory()).Saved(); err != nil || saved == nil || !reflect.DeepEqual(*saved, identity) {
		t.Fatal("original Rust clear removed the reusable identity")
	}
}

func TestAnonymousSessionLegacyDecoderBoundaries(t *testing.T) {
	oracle := legacyAnonymousOracle(t)
	store := NewAnonymousSessionStorage(t.TempDir())
	valid, err := encodeSession(NativeLayout, syntheticSavedSession(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		string(valid),
		strings.Replace(string(valid), `"tokens":`, `"tokens":null,"tokens":`, 1),
		strings.Replace(string(valid), `"expires_at_unix_ms":`, `"expires_at_unix_ms":0,"expires_at_unix_ms":`, 1),
		strings.Replace(string(valid), `"user":`, `"user":null,"user":`, 1),
		strings.Replace(string(valid), `"token_type":"Bearer"`, `"token_type":"invalid","token_type":"Bearer"`, 1),
		`{"tokens":` + syntheticTokensJSON() + `,"expiresAt":1}`,
		`[` + syntheticTokensJSON() + `,1]`,
		`[` + syntheticTokensJSON() + `,1,null]`,
		`[` + syntheticTokensJSON() + `,1,[]]`,
		`{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"unknown":false,"unknown":true}`,
	} {
		if err := store.files.writePrivate(AnonymousSessionFile, []byte(data)); err != nil {
			t.Fatal(err)
		}
		original := legacyFileOutcome(t, oracle, store.files.Directory(), "anonymous_load", "native", nil, "")
		saved, err := store.Load()
		if code, refused := original["error"]; refused {
			if err != Storage || code != Storage.Code() {
				t.Fatalf("anonymous decoder refusal differs: Go=%v, Rust=%v", err, code)
			}
			continue
		}
		if err != nil || saved == nil {
			t.Fatalf("Go refused an original Rust anonymous document: %v", err)
		}
		encoded, err := encodeSession(NativeLayout, *saved)
		if err != nil || !reflect.DeepEqual(original["value"], goldenJSONValue(t, encoded)) {
			t.Fatal("anonymous decoder result differs from original Rust")
		}
	}
}
