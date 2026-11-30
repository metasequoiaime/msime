//go:build linux && !android

package linux

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// The ports of the capture device tests of crates/settings-host/src/desktop_voice.rs (:514-596), the documents read through sjson as serde_json::Value, and the listing over an injected runner, so no test runs pactl, pw-dump or arecord.

func audioTestJSON(t *testing.T, document string) any {
	t.Helper()
	var v any
	if err := sjson.Unmarshal([]byte(document), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func audioTestKeys(devices []AudioDevice) [][3]string {
	keys := [][3]string{}
	for _, d := range devices {
		keys = append(keys, [3]string{d.Backend, d.ID, d.Label})
	}
	return keys
}

func TestAudioPipeWireSourcesPreferNameAndFallBackToSerial(t *testing.T) {
	devices := AudioPipeWireDevices(audioTestJSON(t, `[
		{"id": 11, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source", "node.name": "alsa_input.synthetic", "object.serial": "101", "node.description": "Synthetic microphone"}}},
		{"id": 12, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source/Virtual", "object.serial": 202, "node.nick": "Virtual source"}}},
		{"id": 13, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source"}}},
		{"id": 14, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Sink"}}}
	]`))
	want := [][3]string{{"pipewire", "alsa_input.synthetic", "Synthetic microphone"}, {"pipewire", "202", "Virtual source"}}
	if got := audioTestKeys(devices); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := AudioPipeWireDevices(audioTestJSON(t, `{}`)); len(got) != 0 {
		t.Errorf("an object listed %v", got)
	}
}

func TestAudioPulseSkipsMonitorsAndALSAReadsDescriptions(t *testing.T) {
	pulse := AudioPulseDevices(audioTestJSON(t, `[
		{"name": "alsa_input.usb", "description": "USB Mic"},
		{"name": "alsa_output.speakers.monitor", "description": "Monitor"},
		{"description": "nameless"},
		{"name": "bare"}
	]`))
	if got, want := audioTestKeys(pulse), [][3]string{{"pulse", "alsa_input.usb", "USB Mic"}, {"pulse", "bare", "bare"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("pulse %v, want %v", got, want)
	}
	alsa := AudioALSADevices("null\n    Discard all samples\ndefault\n    Default ALSA Output\nhw:CARD=PCH,DEV=0\n    HDA Intel PCH\nsysdefault\n")
	if got, want := audioTestKeys(alsa), [][3]string{{"alsa", "default", "Default ALSA Output"}, {"alsa", "hw:CARD=PCH,DEV=0", "HDA Intel PCH"}, {"alsa", "sysdefault", "sysdefault"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("alsa %v, want %v", got, want)
	}
}

func TestAudioMergedDevicesAreDeduplicatedBoundedAndSortedByBackend(t *testing.T) {
	alsa := AudioALSADevices("hw:0\n    ALSA\n")
	pulse := AudioPulseDevices(audioTestJSON(t, `[
		{"name": "z-source", "description": "Z"},
		{"name": "a-source", "description": "A"},
		{"name": "a-source", "description": "A again"},
		{"name": "bad\u0007id", "description": "control"},
		{"name": "`+strings.Repeat("x", 129)+`", "description": "long"},
		{"name": "label", "description": "\u0001\u0002"}
	]`))
	pipewire := AudioPipeWireDevices(audioTestJSON(t, `[{"type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source", "node.name": "node-2"}}}]`))
	want := [][3]string{
		{"pulse", "a-source", "A"},
		{"pulse", "label", "label"},
		{"pulse", "z-source", "Z"},
		{"pipewire", "node-2", "node-2"},
		{"alsa", "hw:0", "ALSA"},
	}
	if got := audioTestKeys(AudioMerge(alsa, pulse, pipewire)); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	var many []string
	for n := range 300 {
		many = append(many, fmt.Sprintf(`{"name": "source-%03d"}`, n))
	}
	if got := AudioMerge(AudioPulseDevices(audioTestJSON(t, "["+strings.Join(many, ",")+"]"))); len(got) != 256 {
		t.Errorf("%d devices, want 256", len(got))
	}
}

func TestAudioListAsksTheThreeToolsAndSkipsWhatFails(t *testing.T) {
	var asked []string
	outputs := map[string]string{
		"pactl --format=json list sources": `[{"name":"alsa_input.usb","description":"USB Mic"}]`,
		"pw-dump":                          `not json`,
		"arecord -L":                       "default\n    Default ALSA Output\n",
	}
	run := func(program string, arguments []string) (string, bool) {
		command := strings.Join(append([]string{program}, arguments...), " ")
		asked = append(asked, command)
		output, ok := outputs[command]
		return output, ok
	}
	got := audioTestKeys(AudioList(run, func(b []byte) (any, error) {
		var v any
		err := sjson.Unmarshal(b, &v)
		return v, err
	}))
	if want := [][3]string{{"pulse", "alsa_input.usb", "USB Mic"}, {"alsa", "default", "Default ALSA Output"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if want := []string{"pactl --format=json list sources", "pw-dump", "arecord -L"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %v", asked)
	}
	if got := AudioList(func(string, []string) (string, bool) { return "", false }, nil); got == nil || len(got) != 0 {
		t.Errorf("no tools: %#v", got)
	}
}
