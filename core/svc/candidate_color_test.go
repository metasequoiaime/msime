package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestCandidateColorUpdateUsesSharedPatchRules(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateColorRegister(c, &Deps{})
	picked, err := c.Call(context.Background(), "candidate_color_update", []byte(`{"current":"native","value":"#7b3fbf"}`))
	if err != nil || string(picked) != `{"ok":true,"value":{"selected_text":"#7B3FBF","global_theme":"custom","base":"system","reset_skins":true}}` {
		t.Fatalf("picked = %s, err=%v", picked, err)
	}
	cleared, err := c.Call(context.Background(), "candidate_color_update", []byte(`{"current":"night","value":null}`))
	if err != nil || string(cleared) != `{"ok":true,"value":{"selected_text":null,"reset_skins":false}}` {
		t.Fatalf("cleared = %s, err=%v", cleared, err)
	}
	invalid, err := c.Call(context.Background(), "candidate_color_update", []byte(`{"value":false}`))
	if err != nil || string(invalid) != `{"error":"invalid candidate color request","ok":false}` {
		t.Fatalf("invalid = %s, err=%v", invalid, err)
	}
}
