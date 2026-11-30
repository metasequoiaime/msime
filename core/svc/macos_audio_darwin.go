//go:build darwin

package svc

import (
	"msime/core/platform/macos"
	"msime/core/wire"
)

// This file is the macos_audio area: desktop.voice_capture_devices on macOS (crates/settings-host/src/desktop_voice.rs:1-60,149-160), the microphones the 语音输入 page lists under 「录音设备」, from core/platform/macos's CoreAudio listing, written as host-api's voice_capture_device_values writes them (crates/host-api/src/lib.rs:186-192): [{backend: "macos", id: the device UID, label: its name}] in the listing's order, [] when there are none. Ids and labels may identify the user's hardware, so nothing here logs them.

func init() {
	addArea("macos_audio", macosAudioRegister)
}

// macosAudioBackend is the backend every macOS device is listed under (desktop_voice.rs:41-44).
const macosAudioBackend = "macos"

// macosAudioDevice is one entry of the answer, its members in serde_json's key order.
type macosAudioDevice struct {
	Backend string `json:"backend"`
	ID      string `json:"id"`
	Label   string `json:"label"`
}

// macosAudioHost lists the devices; tests replace the lister.
type macosAudioHost struct {
	list func() []macos.VoiceCaptureDevice
}

func macosAudioRegister(c *wire.Core, _ *Deps) {
	(&macosAudioHost{list: macos.VoiceCaptureDevices}).handle(c)
}

// handle registers the method as desktop_voice.rs:149-160 does: no flags, without params.
func (h *macosAudioHost) handle(c *wire.Core) {
	Handle(c, Spec{Name: "desktop.voice_capture_devices", Shape: wire.ShapeVoid}, h.captureDevices)
	Handle(c, Spec{Name: "voice_capture_devices", Shape: wire.ShapeVoid}, h.captureDevices)
}

// captureDevices is desktop.voice_capture_devices: params other than none are refused with "takes no params" (no_params, desktop_voice.rs:22-29).
func (h *macosAudioHost) captureDevices(r *Request) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	return OK(macosAudioValues(h.list()))
}

// macosAudioValues is voice_capture_device_values("macos", devices): never null.
func macosAudioValues(devices []macos.VoiceCaptureDevice) []macosAudioDevice {
	values := make([]macosAudioDevice, 0, len(devices))
	for _, d := range devices {
		values = append(values, macosAudioDevice{Backend: macosAudioBackend, ID: d.ID, Label: d.Label})
	}
	return values
}
