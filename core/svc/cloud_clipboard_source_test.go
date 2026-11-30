package svc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestCloudClipboardSourceReportsAccountAndRevision(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardSourceRegister(c, &Deps{})

	raw, err := c.Call(context.Background(), "cloud_clipboard_source", mustJSONText(directory))
	if err != nil || string(raw) != `{"ok":true,"value":{"revision":0,"source":"account"}}` {
		t.Fatalf("account source = %s, err=%v", raw, err)
	}

	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.CloudClipboardRelay.URL = "https://relay.example.test/msime"
	snapshot.Preferences.CloudClipboardRelay.Token = "synthetic-relay-token"
	saved, err := store.Save(snapshot.Revision, snapshot.Preferences)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = c.Call(context.Background(), "cloud_clipboard_source", mustJSONText(directory))
	var relay struct {
		OK    bool `json:"ok"`
		Value struct {
			Backend  string `json:"backend"`
			Revision uint64 `json:"revision"`
			Source   string `json:"source"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &relay) != nil || err != nil || !relay.OK || relay.Value.Backend != "relay" || relay.Value.Revision != saved.Revision || relay.Value.Source != "relay" {
		t.Fatalf("relay source = %s, err=%v", raw, err)
	}
}

func TestCloudClipboardSourceReportsWebDAVAndRejectsBadDirectory(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.CloudClipboardWebDav.URL = "https://dav.example.test/dav"
	snapshot.Preferences.CloudClipboardWebDav.Username = "synthetic-user"
	snapshot.Preferences.CloudClipboardWebDav.Password = "synthetic-password"
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}

	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardSourceRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "cloud_clipboard_source", mustJSONText(directory))
	if err != nil || !containsAll(raw, `"source":"relay"`, `"backend":"webdav"`, `"revision":1`) {
		t.Fatalf("webdav source = %s, err=%v", raw, err)
	}
	for _, test := range []struct {
		value string
		want  string
	}{
		{value: "relative", want: `{"error":"preferences directory must be absolute","ok":false}`},
		{value: "/" + strings.Repeat("a", cloudClipboardSourceDirectoryLimit), want: `{"error":"invalid preferences directory buffer","ok":false}`},
	} {
		raw, err = c.Call(context.Background(), "cloud_clipboard_source", mustJSONText(test.value))
		if err != nil || string(raw) != test.want {
			t.Fatalf("bad directory %q = %s, err=%v", test.value, raw, err)
		}
	}
}

func mustJSONText(value string) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}
