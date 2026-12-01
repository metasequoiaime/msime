package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDictionarySyncTrustRemoteKeepsIdentityAndClearsRemoteState(t *testing.T) {
	directory := t.TempDir()
	state := []byte(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","ledger":{"epoch":2},"outbox":{"x":true},"applied":["x"],"unappliable":{"x":true},"acked":9,"cleanup":[{"epoch":1}],"guard":{"deletions":5},"keys":[{"key_id":"keep"}],"schedule":{"next_pull_ms":42}}`)
	if err := os.WriteFile(filepath.Join(directory, dictionarySyncStateFile), state, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, dictionarySyncWebDAVStateFile), []byte("synthetic-cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dictionarySyncTrustRemote(directory); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, dictionarySyncStateFile))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"device": `"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`, "ledger": "null", "outbox": "{}", "applied": "null", "unappliable": "{}", "acked": "0", "cleanup": "[]", "guard": "null"} {
		if string(got[key]) != want {
			t.Fatalf("%s=%s, want %s", key, got[key], want)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, dictionarySyncWebDAVStateFile)); !os.IsNotExist(err) {
		t.Fatalf("webdav state remains, err=%v", err)
	}
}
