package router_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"msime/core/prefs"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestEventsWatchRouteUsesGoAndReportsFileChanges(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	watchMethod, ok := methodCore.Lookup("events.watch")
	if !ok {
		t.Fatal("events.watch is not registered")
	}
	unwatchMethod, ok := methodCore.Lookup("events.unwatch")
	if !ok {
		t.Fatal("events.unwatch is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(watchMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(unwatchMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("events.watch") != router.Go || selected.State("events.unwatch") != router.Go {
		t.Fatalf("event routes = %s/%s", selected.State("events.watch"), selected.State("events.unwatch"))
	}
	if raw, err := selected.Call(context.Background(), "events.watch", []byte(`{"preferences_directory":"relative"}`)); err != nil {
		t.Fatal(err)
	} else if string(raw) != `{"detail":"preferences_directory must be absolute","error":"dispatch_invalid_params","method":"events.watch","ok":false}` {
		t.Fatalf("invalid watch = %s", raw)
	}

	stateRoot := t.TempDir()
	store := prefs.NewPreferencesStore(stateRoot)
	initial, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(initial.Revision, initial.Preferences); err != nil {
		t.Fatal(err)
	}
	clipboardRoot := t.TempDir()
	params := []byte(`{"preferences_directory":"` + filepath.ToSlash(stateRoot) + `","clipboard_directory":"` + filepath.ToSlash(clipboardRoot) + `"}`)
	raw, err := selected.Call(context.Background(), "events.watch", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"watch":1}}` {
		t.Fatalf("watch = %s, err=%v", raw, err)
	}
	cursor := uint64(0)
	if poll, err := pollEvents(selected, cursor, 0); err != nil {
		t.Fatal(err)
	} else {
		cursor = poll.Next
		if len(poll.Events) != 0 {
			t.Fatalf("initial events = %#v", poll.Events)
		}
	}

	current, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	changed := current.Preferences
	changed.ShowAppLogo = !changed.ShowAppLogo
	saved, err := store.Save(current.Revision, changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clipboardRoot, "clipboard_history.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(4 * time.Second)
	var preferenceChanged, clipboardChanged bool
	for time.Now().Before(deadline) && (!preferenceChanged || !clipboardChanged) {
		poll, err := pollEvents(selected, cursor, 250)
		if err != nil {
			t.Fatal(err)
		}
		cursor = poll.Next
		for _, event := range poll.Events {
			switch event.Type {
			case "preferences.changed":
				var value struct {
					Directory string `json:"directory"`
					Revision  uint64 `json:"revision"`
				}
				if json.Unmarshal(event.Data, &value) != nil || value.Directory != stateRoot || value.Revision != saved.Revision {
					t.Fatalf("preference event = %s", event.Data)
				}
				preferenceChanged = true
			case "clipboard_history.changed":
				var value struct {
					Directory string `json:"directory"`
				}
				if json.Unmarshal(event.Data, &value) != nil || value.Directory != clipboardRoot {
					t.Fatalf("clipboard event = %s", event.Data)
				}
				clipboardChanged = true
			}
		}
	}
	if !preferenceChanged || !clipboardChanged {
		t.Fatalf("changes not reported: preference=%v clipboard=%v", preferenceChanged, clipboardChanged)
	}
	if raw, err := selected.Call(context.Background(), "events.unwatch", []byte(`{"watch":1}`)); err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("unwatch = %s, err=%v", raw, err)
	}
}

func pollEvents(c *router.Router, after uint64, waitMS int) (wire.Poll, error) {
	params, err := json.Marshal(map[string]any{"after": after, "max": 200, "wait_ms": waitMS})
	if err != nil {
		return wire.Poll{}, err
	}
	raw, err := c.Call(context.Background(), "events.poll", params)
	if err != nil {
		return wire.Poll{}, err
	}
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil {
		return wire.Poll{}, err
	}
	if !envelope.OK {
		return wire.Poll{}, envelope.Err
	}
	var poll wire.Poll
	if err := json.Unmarshal(envelope.Value, &poll); err != nil {
		return wire.Poll{}, err
	}
	return poll, nil
}
