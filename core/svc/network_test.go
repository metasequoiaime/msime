package svc

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/wire"
)

func TestRegisteredCorePreferencesAndHTTPShareOneOwnedService(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "direct") }))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "proxy") }))
	defer proxy.Close()
	cores := [2]*wire.Core{}
	services := [2]*netx.Service{}
	clients := [2]*netx.Client{}
	for i := range cores {
		services[i] = netx.NewService(netx.Options{
			LookupEnv:   func(string) (string, bool) { return "", false },
			SystemProxy: func() (string, string, string) { return proxy.URL, "", "" },
		})
		cores[i] = wire.New(wire.Options{})
		Register(cores[i], &Deps{Network: services[i], HostParams: func() (HostParams, bool) { return HostParams{}, false }})
		t.Cleanup(func() { _ = cores[i].Close() })
		var err error
		clients[i], err = services[i].Client(netx.Profile{})
		if err != nil {
			t.Fatal(err)
		}
	}
	get := func(client *netx.Client) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := netx.ReadBounded(response, 100)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	directory := t.TempDir()
	loaded := prefsTestCall(t, cores[0], "load_preferences", directory)
	if !loaded.OK || get(clients[0]) != "proxy" || get(clients[1]) != "proxy" {
		t.Fatal("initial system policy was not installed", string(loaded.raw))
	}
	snapshot := loaded.snapshot(t)
	snapshot["preferences"].(map[string]any)["network"] = map[string]any{"proxy_mode": "none", "proxy_server": ""}
	saved := prefsTestCall(t, cores[0], "save_preferences", map[string]any{"directory": directory, "expected_revision": loaded.revision(t), "snapshot": prefsTestSubmission(snapshot)})
	if !saved.OK || get(clients[0]) != "direct" || get(clients[1]) != "proxy" {
		t.Fatal("save and HTTP did not share an isolated owner", string(saved.raw))
	}
	for range 2 {
		if loaded := prefsTestCall(t, cores[1], "load_preferences", directory); !loaded.OK || get(clients[1]) != "direct" {
			t.Fatal("real or cached read missed its HTTP owner", string(loaded.raw))
		}
	}
	services[1].Install(prefs.NetworkPreferences{})
	failed := prefsTestCall(t, cores[1], "import_settings", map[string]any{"directory": directory, "expected_revision": saved.revision(t), "document": "synthetic invalid document"})
	if failed.OK || services[1].Snapshot().Network.ProxyMode != prefs.ProxyModeNone || get(clients[1]) != "direct" {
		t.Fatal("failed import skipped its preread installation", string(failed.raw))
	}
	_ = cores[0].Close()
	if _, err := services[0].Client(netx.Profile{}); !errors.Is(err, netx.ErrClosed) {
		t.Fatal("Core.Close did not close its HTTP owner", err)
	}
	if get(clients[1]) != "direct" {
		t.Fatal("closing one core closed the other network owner")
	}
}
