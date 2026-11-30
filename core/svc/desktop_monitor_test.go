package svc

import (
	"context"
	"encoding/json"
	"msime/core/base/sjson"
	"msime/core/desktopmonitor"
	"msime/core/prefs"
	"msime/core/wire"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func desktopMonitorTestCore(t *testing.T) (*wire.Core, *desktopMonitorManager) {
	t.Helper()
	c := wire.New(wire.Options{})
	m := &desktopMonitorManager{}
	d := &Deps{}
	d.fill()
	desktopMonitorHandle(c, d, m, func(bool, *Deps) desktopMonitorSources {
		return desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait}
	})
	t.Cleanup(func() { _ = c.Close() })
	return c, m
}

func desktopMonitorTestCall(t *testing.T, c *wire.Core, name string, params any) string {
	t.Helper()
	raw, err := sjson.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := c.Call(context.Background(), name, raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(answer)
}

func TestDesktopMonitorStartAndStopThroughDispatcher(t *testing.T) {
	dir := t.TempDir()
	c, m := desktopMonitorTestCore(t)
	params := map[string]string{"preferences_directory": dir}
	first := desktopMonitorTestCall(t, c, "desktop.monitor_start", params)
	if !strings.Contains(first, `"global_voice":false`) || !strings.Contains(first, `"ok":true`) {
		t.Fatal(first)
	}
	if again := desktopMonitorTestCall(t, c, "desktop.monitor_start", params); again != first {
		t.Fatal(again)
	}
	if answer := desktopMonitorTestCall(t, c, "desktop.monitor_stop", nil); answer != `{"ok":true,"value":{"stopped":true}}` {
		t.Fatal(answer)
	}
	if answer := desktopMonitorTestCall(t, c, "desktop.monitor_stop", nil); answer != `{"ok":true,"value":{"stopped":false}}` {
		t.Fatal(answer)
	}
	if m.running != nil {
		t.Fatal("monitor survived stop")
	}
}

func TestDesktopMonitorStartRefusesWhatItCannotServe(t *testing.T) {
	c, _ := desktopMonitorTestCore(t)
	for _, params := range []any{[]any{}, true, "path", map[string]any{"preferences_directory": 12}, map[string]any{"unknown": true}, map[string]any{"preferences_directory": "relative"}} {
		if answer := desktopMonitorTestCall(t, c, "desktop.monitor_start", params); !strings.Contains(answer, `"error":"dispatch_invalid_params"`) {
			t.Fatal(answer)
		}
	}
	if answer := desktopMonitorTestCall(t, c, "desktop.monitor_stop", true); !strings.Contains(answer, "monitor_stop takes no params") {
		t.Fatal(answer)
	}
}

func TestDesktopMonitorStartUsesValueDeserializationErrors(t *testing.T) {
	c, _ := desktopMonitorTestCore(t)
	for _, raw := range []string{`{"preferences_directory":12}`, `{"a_unknown":true}`, `{"preferences_directory":12,"preferences_directory":"relative"}`} {
		answer, err := c.Call(context.Background(), "desktop.monitor_start", []byte(raw))
		if err != nil || strings.Contains(string(answer), "at line") || strings.Contains(string(answer), "duplicate field") || !strings.Contains(string(answer), `"error":"dispatch_invalid_params"`) {
			t.Fatalf("%s: %s %v", raw, answer, err)
		}
	}
}

func TestDesktopMonitorRestartsForAnotherDirectory(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	c, m := desktopMonitorTestCore(t)
	desktopMonitorTestCall(t, c, "desktop.monitor_start", map[string]string{"preferences_directory": first})
	previous := m.running
	desktopMonitorTestCall(t, c, "desktop.monitor_start", map[string]string{"preferences_directory": second})
	select {
	case <-previous.done:
	default:
		t.Fatal("old monitor survived replacement")
	}
	current := m.running
	_ = c.Close()
	select {
	case <-current.done:
	default:
		t.Fatal("monitor survived Core.Close")
	}
}

func desktopMonitorTestSave(t *testing.T, store *prefs.PreferencesStore, on bool) {
	t.Helper()
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := snapshot.Preferences
	p.ClipboardHistory = on
	p.ClipboardHistoryLimit = 50
	if _, err := store.Save(snapshot.Revision, p); err != nil {
		t.Fatal(err)
	}
}

func desktopMonitorTestAwait(t *testing.T, events <-chan map[string]string, directory string) {
	t.Helper()
	select {
	case event := <-events:
		if len(event) != 1 || event["directory"] != directory {
			t.Fatal(event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no clipboard history event")
	}
}

func TestDesktopMonitorReportsExternalHistoryAndSwitchingOff(t *testing.T) {
	dir := t.TempDir()
	store := prefs.NewPreferencesStore(dir)
	desktopMonitorTestSave(t, store, true)
	stop, done := make(chan struct{}), make(chan struct{})
	events := make(chan map[string]string, 20)
	go func() {
		defer close(done)
		desktopMonitorRun(dir, desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait}, stop, func(_ string, data any) { events <- data.(map[string]string) })
	}()
	t.Cleanup(func() { close(stop); <-done })
	desktopMonitorTestAwait(t, events, dir)
	if _, err := store.CaptureClipboardText("synthetic copy"); err != nil {
		t.Fatal(err)
	}
	desktopMonitorTestAwait(t, events, dir)
	desktopMonitorTestSave(t, store, false)
	desktopMonitorTestAwait(t, events, dir)
}

func TestDesktopMonitorRecordsCopiesOnlyWhileOn(t *testing.T) {
	dir := t.TempDir()
	store := prefs.NewPreferencesStore(dir)
	desktopMonitorTestSave(t, store, true)
	stop, done := make(chan struct{}), make(chan struct{})
	var reads atomic.Int32
	events := make(chan map[string]string, 20)
	go func() {
		defer close(done)
		desktopMonitorRun(dir, desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait, pasteboard: func(on bool) (desktopmonitor.ClipboardSnapshot, bool) {
			n := reads.Add(1)
			return desktopmonitor.ClipboardSnapshot{ChangeCount: int64(n), Text: "synthetic copy", HasText: on && n > 1}, true
		}}, stop, func(_ string, data any) { events <- data.(map[string]string) })
	}()
	t.Cleanup(func() { close(stop); <-done })
	desktopMonitorTestAwait(t, events, dir)
	deadline := time.After(3 * time.Second)
	for {
		raw, err := os.ReadFile(filepath.Join(dir, desktopmonitor.ClipboardHistoryFile))
		if err == nil && strings.Contains(string(raw), "synthetic copy") {
			break
		}
		select {
		case <-deadline:
			t.Fatal("copy not recorded")
		case <-time.After(time.Millisecond):
		}
	}
	desktopMonitorTestSave(t, store, false)
	desktopMonitorTestAwait(t, events, dir)
}

func TestDesktopMonitorConfiguresGlobalVoiceWhenPreferencesChange(t *testing.T) {
	dir := t.TempDir()
	m := &desktopMonitorManager{}
	configured := make(chan bool, 10)
	s := desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait, configure: func(on bool) error { configured <- on; return nil }}
	store := prefs.NewPreferencesStore(dir)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := snapshot.Preferences
	p.VoiceInput.Enabled = true
	p.VoiceInput.HotkeyGlobal = true
	if _, err := store.Save(snapshot.Revision, p); err != nil {
		t.Fatal(err)
	}
	m.start(&desktopMonitorOwner{}, dir, s, func(string, any) {})
	defer m.stop()
	select {
	case on := <-configured:
		if !on {
			t.Fatal(on)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("voice was not configured")
	}
	if !m.running.globalVoice {
		t.Fatal("voice ownership not reported")
	}
}

func TestDesktopMonitorWithoutGlobalVoiceNeverConfigures(t *testing.T) {
	dir := t.TempDir()
	c, _ := desktopMonitorTestCore(t)
	answer := desktopMonitorTestCall(t, c, "desktop.monitor_start", map[string]string{"preferences_directory": dir})
	var decoded struct {
		Value struct {
			GlobalVoice bool `json:"global_voice"`
		} `json:"value"`
	}
	if err := json.Unmarshal([]byte(answer), &decoded); err != nil || decoded.Value.GlobalVoice {
		t.Fatalf("%s: %v", answer, err)
	}
}
