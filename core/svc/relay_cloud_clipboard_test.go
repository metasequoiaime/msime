package svc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

func TestRelayCloudClipboardDirectActionsUseGoHTTPRelay(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var want string
		switch r.URL.Path {
		case "/relay/v1/users/me/clipboard/settings":
			want = `{"enabled":true}`
		case "/relay/v1/users/me/clipboard/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef/pin":
			want = `{"pinned":false}`
		case "/relay/v1/users/me/clipboard/retention":
			want = `{"days":7}`
		case "/relay/v1/users/me/clipboard/item-1":
			want = ""
		case "/relay/v1/users/me/clipboard":
			want = ""
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if string(body) != want {
			t.Errorf("%s body = %q, want %q", r.URL.Path, body, want)
		}
		if r.Header.Get("Authorization") != "Bearer synthetic-token-1234" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	prefsDirectory := t.TempDir()
	store := prefs.NewPreferencesStore(prefsDirectory)
	preferences := prefs.DefaultPreferences()
	preferences.CloudClipboardRelay = prefs.CloudClipboardRelayPreferences{URL: server.URL + "/relay/", Token: "synthetic-token-1234"}
	snapshot, err := store.Save(0, preferences)
	if err != nil {
		t.Fatal(err)
	}
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	deps := &Deps{Network: network}
	directory := t.TempDir()
	for _, test := range []struct {
		name   string
		action string
		want   string
	}{
		{name: "enabled", action: `{"operation":"set_enabled","enabled":true}`, want: `{"ok":true,"value":{"enabled":true}}`},
		{name: "pin", action: `{"operation":"pin","id":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","pinned":false}`, want: `{"ok":true,"value":{}}`},
		{name: "retention", action: `{"operation":"set_retention","days":7}`, want: `{"ok":true,"value":{"retention_days":7}}`},
		{name: "delete", action: `{"operation":"delete","id":"item-1"}`, want: `{"ok":true,"value":{}}`},
		{name: "clear", action: `{"operation":"clear"}`, want: `{"ok":true,"value":{}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			params := `{"preferences_directory":"` + prefsDirectory + `","expected_revision":` + revisionText(snapshot.Revision) + `,"directory":"` + directory + `","action":` + test.action + `}`
			raw := relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(params)}, deps)
			if string(raw) != test.want {
				t.Fatalf("response = %s, want %s", raw, test.want)
			}
		})
	}
}

func TestRelayCloudClipboardFallsBackForE2EAndWebDAV(t *testing.T) {
	fallback := &relayCloudClipboardRustFake{}
	prefsDirectory := t.TempDir()
	store := prefs.NewPreferencesStore(prefsDirectory)
	preferences := prefs.DefaultPreferences()
	preferences.CloudClipboardRelay = prefs.CloudClipboardRelayPreferences{URL: "https://relay.example.test", Token: "synthetic-token-1234"}
	if _, err := store.Save(0, preferences); err != nil {
		t.Fatal(err)
	}
	params := `{"preferences_directory":"` + prefsDirectory + `","directory":"` + t.TempDir() + `","action":{"operation":"list","search":null}}`
	raw := relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(params)}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"owner":"rust"}}` || string(fallback.params) != params {
		t.Fatalf("fallback response = %s, params = %s", raw, fallback.params)
	}
	preferences.CloudClipboardRelay = prefs.CloudClipboardRelayPreferences{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/dav/v1/users/me/clipboard" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	preferences.CloudClipboardWebDav = prefs.CloudClipboardWebDavPreferences{URL: server.URL + "/dav", Username: "synthetic", Password: "synthetic-password"}
	webdavSnapshot, err := store.Save(1, preferences)
	if err != nil {
		t.Fatal(err)
	}
	fallback.params = nil
	webdavDirectory := t.TempDir()
	params = `{"preferences_directory":"` + prefsDirectory + `","expected_revision":` + revisionText(webdavSnapshot.Revision) + `,"directory":"` + webdavDirectory + `","action":{"operation":"clear"}}`
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	raw = relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(params)}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"ok":true,"value":{}}` || fallback.params != nil {
		t.Fatalf("WebDAV direct response = %s, params=%s", raw, fallback.params)
	}
}

func TestRelayCloudClipboardDirectActionsRequireNetworkService(t *testing.T) {
	fallback := &relayCloudClipboardRustFake{}
	prefsDirectory := t.TempDir()
	store := prefs.NewPreferencesStore(prefsDirectory)
	preferences := prefs.DefaultPreferences()
	preferences.CloudClipboardRelay = prefs.CloudClipboardRelayPreferences{URL: "https://relay.example.test", Token: "synthetic-token-1234"}
	snapshot, err := store.Save(0, preferences)
	if err != nil {
		t.Fatal(err)
	}
	params := `{"preferences_directory":"` + prefsDirectory + `","expected_revision":` + revisionText(snapshot.Revision) + `,"directory":"` + t.TempDir() + `","action":{"operation":"clear"}}`
	raw := relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(params)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"relay_unavailable","ok":false}` {
		t.Fatalf("missing network service = %s", raw)
	}
	if fallback.params != nil {
		t.Fatalf("direct action reached Rust with params = %s", fallback.params)
	}
}

func TestRelayCloudClipboardValidatesBeforePreferencesAndMapsRelayErrors(t *testing.T) {
	fallback := &relayCloudClipboardRustFake{}
	base := `{"preferences_directory":"relative","directory":"relative","action":{"operation":"set_retention","days":2}}`
	raw := relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(base)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"invalid_cloud_clipboard","ok":false}` {
		t.Fatalf("invalid request = %s", raw)
	}
	prefsDirectory := t.TempDir()
	store := prefs.NewPreferencesStore(prefsDirectory)
	preferences := prefs.DefaultPreferences()
	preferences.CloudClipboardRelay = prefs.CloudClipboardRelayPreferences{URL: "https://relay.example.test", Token: "synthetic-token-1234"}
	snapshot, err := store.Save(0, preferences)
	if err != nil {
		t.Fatal(err)
	}
	params := `{"preferences_directory":"` + prefsDirectory + `","expected_revision":` + revisionText(snapshot.Revision+1) + `,"directory":"` + t.TempDir() + `","action":{"operation":"clear"}}`
	raw = relayCloudClipboard(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard", Params: []byte(params)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"clipboard_source_changed","ok":false}` {
		t.Fatalf("stale revision = %s", raw)
	}
	if strings.Contains(string(fallback.params), `"clear"`) {
		t.Fatal("stale revision reached Rust")
	}
}

type relayCloudClipboardRustFake struct{ params []byte }

func (f *relayCloudClipboardRustFake) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	if method != "relay_cloud_clipboard" {
		return nil, wire.Fail("wrong method", nil)
	}
	f.params = append([]byte(nil), params...)
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

var _ router.Caller = (*relayCloudClipboardRustFake)(nil)

func revisionText(value uint64) string {
	return strconv.FormatUint(value, 10)
}
