package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type voiceHotwordsRouteEngine struct{}

func (voiceHotwordsRouteEngine) UserDictionaryList(string, string, string, string, uint32, uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	return []svc.VoiceDictionaryEntry{{Kind: "pinyin", Key: "ming tian", Value: "明天", Weight: 1}}, false, nil
}

func TestVoiceHotwordsRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("desktop route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{VoiceHotwordsEngine: voiceHotwordsRouteEngine{}})
	method, ok := methodCore.Lookup("voice_hotwords")
	if !ok {
		t.Fatal("voice_hotwords is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{VoiceHotwordsEngine: voiceHotwordsRouteEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("voice_hotwords") != router.Go {
		t.Fatalf("default route = %s", selected.State("voice_hotwords"))
	}
	raw, err := selected.Call(context.Background(), "voice_hotwords", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"hotwords":[{"text":"明天","pinyin":"ming tian"}]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "voice_hotwords=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{VoiceHotwordsEngine: voiceHotwordsRouteEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("voice_hotwords") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("voice_hotwords"))
	}
	raw, err = rolled.Call(context.Background(), "voice_hotwords", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
