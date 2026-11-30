//go:build darwin

package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/platform/macos"
	"msime/core/wire"
)

// These are the capture device checks of crates/settings-host's the_methods_take_no_params (desktop_voice.rs:479-511) and host-api's voice_capture_device_values_keep_the_listing_order_and_backend (crates/host-api/src/tests.rs:23621-23637), with the lister injected, and the system listing through the dispatcher.

// macosAudioTestCall answers one call of desktop.voice_capture_devices on a core over h.
func macosAudioTestCall(t *testing.T, h *macosAudioHost, params string) string {
	t.Helper()
	c := wire.New(wire.Options{})
	h.handle(c)
	env, err := c.Call(context.Background(), "desktop.voice_capture_devices", []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	return string(env)
}

func TestMacosAudioTheDevicesKeepTheListingOrderAndBackend(t *testing.T) {
	h := &macosAudioHost{list: func() []macos.VoiceCaptureDevice {
		return []macos.VoiceCaptureDevice{{ID: "BuiltInMicrophoneDevice", Label: "麦克风"}, {ID: "uid-\"quoted\"", Label: "耳机"}}
	}}
	want := `{"ok":true,"value":[{"backend":"macos","id":"BuiltInMicrophoneDevice","label":"麦克风"},{"backend":"macos","id":"uid-\"quoted\"","label":"耳机"}]}`
	for _, params := range []string{"null", "{}", " { } "} {
		if got := macosAudioTestCall(t, h, params); got != want {
			t.Errorf("%s: %s", params, got)
		}
	}
	none := &macosAudioHost{list: func() []macos.VoiceCaptureDevice { return nil }}
	if got := macosAudioTestCall(t, none, "null"); got != `{"ok":true,"value":[]}` {
		t.Errorf("no devices: %s", got)
	}
}

func TestMacosAudioTheMethodTakesNoParams(t *testing.T) {
	listed := false
	h := &macosAudioHost{list: func() []macos.VoiceCaptureDevice { listed = true; return nil }}
	want := `{"detail":"takes no params","error":"dispatch_invalid_params","method":"desktop.voice_capture_devices","ok":false}`
	for _, params := range []string{"[]", "7", `{"p2corpus":1}`, `"text"`, "false"} {
		if got := macosAudioTestCall(t, h, params); got != want {
			t.Errorf("%s: %s", params, got)
		}
	}
	if listed {
		t.Error("refused params listed the devices")
	}
	c := wire.New(wire.Options{})
	h.handle(c)
	if m, _ := c.Lookup("desktop.voice_capture_devices"); m.Shape != wire.ShapeVoid || m.Job != wire.JobNever || m.Args != nil {
		t.Errorf("described %+v", m)
	}
}

// TestMacosAudioTheSystemDevicesAreListedThroughTheDispatcher lists this machine's capture devices (none on a headless runner) through the area the process registers: each has the macos backend and an id.
func TestMacosAudioTheSystemDevicesAreListedThroughTheDispatcher(t *testing.T) {
	c := wire.New(wire.Options{})
	macosAudioRegister(c, &Deps{})
	value, err := c.Call(context.Background(), "desktop.voice_capture_devices", []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		OK    bool
		Value []macosAudioDevice
	}
	if err := json.Unmarshal(value, &e); err != nil || !e.OK {
		t.Fatalf("%s: %v", value, err)
	}
	for _, d := range e.Value {
		if d.Backend != "macos" || d.ID == "" {
			t.Errorf("listed %+v", d)
		}
	}
}
