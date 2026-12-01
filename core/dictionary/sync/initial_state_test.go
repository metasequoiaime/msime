package sync

import "testing"

func TestNewStateBytesCanBeLoadedByGoStateLoader(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	data, err := NewStateBytes("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", key)
	if err != nil {
		t.Fatal(err)
	}
	state, err := LoadCaptureState(data)
	if err != nil || state.Device != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || state.Keys[key.KeyID].KeyID != key.KeyID {
		t.Fatalf("state=%#v err=%v", state, err)
	}
}
