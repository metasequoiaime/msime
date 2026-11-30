package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestResourcePacksListsMissingPublishedPacks(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePacksRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "resource_packs", []byte(`{"state_root":"/state"}`))
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		OK    bool                     `json:"ok"`
		Value []map[string]interface{} `json:"value"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	if !reply.OK || len(reply.Value) < 10 {
		t.Fatalf("resource pack list = %s", raw)
	}
	if reply.Value[0]["id"] != "japanese" || reply.Value[0]["state"] != "missing" {
		t.Fatalf("first resource pack = %s", raw)
	}
	if schemes, ok := reply.Value[0]["schemes"].([]interface{}); !ok || len(schemes) != 1 || schemes[0] != "japanese" {
		t.Fatalf("japanese schemes = %s", raw)
	}
}

func TestResourcePacksIsIncludedInAreaRegistration(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, &Deps{})
	if _, ok := core.Lookup("resource_packs"); !ok {
		t.Fatal("resource_packs is missing from Register")
	}
}

func TestResourcePacksRejectsInvalidRequest(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePacksRegister(core, &Deps{})
	for _, test := range []struct {
		params string
		want   string
	}{
		{`{"state_root":"relative"}`, `{"error":"invalid state root","ok":false}`},
		{`{}`, `{"error":"invalid state root","ok":false}`},
		{`[]`, `{"error":"invalid resource pack request","ok":false}`},
		{`{"state_root":"/state","extra":true}`, `{"error":"invalid resource pack request","ok":false}`},
	} {
		raw, err := core.Call(context.Background(), "resource_packs", []byte(test.params))
		if err != nil || string(raw) != test.want {
			t.Fatalf("params %s = %s, err=%v", test.params, raw, err)
		}
	}
}
