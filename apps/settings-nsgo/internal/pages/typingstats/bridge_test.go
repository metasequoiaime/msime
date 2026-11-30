//go:build bridge

package typingstats_test

// The 打字统计 page's methods against the real core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): their description, and the statistics and upload operations the page sends, on a fresh temporary directory and without the network.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/typingstats"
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
		if err := json.Unmarshal(env.Value, out); err != nil {
			t.Fatalf("%s value %s: %v", method, env.Value, err)
		}
	}
	return ""
}

func TestBridgeStatisticsAndUpload(t *testing.T) {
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
	if err := rust.CheckMethods(d, typingstats.Specs()...); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	request := func(operation string, extra map[string]any) map[string]any {
		action := map[string]any{"operation": operation}
		for k, v := range extra {
			action[k] = v
		}
		return map[string]any{"directory": dir, "status": true, "action": action}
	}
	var st typingstats.Status
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, request("load", nil), &st); code != "" {
		t.Fatal(code)
	}
	if st.Availability != "neverWritten" || st.Statistics.Total != 0 {
		t.Fatalf("fresh status %+v", st)
	}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, request("set_enabled", map[string]any{"enabled": true}), &st); code != "" || !st.Statistics.Enabled || st.Availability != "ready" {
		t.Fatalf("enable %q %+v", code, st)
	}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, request("set_retention", map[string]any{"retention": "90d", "day": "2026-01-01"}), &st); code != "" || st.Statistics.Retention != "90d" {
		t.Fatalf("retention %q %+v", code, st)
	}
	// What the keyboard records shows in the page's next read, as the polling page reads it.
	record := map[string]any{"directory": dir, "action": map[string]any{"operation": "record", "text": "你好abc", "source": "quanpin", "day": "2026-01-01", "hour": 9}}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, record, nil); code != "" {
		t.Fatal(code)
	}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, map[string]any{"directory": dir, "action": map[string]any{"operation": "flush"}}, nil); code != "" {
		t.Fatal(code)
	}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, request("load", nil), &st); code != "" {
		t.Fatal(code)
	}
	if st.Statistics.Days["2026-01-01"] != 5 || st.Statistics.Total != 5 || st.Statistics.DailyHours["2026-01-01"][9] != 5 {
		t.Fatalf("recorded status %+v", st.Statistics)
	}
	a := typingstats.ActivityOf(st.Statistics, "2026-01-01")
	if a.RecordedDays != 1 || a.BestDayCharacters != 5 || a.TodayHours == nil {
		t.Errorf("activity of the real document %+v", a)
	}
	if code := bridgeCall(t, tr, typingstats.MethodStatistics, request("reset", nil), &st); code != "" || st.Statistics.Total != 0 || !st.Statistics.Enabled {
		t.Fatalf("reset %q %+v", code, st)
	}

	account := filepath.Join(root, "account")
	if err := os.MkdirAll(account, 0o700); err != nil {
		t.Fatal(err)
	}
	var up typingstats.UploadState
	status := map[string]any{"directory": account, "action": map[string]any{"operation": "typing_upload_status", "statistics_directory": dir}}
	if code := bridgeCall(t, tr, typingstats.MethodAccount, status, &up); code != "" || up.Enabled || up.SignedIn || up.LastUploadMs != nil {
		t.Fatalf("upload status %q %+v", code, up)
	}
	// Turning it on needs a signed-in account, and is refused before any request.
	set := map[string]any{"directory": account, "action": map[string]any{"operation": "typing_upload_set", "statistics_directory": dir, "enabled": true, "day": "2026-01-01", "platform": "macos"}}
	if code := bridgeCall(t, tr, typingstats.MethodAccount, set, nil); code != "account_unauthorized" {
		t.Fatalf("enabling while signed out answered %q", code)
	}
}
