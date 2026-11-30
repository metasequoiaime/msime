package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestVoiceHotwordRouteAnswersThroughSvc(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, &Deps{})
	response, err := core.Call(context.Background(), "voice_hotword_correct", []byte(`{"text":"我在名天科技上班","hotwords":[{"text":"明天科技","pinyin":"ming tian ke ji"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != `{"ok":true,"value":{"text":"我在明天科技上班"}}` {
		t.Fatalf("response = %s", response)
	}
}

func TestVoiceHotwordRouteRejectsUnboundedRequests(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, &Deps{})
	for _, request := range []string{
		`{"text":"` + strings.Repeat("中", 65_537) + `","hotwords":[]}`,
		`{"text":"名天","hotwords":[{"text":"明天","pinyin":"` + strings.Repeat("m", 1_025) + `"}]}`,
	} {
		response, err := core.Call(context.Background(), "voice_hotword_correct", []byte(request))
		if err != nil {
			t.Fatal(err)
		}
		if string(response) != `{"error":"invalid voice hotword correction request","ok":false}` {
			t.Fatalf("response = %s", response)
		}
	}
}
