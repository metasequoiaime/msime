package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type translationGlossSaverFake struct {
	request  []byte
	userData string
}

type translationGlossRustFake struct{ called bool }

func (f *translationGlossRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func (f *translationGlossSaverFake) SaveTranslationGloss(request []byte, userData string) ([]byte, error) {
	f.request = append([]byte(nil), request...)
	f.userData = userData
	return []byte(`{"ok":true,"value":{"saved":2}}`), nil
}

func TestTranslationGlossSaveUsesInjectedSaver(t *testing.T) {
	saver := &translationGlossSaverFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	translationGlossSaveRegister(c, &Deps{TranslationGlossSaver: saver})
	request := `{"target_language":"en","translations":[]}`
	raw, err := c.Call(context.Background(), "translation_gloss_save", []byte(`{"request":`+request+`,"user_data":"/synthetic/user"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"saved":2}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(saver.request) != request || saver.userData != "/synthetic/user" {
		t.Fatalf("saver received request=%s user_data=%q", saver.request, saver.userData)
	}
}

func TestTranslationGlossSaveDoesNotFallBackToRustWithoutSaver(t *testing.T) {
	runner := &translationGlossRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	translationGlossSaveRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "translation_gloss_save", []byte(`{"request":{},"user_data":"/synthetic/user"}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, called=%v", raw, err, runner.called)
	}
}

func TestTranslationGlossSaveRejectsOversizedRequestBeforeSaver(t *testing.T) {
	saver := &translationGlossSaverFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	translationGlossSaveRegister(c, &Deps{TranslationGlossSaver: saver})
	request, err := json.Marshal(map[string]string{"padding": string(make([]byte, translationGlossSaveRequestLimit))})
	if err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]json.RawMessage{"request": request, "user_data": json.RawMessage(`"/synthetic/user"`)})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "translation_gloss_save", params)
	if err != nil || string(raw) != `{"error":"invalid translation persistence buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if saver.request != nil {
		t.Fatal("oversized request reached saver")
	}
}
