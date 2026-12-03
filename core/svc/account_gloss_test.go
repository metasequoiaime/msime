package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

type accountGlossNativeFake struct {
	answer []byte
	calls  int
}

func (f *accountGlossNativeFake) AccountGloss([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestAccountGlossUsesNativeBoundaryWhenAvailable(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fake := &accountGlossNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	accountGlossRegister(c, &Deps{AccountGlossEngine: fake})
	raw, err := c.Call(context.Background(), "account_gloss", []byte(`{"operation":"request","texts":["合成"],"source_lang":"zh","target_lang":"en"}`))
	if err != nil || string(raw) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("response=%s err=%v calls=%d", raw, err, fake.calls)
	}
}

func TestAccountGlossBuildsRequestAndParsesResponse(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	accountGlossRegister(c, nil)
	raw, err := c.Call(context.Background(), "account_gloss", []byte(`{"operation":"request","texts":["水杉"],"source_lang":"zh","target_lang":"en"}`))
	if err != nil || !containsJSON(raw, `"path":"/v1/translate"`) || !containsJSON(raw, `source_lang`) {
		t.Fatalf("request=%s err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "account_gloss", []byte(`{"operation":"parse","texts":["苹果","香蕉"],"status":200,"body":"{\"code\":200,\"data\":[\"apple\",\"香蕉\"]}"}`))
	if err != nil || !containsJSON(raw, `"translations":["apple",null]`) {
		t.Fatalf("parse=%s err=%v", raw, err)
	}
}

func TestAccountGlossPropagatesRetryAfterOnRateLimit(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	accountGlossRegister(c, nil)
	raw, err := c.Call(context.Background(), "account_gloss", []byte(`{"operation":"parse","texts":["苹果"],"status":429,"retry_after":"+12","body":"{}"}`))
	if err != nil || string(raw) != `{"error":"account_rate_limited","ok":false,"retry_after_seconds":12}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
