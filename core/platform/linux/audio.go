//go:build linux && !android

package linux

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"msime/core/base/text"
)

// This file is the Linux capture device listing of desktop.voice_capture_devices, crates/settings-host/src/desktop_voice.rs:1-5 and :175-393, ported from the Tauri settings shell's linux_audio_devices.rs: PulseAudio sources (pactl), PipeWire audio source nodes (pw-dump) and ALSA PCMs (arecord -L), each tool bounded in time and output, deduplicated per backend and sorted by backend, then id. Ids and labels may identify the user's hardware, so nothing here logs them. core/svc's linux_audio area answers the method.

const (
	// audioMaxDevices is the most devices listed (desktop_voice.rs:188-189).
	audioMaxDevices = 256
	// audioMaxOutputBytes is the most output read from one tool (desktop_voice.rs:190-191).
	audioMaxOutputBytes = 1024 * 1024
	// audioToolTimeout is how long one tool may take (desktop_voice.rs:192-193).
	audioToolTimeout = 2 * time.Second
	// audioMaxIDBytes and audioMaxIDChars bound a device id, audioMaxLabelChars a label (desktop_voice.rs:202-219).
	audioMaxIDBytes    = 512
	audioMaxIDChars    = 128
	audioMaxLabelChars = 160
)

// The backends, in the order the settings page offers them (desktop_voice.rs:231-240).
const (
	AudioBackendPulse    = "pulse"
	AudioBackendPipeWire = "pipewire"
	AudioBackendALSA     = "alsa"
)

// AudioDevice is one capture device: the backend that lists it, the id the voice service records from, and the label the picker shows (desktop_voice.rs:195-200).
type AudioDevice struct {
	Backend string
	ID      string
	Label   string
}

// AudioRunner runs a tool with arguments and returns its standard output, false when it did not exit successfully within the bound or wrote more or other than UTF-8 without NUL. AudioRunTool is the real one; tests give their own.
type AudioRunner func(program string, arguments []string) (string, bool)

// audioAdd adds a device unless the list is full, the id is empty, too long or has control characters, or the backend already has it (add, desktop_voice.rs:202-229). A label loses its control characters, is cut to 160 characters and falls back to the id.
func audioAdd(devices []AudioDevice, backend, id, label string) []AudioDevice {
	if len(devices) >= audioMaxDevices || id == "" || len(id) > audioMaxIDBytes || utf8.RuneCountInString(id) > audioMaxIDChars || text.HasDisallowedControlWithOptions(id, false) {
		return devices
	}
	for _, d := range devices {
		if d.Backend == backend && d.ID == id {
			return devices
		}
	}
	var kept strings.Builder
	count := 0
	for _, c := range label {
		if count == audioMaxLabelChars {
			break
		}
		if unicode.IsControl(c) {
			continue
		}
		kept.WriteRune(c)
		count++
	}
	cleaned := kept.String()
	if cleaned == "" {
		cleaned = id
	}
	return append(devices, AudioDevice{Backend: backend, ID: id, Label: cleaned})
}

// audioBackendRank is backend_rank (desktop_voice.rs:233-240).
func audioBackendRank(backend string) int {
	switch backend {
	case AudioBackendPulse:
		return 0
	case AudioBackendPipeWire:
		return 1
	case AudioBackendALSA:
		return 2
	}
	return 3
}

// audioSort keeps the picker stable whatever order the tools enumerate in: backends in the order the settings page offers them, then the stable endpoint ids, so duplicate labels stay selectable (sort_devices, desktop_voice.rs:231-247). Strings compare by their bytes, as Rust's String does.
func audioSort(devices []AudioDevice) {
	slices.SortStableFunc(devices, func(a, b AudioDevice) int {
		if c := audioBackendRank(a.Backend) - audioBackendRank(b.Backend); c != 0 {
			return c
		}
		if c := strings.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return strings.Compare(a.Label, b.Label)
	})
}

// audioMember is serde_json's value[key]: the member of an object, nil for anything else or a missing member.
func audioMember(value any, key string) any {
	object, _ := value.(map[string]any)
	return object[key]
}

// AudioPipeWireDevices are the audio sources of a pw-dump document, read as a serde_json::Value (pipewire_devices, desktop_voice.rs:292-330). pw-cat accepts a node name or object.serial, and some sources expose only the latter, so a source without a name is listed by its serial.
func AudioPipeWireDevices(document any) []AudioDevice {
	nodes, ok := document.([]any)
	if !ok {
		return nil
	}
	var devices []AudioDevice
	for _, node := range nodes {
		if kind, _ := audioMember(node, "type").(string); kind != "PipeWire:Interface:Node" {
			continue
		}
		props := audioMember(audioMember(node, "info"), "props")
		if class, _ := audioMember(props, "media.class").(string); class != "Audio/Source" && class != "Audio/Source/Virtual" {
			continue
		}
		var id string
		switch name := audioMember(props, "node.name").(type) {
		case string:
			id = name
		default:
			switch serial := audioMember(props, "object.serial").(type) {
			case string:
				id = serial
			case uint64:
				id = strconv.FormatUint(serial, 10)
			default:
				continue
			}
		}
		label, ok := audioMember(props, "node.description").(string)
		if !ok {
			if label, ok = audioMember(props, "node.nick").(string); !ok {
				label = id
			}
		}
		devices = audioAdd(devices, AudioBackendPipeWire, id, label)
	}
	return devices
}

// AudioPulseDevices are the PulseAudio sources of pactl --format=json list sources, read as a serde_json::Value, without the monitor sources, which record playback rather than a microphone (pulse_devices, desktop_voice.rs:332-349).
func AudioPulseDevices(sources any) []AudioDevice {
	list, _ := sources.([]any)
	var devices []AudioDevice
	for _, source := range list {
		id, ok := audioMember(source, "name").(string)
		if !ok || strings.HasSuffix(id, ".monitor") {
			continue
		}
		label, ok := audioMember(source, "description").(string)
		if !ok {
			label = id
		}
		devices = audioAdd(devices, AudioBackendPulse, id, label)
	}
	return devices
}

// audioLines is Rust's str::lines: lines end at "\n" or "\r\n", and a last line without one counts too.
func audioLines(s string) []string {
	var lines []string
	for s != "" {
		line, rest, found := strings.Cut(s, "\n")
		if found {
			line = strings.TrimSuffix(line, "\r")
		}
		lines = append(lines, line)
		s = rest
	}
	return lines
}

// audioStartsWithSpace is line.starts_with(char::is_whitespace).
func audioStartsWithSpace(line string) bool {
	c, size := utf8.DecodeRuneInString(line)
	return size > 0 && unicode.IsSpace(c)
}

// AudioALSADevices are the PCMs of arecord -L: each unindented line names one, the indented line after it describes it; null is no device (alsa_devices, desktop_voice.rs:351-367).
func AudioALSADevices(output string) []AudioDevice {
	lines := audioLines(output)
	var devices []AudioDevice
	for i, line := range lines {
		if line == "" || audioStartsWithSpace(line) || line == "null" {
			continue
		}
		label := line
		if i+1 < len(lines) && audioStartsWithSpace(lines[i+1]) {
			label = strings.TrimFunc(lines[i+1], unicode.IsSpace)
		}
		devices = audioAdd(devices, AudioBackendALSA, line, label)
	}
	return devices
}

// AudioMerge merges per-backend listings into one bounded, deduplicated, sorted list, never nil (merge, desktop_voice.rs:369-377).
func AudioMerge(listings ...[]AudioDevice) []AudioDevice {
	devices := make([]AudioDevice, 0, audioMaxDevices)
	for _, listing := range listings {
		for _, d := range listing {
			devices = audioAdd(devices, d.Backend, d.ID, d.Label)
		}
	}
	audioSort(devices)
	return devices
}

// AudioRunTool is the real AudioRunner (output, desktop_voice.rs:249-290): the tool's stdout when it exits successfully within two seconds and writes at most 1 MiB of UTF-8 without NUL, its stdin and stderr on the null device and in a process group of its own. A tool that overstays is killed.
func AudioRunTool(program string, arguments []string) (string, bool) {
	return setupReadText(program, arguments, audioMaxOutputBytes, audioToolTimeout)
}

// AudioList is the capture devices of this machine as the three tools list them through run, their JSON read with parse as serde_json::from_str::<Value> reads it (list, desktop_voice.rs:379-392). A tool that fails or prints something unreadable lists nothing.
func AudioList(run AudioRunner, parse func([]byte) (any, error)) []AudioDevice {
	var pulse, pipewire, alsa []AudioDevice
	if output, ok := run("pactl", []string{"--format=json", "list", "sources"}); ok {
		if sources, err := parse([]byte(output)); err == nil {
			pulse = AudioPulseDevices(sources)
		}
	}
	if output, ok := run("pw-dump", nil); ok {
		if document, err := parse([]byte(output)); err == nil {
			pipewire = AudioPipeWireDevices(document)
		}
	}
	if output, ok := run("arecord", []string{"-L"}); ok {
		alsa = AudioALSADevices(output)
	}
	return AudioMerge(pulse, pipewire, alsa)
}
