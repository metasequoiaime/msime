package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestKeyboardSkinTrialWithoutPendingRecordReturnsCurrentRevision(t *testing.T) {
	directory := t.TempDir()
	core := wire.New(wire.Options{})
	defer core.Close()
	keyboardSkinTrialRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "keyboard_skin_trial", []byte(`{"directory":"`+directory+`","action":{"operation":"restore_pending"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"revision":0}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestKeyboardSkinTrialRejectsInvalidRecordAndRequest(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "KeyboardSkinTrial.json"), []byte(`{"id":"bad"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	keyboardSkinTrialRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "keyboard_skin_trial", []byte(`{"directory":"`+directory+`","action":{"operation":"restore_pending"}}`))
	if err != nil || string(raw) != `{"error":"community_trial_format","ok":false}` {
		t.Fatalf("record response=%s err=%v", raw, err)
	}
	raw, err = core.Call(context.Background(), "keyboard_skin_trial", []byte(`{"directory":"relative","action":{"operation":"restore_pending"}}`))
	if err != nil || string(raw) != `{"error":"community_storage","ok":false}` {
		t.Fatalf("path response=%s err=%v", raw, err)
	}
}
