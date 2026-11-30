package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestClipboardHistoryRoutesUseGoAndCanRollBackIndividually(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	directory := t.TempDir()
	params := map[string][]byte{
		"capture_clipboard_history": []byte(`{"directory":"` + directory + `","text":"synthetic"}`),
		"load_clipboard_history":    mustJSON(t, directory),
		"remove_clipboard_history":  []byte(`{"directory":"` + directory + `","text":"synthetic"}`),
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "darwin"})
		for name := range params {
			method, ok := methodCore.Lookup(name)
			if !ok {
				t.Fatal("method not registered: ", name)
			}
			methodName := name
			fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
				return map[string]string{"phase2_owner": "rust", "method": methodName}, nil
			})
		}
		return fallback
	}

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for name, request := range params {
		if selected.State(name) != router.Go {
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, request)
		if err != nil || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}

	t.Setenv(router.EnvRoute, "load_clipboard_history=rust")
	rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("load_clipboard_history") != router.Rust || rolled.State("capture_clipboard_history") != router.Go || rolled.State("remove_clipboard_history") != router.Go {
		t.Fatalf("individual rollback changed routes: capture=%s load=%s remove=%s", rolled.State("capture_clipboard_history"), rolled.State("load_clipboard_history"), rolled.State("remove_clipboard_history"))
	}
	raw, err := rolled.Call(context.Background(), "load_clipboard_history", params["load_clipboard_history"])
	if err != nil || !bytes.Contains(raw, []byte(`"phase2_owner":"rust"`)) {
		t.Fatalf("Rust fallback = %s, err=%v", raw, err)
	}
}

func mustJSON(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
