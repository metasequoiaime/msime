package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestNineKeyShuangpinLayoutReturnsGoProjection(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	nineKeyShuangpinLayoutRegister(c, nil)
	raw, err := c.Call(context.Background(), "nine_key_shuangpin_layout", []byte(`{"profile":"migala3"}`))
	if err != nil || !containsJSON(raw, `"effective":"migala3"`) || !containsJSON(raw, `"zero_initials":{"a":"22"`) {
		t.Fatalf("layout=%s err=%v", raw, err)
	}
}

func TestNineKeyShuangpinLayoutRejectsMalformedRequests(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	nineKeyShuangpinLayoutRegister(c, nil)
	for _, request := range []string{`{}`, `{"profile":"future"}`, `{"profile":"migala3","extra":true}`} {
		raw, err := c.Call(context.Background(), "nine_key_shuangpin_layout", []byte(request))
		if err != nil || string(raw) != `{"error":"invalid nine-key shuangpin request","ok":false}` {
			t.Fatalf("request=%s response=%s err=%v", request, raw, err)
		}
	}
}
