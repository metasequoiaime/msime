package svc

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestCommunitySkinInstallUsesGoTrialAndStableLibraryID(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	communitySkinInstallRegister(c, &Deps{})
	request := `{"directory":"` + filepath.ToSlash(directory) + `","id":"123e4567-e89b-12d3-a456-426614174000","name":"合成皮肤","design":` + mustJSON(t, prefs.DefaultTouchKeyboardSkinDesign()) + `}`
	raw, err := c.Call(context.Background(), "community_skin_install", []byte(request))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Skin struct {
				ID string `json:"id"`
			} `json:"skin"`
			Trial struct {
				ID string `json:"id"`
			} `json:"trial"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if envelope.Value.Skin.ID != "123e4567-e89b-12d3-a456-426614174000" || envelope.Value.Trial.ID == "" {
		t.Fatalf("response = %s", raw)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
