package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"

	"msime/core/dictionary/scel"
	"msime/core/wire"
)

func TestDictionaryScelTextUsesGoDecoder(t *testing.T) {
	bytes := make([]byte, 0)
	encoded := base64.StdEncoding.EncodeToString(bytes)
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryScelTextRegister(c, nil)
	raw, err := c.Call(context.Background(), "dictionary_scel_text", []byte(`{"bytes_base64":"`+encoded+`"}`))
	if err != nil || string(raw) != `{"error":"dictionary_scel_unsupported","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	request, err := json.Marshal(map[string]string{"bytes_base64": base64.StdEncoding.EncodeToString(make([]byte, scel.MaxBytes+1))})
	if err != nil {
		t.Fatal(err)
	}
	raw, err = c.Call(context.Background(), "dictionary_scel_text", request)
	if err != nil || string(raw) != `{"error":"dictionary_too_large","ok":false}` {
		t.Fatalf("large request = %s, err=%v", raw, err)
	}
}
