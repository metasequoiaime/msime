package voice

import (
	"context"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// device is one capture device as desktop.voice_capture_devices (macOS, Linux) and voice_capture_devices (Windows) list it: the backend and id voice_input.capture_backend and capture_device take when it is chosen, and its name.
type device struct {
	Backend string `json:"backend"`
	ID      string `json:"id"`
	Label   string `json:"label"`
}

// The microphone select's values besides a device's position (voice-device-model.ts).
const (
	deviceSystemDefault = ""
	deviceStored        = "stored"
	deviceForeign       = "foreign"
)

// backendSupported reports whether a stored backend is one this host records with, ignoring case as the hosts do; an empty backend is the system's.
func (p *page) backendSupported(backend string) bool {
	if backend == "" {
		return true
	}
	b := strings.ToLower(backend)
	for _, o := range p.backendOptions() {
		if o[0] == b {
			return true
		}
	}
	return false
}

// deviceReader reads the capture devices for the 录音设备 group, one read at a time, the latest answer kept.
type deviceReader struct {
	p       *page
	devices *core.Signal[[]device]
	loaded  *core.Signal[bool]
	busy    *core.Signal[bool]
	problem *core.Signal[string]
	notice  *core.Signal[string]
}

func newDeviceReader(cx *core.Scope, p *page) *deviceReader {
	return &deviceReader{p: p, devices: core.NewSignalFunc[[]device](cx, nil, nil), loaded: core.NewSignal(cx, false),
		busy: core.NewSignal(cx, false), problem: core.NewSignal(cx, ""), notice: core.NewSignal(cx, locales.DevicesRefreshHint(cx))}
}

// read lists the devices on cx; failed tells the failure's text.
func (d *deviceReader) read(cx *core.Scope, failed string, done func([]device)) {
	if d.busy.GetUntracked() {
		return
	}
	method := d.p.deviceMethod()
	client := d.p.client
	d.busy.Set(true)
	var list []device
	rust.Do(cx, func(ctx context.Context) error {
		return client.Call(ctx, method, nil, &list)
	}, func(err error) {
		d.busy.Set(false)
		if err != nil {
			d.problem.Set(failed)
			return
		}
		d.problem.Set("")
		d.devices.Set(list)
		d.loaded.Set(true)
		if done != nil {
			done(list)
		}
	})
}

// devicesGroup is 录音设备 (VoiceCaptureDevicesSection). A host with one recording backend (macOS, Windows) shows one 麦克风 select, read as it shows, whose first entry is the system default: there a microphone chosen and then unplugged fails to record until the default is chosen again. A stored backend of another platform reads as the system default, marked as ignored, and choosing the default clears it; opening the page rewrites nothing. Linux, whose voice service records through PulseAudio, PipeWire or ALSA, chooses the backend, reads the devices on request and takes a typed device name too.
func (p *page) devicesGroup(cx *core.Scope) core.Node {
	if !p.showCaptureDevices() {
		return nil
	}
	d := newDeviceReader(cx, p)
	if !p.showBackends() {
		return row.Group{Title: locales.DevicesGroup(cx), TestID: "devices-group", Rows: []core.Node{p.microphoneRow(cx, d)}}
	}
	return row.Group{Title: locales.DevicesGroup(cx), Help: []string{locales.DevicesHelp(cx)}, TestID: "devices-group", Rows: p.backendRows(cx, d)}
}

// microphoneRow is the single 麦克风 select.
func (p *page) microphoneRow(cx *core.Scope, d *deviceReader) core.Node {
	// Read as it shows, once the build is done.
	failed := locales.DevicesReadFailedDefault(cx)
	cx.Post(func() { d.read(cx, failed, nil) })
	value := func() string {
		device := p.str("capture_device")
		switch {
		case !p.backendSupported(p.str("capture_backend")):
			return deviceForeign
		case device == "":
			return deviceSystemDefault
		}
		for i, item := range d.devices.Get() {
			if item.ID == device {
				return strconv.Itoa(i)
			}
		}
		return deviceStored
	}
	kind := core.NewMemo(cx, func() string {
		switch v := value(); v {
		case deviceForeign, deviceStored, deviceSystemDefault:
			return v
		}
		return "device"
	})
	sel := core.Dynamic(func(cx *core.Scope) core.Node {
		list := d.devices.Get()
		loaded := d.loaded.Get() || d.problem.Get() != ""
		opts := []ui.Option[string]{{Value: deviceSystemDefault, Label: locales.SystemDefaultDevice(cx), TestID: "microphone-option-default"}}
		for i, item := range list {
			opts = append(opts, ui.Option[string]{Value: strconv.Itoa(i), Label: item.Label, TestID: "microphone-option-" + strconv.Itoa(i)})
		}
		disabled := func() bool { return true }
		switch kind.Get() {
		case deviceForeign:
			opts = append(opts, ui.Option[string]{Value: deviceForeign, Label: locales.ForeignDevice(cx), Disabled: disabled, TestID: "microphone-option-foreign"})
		case deviceStored:
			label := locales.StoredDeviceLoading(cx)
			if loaded {
				label = locales.StoredDeviceMissing(cx)
			}
			opts = append(opts, ui.Option[string]{Value: deviceStored, Label: label, Disabled: disabled, TestID: "microphone-option-stored"})
		}
		// It opens once the devices are read: their answer builds the select again, which would close a list opened before it with only the system default in it.
		return ui.Select[string]{Options: opts, Value: value, Label: locales.Microphone(cx), Disabled: func() bool { return !loaded || p.busy() }, TestID: "microphone-select",
			Style: core.Style{MinWidth: core.Pt(160)},
			OnChange: func(v string) {
				if v == deviceSystemDefault {
					p.set(map[string]any{"capture_backend": "", "capture_device": ""})
					return
				}
				if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(list) {
					p.set(map[string]any{"capture_backend": list[i].Backend, "capture_device": list[i].ID})
				}
			}}
	})
	return row.Row{Title: locales.Microphone(cx), Help: []string{locales.MicrophoneHelp(cx)}, Problem: d.problem.Get, Disabled: p.busy,
		TestID: "microphone", Control: sel}
}

// backendRows are Linux's backend select, the device list read on request and the typed device.
func (p *page) backendRows(cx *core.Scope, d *deviceReader) []core.Node {
	storedBackend := core.NewMemo(cx, func() string { return p.str("capture_backend") })
	backends := core.Dynamic(func(cx *core.Scope) core.Node {
		stored := storedBackend.Get()
		first := locales.SystemDefault(cx)
		if p.linux {
			first = locales.ServiceDefault(cx)
		}
		opts := []ui.Option[string]{{Value: "", Label: first, TestID: "capture-backend-option-default"}}
		for _, o := range p.backendOptions() {
			label := o[1]
			if o[0] == "auto" {
				label = locales.BackendAuto(cx)
			}
			opts = append(opts, ui.Option[string]{Value: o[0], Label: label, TestID: "capture-backend-option-" + o[0]})
		}
		known := stored == ""
		for _, o := range p.backendOptions() {
			known = known || o[0] == stored
		}
		if !known {
			opts = append(opts, ui.Option[string]{Value: stored, Label: locales.BackendUnavailable(cx, stored), Disabled: func() bool { return true },
				TestID: "capture-backend-option-unknown"})
		}
		return selectrow.Row[string]{Title: locales.CaptureBackend(cx), Options: opts, Value: func() string { return p.str("capture_backend") },
			Disabled: p.busy, TestID: "capture-backend",
			OnChange: func(v string) { p.set(map[string]any{"capture_backend": v, "capture_device": ""}) }}
	})
	refreshLabel := func() string {
		if d.busy.Get() {
			return locales.Reading(cx)
		}
		return locales.RefreshDevices(cx)
	}
	refresh := buttonRowFunc(locales.ReadDevices(cx), nil, refreshLabel, func() {
		d.read(cx, locales.DevicesReadFailed(cx), func(list []device) {
			if len(list) > 0 {
				d.notice.Set(locales.DevicesChooseHint(cx))
			} else {
				d.notice.Set(locales.DevicesNone(cx))
			}
		})
	}, func() bool { return d.busy.Get() || p.busy() }, d.notice.Get, d.problem.Get, "devices-refresh")
	available := core.Dynamic(func(cx *core.Scope) core.Node {
		list := d.devices.Get()
		opts := make([]ui.Option[string], 0, len(list))
		for i, item := range list {
			opts = append(opts, ui.Option[string]{Value: strconv.Itoa(i), Label: locales.DeviceWithBackend(cx, item.Label, item.Backend), TestID: "devices-option-" + strconv.Itoa(i)})
		}
		return choiceRow(locales.AvailableDevices(cx), nil, opts,
			func() string {
				backend, id := p.str("capture_backend"), p.str("capture_device")
				for i, item := range list {
					if item.Backend == backend && item.ID == id {
						return strconv.Itoa(i)
					}
				}
				return ""
			},
			func(v string) {
				if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(list) {
					p.set(map[string]any{"capture_backend": list[i].Backend, "capture_device": list[i].ID})
				}
			},
			func() bool { return len(list) == 0 || d.busy.Get() || p.busy() }, nil, "devices-available")
	})
	help := locales.DeviceHelp(cx)
	maxBytes := 128 * 4
	switch {
	case p.windows:
		help, maxBytes = locales.DeviceHelpWindows(cx), 1024
	case p.linux:
		help = locales.DeviceHelpLinux(cx)
	}
	typed := field{Title: locales.DeviceName(cx), Help: []string{help}, MaxBytes: maxBytes, Value: func() string { return p.str("capture_device") },
		OnCommit: p.setString("capture_device"), Disabled: p.busy, TestID: "capture-device"}
	return []core.Node{backends, refresh, available, typed}
}
