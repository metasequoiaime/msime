//go:build linux && !android

package svc

import (
	"msime/core/platform/linux"
	"msime/core/wire"
)

// This file is the linux_audio area: desktop.voice_capture_devices on Linux (crates/settings-host/src/desktop_voice.rs:1-5, :31-50, :149-163), the microphones the 语音输入 page lists under 「录音设备」, from core/platform/linux's PulseAudio, PipeWire and ALSA listing: [{backend, id, label}] with backend pulse, pipewire or alsa, [] when there are none. Ids and labels may identify the user's hardware, so nothing here logs them. The macos_audio area answers the same method on darwin; the two never build together.

func init() {
	addArea("linux_audio", linuxAudioRegister)
}

// linuxAudioDevice is one entry of the answer, as json! writes {"backend", "id", "label"}: members in key order.
type linuxAudioDevice struct {
	Backend string `json:"backend"`
	ID      string `json:"id"`
	Label   string `json:"label"`
}

// linuxAudioHost lists the devices; tests replace the runner, so no test runs pactl, pw-dump or arecord.
type linuxAudioHost struct {
	run linux.AudioRunner
}

func linuxAudioRegister(c *wire.Core, _ *Deps) {
	(&linuxAudioHost{run: linux.AudioRunTool}).handle(c)
}

// handle registers the method as desktop_voice.rs:149-163 does: no flags, without params.
func (h *linuxAudioHost) handle(c *wire.Core) {
	Handle(c, Spec{Name: "desktop.voice_capture_devices", Shape: wire.ShapeVoid}, h.captureDevices)
	Handle(c, Spec{Name: "voice_capture_devices", Shape: wire.ShapeVoid}, h.captureDevices)
}

// captureDevices is desktop.voice_capture_devices: params other than none are refused with "takes no params" (no_params, desktop_voice.rs:22-37).
func (h *linuxAudioHost) captureDevices(r *Request) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	devices := linux.AudioList(h.run, ParseValue)
	values := make([]linuxAudioDevice, 0, len(devices))
	for _, d := range devices {
		values = append(values, linuxAudioDevice{Backend: d.Backend, ID: d.ID, Label: d.Label})
	}
	return OK(values)
}
