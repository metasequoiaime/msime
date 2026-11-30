//go:build linux && !android

package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

// The Linux capture device checks of crates/settings-host's the_methods_take_no_params (desktop_voice.rs:479-511), with the tools' runner injected so no test runs pactl, pw-dump or arecord.

func linuxAudioTestCall(t *testing.T, h *linuxAudioHost, params string) string {
	t.Helper()
	c := wire.New(wire.Options{})
	h.handle(c)
	env, err := c.Call(context.Background(), "desktop.voice_capture_devices", []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	return string(env)
}

func TestLinuxAudioTheDevicesAreListedByBackendThenID(t *testing.T) {
	h := &linuxAudioHost{run: func(program string, arguments []string) (string, bool) {
		switch strings.Join(append([]string{program}, arguments...), " ") {
		case "pactl --format=json list sources":
			return `[{"name":"z-mic","description":"麦克风"},{"name":"a-mic","description":"耳机 \"quoted\""},{"name":"out.monitor"}]`, true
		case "pw-dump":
			return `[{"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Source","object.serial":42}}}]`, true
		case "arecord -L":
			return "", false
		}
		t.Errorf("ran %s %v", program, arguments)
		return "", false
	}}
	want := `{"ok":true,"value":[{"backend":"pulse","id":"a-mic","label":"耳机 \"quoted\""},{"backend":"pulse","id":"z-mic","label":"麦克风"},{"backend":"pipewire","id":"42","label":"42"}]}`
	for _, params := range []string{"null", "{}", " { } "} {
		if got := linuxAudioTestCall(t, h, params); got != want {
			t.Errorf("%s: %s", params, got)
		}
	}
	none := &linuxAudioHost{run: func(string, []string) (string, bool) { return "", false }}
	if got := linuxAudioTestCall(t, none, "null"); got != `{"ok":true,"value":[]}` {
		t.Errorf("no devices: %s", got)
	}
}

func TestLinuxAudioTheMethodTakesNoParams(t *testing.T) {
	h := &linuxAudioHost{run: func(program string, _ []string) (string, bool) {
		t.Errorf("refused params ran %s", program)
		return "", false
	}}
	want := `{"detail":"takes no params","error":"dispatch_invalid_params","method":"desktop.voice_capture_devices","ok":false}`
	for _, params := range []string{"[]", "7", `{"p2corpus":1}`, `"text"`, "false"} {
		if got := linuxAudioTestCall(t, h, params); got != want {
			t.Errorf("%s: %s", params, got)
		}
	}
	c := wire.New(wire.Options{})
	h.handle(c)
	if m, _ := c.Lookup("desktop.voice_capture_devices"); m.Shape != wire.ShapeVoid || m.Job != wire.JobNever || m.Args != nil {
		t.Errorf("described %+v", m)
	}
}
