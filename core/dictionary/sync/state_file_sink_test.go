package sync

import "testing"

func TestWriteAndReadStoredStateUsePrivateAtomicFile(t *testing.T) {
	directory := t.TempDir() + "/state"
	state := []byte(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	if err := WriteStoredState(directory, "https://dav.example.test/", "space", state); err != nil {
		t.Fatal(err)
	}
	stored, err := ReadStoredState(directory)
	if err != nil || stored.Relay != "https://dav.example.test" || stored.Space != "space" || string(stored.State) != string(state) {
		t.Fatalf("stored=%#v err=%v", stored, err)
	}
}
