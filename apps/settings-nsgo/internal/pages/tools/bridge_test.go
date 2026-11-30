//go:build bridge

package tools_test

// The 剪贴板 page's methods against the real core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): their description, and the history, route and probe answers the page reads, on a fresh temporary directory and without the network.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tools"
	"msime/settings-nsgo/internal/rust"
)

func bridgeCall(t *testing.T, tr rust.Transport, method string, params any, out any) string {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reply, err := tr.Call(ctx, method, raw)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatalf("%s: %s", method, reply)
	}
	if !env.OK {
		return env.Error
	}
	if out != nil {
		d := json.NewDecoder(bytes.NewReader(env.Value))
		d.UseNumber()
		if err := d.Decode(out); err != nil {
			t.Fatalf("%s value %s: %v", method, env.Value, err)
		}
	}
	return ""
}

func TestBridgeHistoryRouteAndProbe(t *testing.T) {
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	var d rust.Describe
	if code := bridgeCall(t, tr, "dispatch.describe", nil, &d); code != "" {
		t.Fatal(code)
	}
	if err := rust.CheckMethods(d, tools.Specs()...); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	// A fresh directory has the history off: list answers it empty, and the switch is saved through the preferences.
	var answer struct {
		Enabled bool          `json:"enabled"`
		Entries []tools.Entry `json:"entries"`
	}
	if code := bridgeCall(t, tr, tools.MethodDesktopHistory, map[string]any{"directory": dir, "action": map[string]any{"operation": "list"}}, &answer); code != "" || answer.Enabled || len(answer.Entries) != 0 {
		t.Fatalf("fresh history %q %+v", code, answer)
	}
	var snapshot struct {
		Revision    json.Number    `json:"revision"`
		Preferences map[string]any `json:"preferences"`
	}
	if code := bridgeCall(t, tr, "load_preferences", dir, &snapshot); code != "" {
		t.Fatal(code)
	}
	snapshot.Preferences[tools.KeyHistory] = true
	revision, _ := snapshot.Revision.Int64()
	save := map[string]any{"directory": dir, "expected_revision": revision, "snapshot": map[string]any{"format_version": 1, "revision": revision, "preferences": snapshot.Preferences}}
	if code := bridgeCall(t, tr, "settings.save_preferences", save, nil); code != "" {
		t.Fatalf("save %q", code)
	}
	if code := bridgeCall(t, tr, tools.MethodCapture, map[string]any{"directory": dir, "text": "第一条"}, nil); code != "" {
		t.Fatalf("capture %q", code)
	}
	if code := bridgeCall(t, tr, tools.MethodCapture, map[string]any{"directory": dir, "text": "第二条"}, nil); code != "" {
		t.Fatalf("capture %q", code)
	}
	if code := bridgeCall(t, tr, tools.MethodDesktopHistory, map[string]any{"directory": dir, "action": map[string]any{"operation": "set_pinned", "text": "第一条", "pinned": true}}, &answer); code != "" {
		t.Fatal(code)
	}
	if len(answer.Entries) != 2 || answer.Entries[0].Text != "第一条" || !answer.Entries[0].Pinned || answer.Entries[0].TimestampMs <= 1_000_000_000_000 {
		t.Fatalf("pinned history %+v", answer)
	}
	if code := bridgeCall(t, tr, tools.MethodDesktopHistory, map[string]any{"directory": dir, "action": map[string]any{"operation": "remove", "text": "第二条"}}, &answer); code != "" || len(answer.Entries) != 1 {
		t.Fatalf("remove %q %+v", code, answer)
	}
	if code := bridgeCall(t, tr, tools.MethodDesktopHistory, map[string]any{"directory": dir, "action": map[string]any{"operation": "clear"}}, &answer); code != "" || len(answer.Entries) != 0 {
		t.Fatalf("clear %q %+v", code, answer)
	}

	var src struct {
		Source string `json:"source"`
	}
	if code := bridgeCall(t, tr, tools.MethodCloudSource, dir, &src); code != "" || src.Source != "account" {
		t.Fatalf("route %q %+v", code, src)
	}
	// An incomplete drive is refused before any request.
	if code := bridgeCall(t, tr, tools.MethodWebDavProbe, map[string]any{"url": "", "username": "", "password": ""}, nil); code != "relay_not_configured" {
		t.Fatalf("incomplete probe answered %q", code)
	}
}
