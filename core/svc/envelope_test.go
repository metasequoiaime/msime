package svc

import (
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestEnvelopesAreTheDispatchersBytes(t *testing.T) {
	type ordered struct {
		Z string `json:"z"`
		A int    `json:"a"`
	}
	for _, c := range []struct {
		got  []byte
		want string
	}{
		{OK(nil), `{"ok":true,"value":null}`},
		{OK(ordered{"<&>\u2028", 1}), `{"ok":true,"value":{"z":"<&>` + "\u2028" + `","a":1}}`},
		{OK(map[string]any{"b": 1.0, "a": []any{}}), `{"ok":true,"value":{"a":[],"b":1.0}}`},
		{OK(json.RawMessage(`{"kept" : 1}`)), `{"ok":true,"value":{"kept" : 1}}`},
		{Err("code", nil), `{"error":"code","ok":false}`},
		{Err("code", map[string]any{"z": 1, "detail": "d"}), `{"detail":"d","error":"code","ok":false,"z":1}`},
		{Err("code", map[string]any{"ok": true, "error": "other"}), `{"error":"code","ok":false}`},
		{Err("code", ordered{"x", 2}), `{"a":2,"error":"code","ok":false,"z":"x"}`},
		{Err("code", json.RawMessage(`{"m":[1]}`)), `{"error":"code","m":[1],"ok":false}`},
		{Err("code", []int{1}), `{"error":"code","ok":false}`},
		{Err("code", "text"), `{"error":"code","ok":false}`},
		{InvalidParams("m", "d"), `{"detail":"d","error":"dispatch_invalid_params","method":"m","ok":false}`},
		{UnknownMethod("x.y"), `{"error":"dispatch_unknown_method","method":"x.y","ok":false}`},
		{OK(make(chan int)), `{"error":"internal runtime failure","ok":false}`},
	} {
		if string(c.got) != c.want {
			t.Errorf("%s, want %s", c.got, c.want)
		}
	}
}

// A handler's envelope comes back from a wire core as the same bytes: Result hands wire the value or the failure, and wire writes a failure's members in key order as serde_json does.
func TestEnvelopeResultRoundTripsThroughWire(t *testing.T) {
	for _, env := range [][]byte{
		OK(map[string]any{"b": []any{1.5, "x"}, "a": nil}),
		Err("svc_code", map[string]any{"z": []int{1}, "a": map[string]string{"k": "v"}}),
		InvalidParams("m", "invalid type: string \"\\u{7}\", expected u8 at line 1 column 3"),
	} {
		v, err := Result(env)
		var back []byte
		if err != nil {
			back = wire.EncodeErr(err)
		} else {
			back = wire.EncodeOK(v)
		}
		if string(back) != string(env) {
			t.Errorf("%s came back as %s", env, back)
		}
	}
	if _, err := Result([]byte("not json")); err == nil || string(wire.EncodeErr(err)) != `{"error":"internal runtime failure","ok":false}` {
		t.Errorf("a malformed envelope: %v", err)
	}
}
