package svc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShuangpinKeyHintsUseRustProfileTables(t *testing.T) {
	response := shuangpinKeyHints(&Request{Method: "shuangpin_key_hints", Params: []byte(`"xiaohe"`)})
	var envelope struct {
		OK    bool              `json:"ok"`
		Value map[string]string `json:"value"`
	}
	if err := json.Unmarshal(response, &envelope); err != nil || !envelope.OK {
		t.Fatalf("response = %s", response)
	}
	if envelope.Value["K"] != "ing uai" || envelope.Value["V"] != "zh / ui ü" || envelope.Value["T"] != "ue üe" {
		t.Fatalf("xiaohe hints = %#v", envelope.Value)
	}
	if _, ok := envelope.Value[";"]; ok {
		t.Fatal("xiaohe unexpectedly labels semicolon")
	}
}

func TestShuangpinZeroInitialsAndUnknownProfile(t *testing.T) {
	response := shuangpinZeroInitials(&Request{Method: "shuangpin_zero_initials", Params: []byte(`"microsoft"`)})
	if string(response) == `{"ok":true,"value":{}}` || !json.Valid(response) {
		t.Fatalf("microsoft zero initials = %s", response)
	}
	unknown := shuangpinZeroInitials(&Request{Method: "shuangpin_zero_initials", Params: []byte(`"unknown"`)})
	if string(unknown) != `{"ok":true,"value":{}}` {
		t.Fatalf("unknown zero initials = %s", unknown)
	}
}

func TestShuangpinHintsRejectOversizedProfile(t *testing.T) {
	params, err := json.Marshal(strings.Repeat("x", shuangpinHintsProfileLimit+1))
	if err != nil {
		t.Fatal(err)
	}
	response := shuangpinKeyHints(&Request{Method: "shuangpin_key_hints", Params: params})
	if string(response) != `{"error":"invalid shuangpin profile buffer","ok":false}` {
		t.Fatalf("oversized profile = %s", response)
	}
}
