package svc

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"msime/core/wire"
)

type voiceHotwordsFakeEngine struct {
	pages [][]VoiceDictionaryEntry
}

type voiceHotwordsErrorEngine struct{}

func (voiceHotwordsErrorEngine) UserDictionaryList(string, string, string, string, uint32, uint32) ([]VoiceDictionaryEntry, bool, error) {
	return nil, false, errors.New("busy")
}

func (fake *voiceHotwordsFakeEngine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]VoiceDictionaryEntry, bool, error) {
	if resources != "/resources" || userData != "/user" || cache != "/cache" || dictionaries != "/dictionaries" || limit != voiceHotwordsPageSize {
		return nil, false, context.Canceled
	}
	page := int(offset / voiceHotwordsPageSize)
	if page >= len(fake.pages) {
		return nil, false, nil
	}
	return fake.pages[page], page+1 < len(fake.pages), nil
}

func TestVoiceHotwordsUsesWeightedPinyinRows(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	fake := &voiceHotwordsFakeEngine{pages: [][]VoiceDictionaryEntry{{
		{Kind: "pinyin", Key: "ming tian ke ji", Value: "明天科技", Weight: 1},
		{Kind: "english", Key: "ming", Value: "明", Weight: 100},
		{Kind: "pinyin", Key: "bei jing", Value: "北京", Weight: 10},
	}}}
	voiceHotwordsRegister(core, &Deps{VoiceHotwordsEngine: fake})
	response, err := core.Call(context.Background(), "voice_hotwords", []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"},"limit":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != `{"ok":true,"value":{"hotwords":[{"text":"北京","pinyin":"bei jing"},{"text":"明天科技","pinyin":"ming tian ke ji"}]}}` {
		t.Fatalf("response = %s", response)
	}
}

func TestVoiceHotwordsRejectsInvalidOptions(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	voiceHotwordsRegister(core, &Deps{VoiceHotwordsEngine: &voiceHotwordsFakeEngine{}})
	response, err := core.Call(context.Background(), "voice_hotwords", []byte(`{"options":{"api_version":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != `{"error":"invalid dictionary options","ok":false}` {
		t.Fatalf("response = %s", response)
	}
}

func TestVoiceHotwordsWithoutEngineDoesNotCallRust(t *testing.T) {
	fallback := wire.New(wire.Options{})
	defer fallback.Close()
	method := wire.Method{Name: "voice_hotwords", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}
	called := false
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		called = true
		return map[string]string{"from": "rust"}, nil
	})

	core := wire.New(wire.Options{})
	defer core.Close()
	voiceHotwordsRegister(core, &Deps{Rust: fallback})
	response, err := core.Call(context.Background(), "voice_hotwords", []byte(`{"options":{}}`))
	if err != nil || string(response) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("response = %s, err=%v", response, err)
	}
	if called {
		t.Fatal("voice_hotwords called Rust after engine fallback removal")
	}
}

func TestVoiceHotwordsEngineFailureDoesNotCallRust(t *testing.T) {
	fallback := wire.New(wire.Options{})
	defer fallback.Close()
	method := wire.Method{Name: "voice_hotwords", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}
	called := false
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		called = true
		return map[string]string{"from": "rust"}, nil
	})

	core := wire.New(wire.Options{})
	defer core.Close()
	voiceHotwordsRegister(core, &Deps{Rust: fallback, VoiceHotwordsEngine: voiceHotwordsErrorEngine{}})
	response, err := core.Call(context.Background(), "voice_hotwords", []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"}}`))
	if err != nil || string(response) != `{"error":"dictionary maintenance busy","ok":false}` {
		t.Fatalf("response = %s, err=%v", response, err)
	}
	if called {
		t.Fatal("voice_hotwords called Rust after engine failure")
	}
}
