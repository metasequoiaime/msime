//go:build darwin

package macos

import (
	"slices"
	"strings"
	"testing"
	"unsafe"
)

// audioTestDevice is one device of audioTestFixture: whether it has input streams, and the UID and name CoreAudio reports (empty for a failed read).
type audioTestDevice struct {
	id        uint32
	input     bool
	uid, name string
}

// audioTestFixture answers the listing's CoreAudio calls from devices, as ListFixture of platforms/macos/tests/voice/VoiceCaptureDeviceTest.mm:43-80 does, handing out NSStrings it counts so the test can check each is released once.
type audioTestFixture struct {
	t         *testing.T
	devices   []audioTestDevice
	defaultID uint32
	handed    []uintptr
	released  []uintptr
}

func (f *audioTestFixture) api() audioAPI {
	return audioAPI{size: f.size, get: f.get, release: func(ref uintptr) { f.released = append(f.released, ref) }}
}

func (f *audioTestFixture) device(id uint32) *audioTestDevice {
	for i := range f.devices {
		if f.devices[i].id == id {
			return &f.devices[i]
		}
	}
	f.t.Fatalf("no device %d", id)
	return nil
}

func (f *audioTestFixture) size(object uint32, address *audioAddress, qualifierSize uint32, qualifier unsafe.Pointer, bytes *uint32) int32 {
	if qualifierSize != 0 || qualifier != nil {
		f.t.Error("a qualifier was passed")
	}
	if object == audioSystemObject {
		if address.Selector != audioPropertyDevices {
			f.t.Errorf("system size of %x", address.Selector)
		}
		*bytes = uint32(len(f.devices)) * audioDeviceIDBytes
		return 0
	}
	if address.Selector != audioPropertyStreams || address.Scope != audioScopeInput {
		f.t.Errorf("device size of %x in %x", address.Selector, address.Scope)
	}
	*bytes = 0
	if f.device(object).input {
		*bytes = audioStreamIDBytes
	}
	return 0
}

func (f *audioTestFixture) get(object uint32, address *audioAddress, qualifierSize uint32, qualifier unsafe.Pointer, bytes *uint32, data unsafe.Pointer) int32 {
	if qualifierSize != 0 || qualifier != nil {
		f.t.Error("a qualifier was passed")
	}
	if object == audioSystemObject {
		switch address.Selector {
		case audioPropertyDevices:
			if *bytes != uint32(len(f.devices))*audioDeviceIDBytes {
				f.t.Errorf("device list read into %d bytes", *bytes)
			}
			ids := unsafe.Slice((*uint32)(data), len(f.devices))
			for i, d := range f.devices {
				ids[i] = d.id
			}
			return 0
		case audioPropertyDefaultInput:
			if *bytes != audioDeviceIDBytes {
				f.t.Errorf("default read into %d bytes", *bytes)
			}
			*(*uint32)(data) = f.defaultID
			return 0
		}
		f.t.Errorf("system read of %x", address.Selector)
		return -1
	}
	if *bytes != audioStringRefBytes || address.Scope != audioScopeGlobal {
		f.t.Errorf("string read into %d bytes in %x", *bytes, address.Scope)
	}
	d := f.device(object)
	value := ""
	switch address.Selector {
	case audioPropertyDeviceUID:
		value = d.uid
	case audioPropertyName:
		value = d.name
	default:
		f.t.Errorf("device read of %x", address.Selector)
	}
	if value == "" {
		return -1
	}
	r, err := objcLoad()
	if err != nil {
		f.t.Fatal(err)
	}
	ref := uintptr(r.objcString(value))
	f.handed = append(f.handed, ref)
	*(*uintptr)(data) = ref
	return 0
}

// TestMacosAudioTheListingKeepsInputDevicesDefaultFirst is the listing check of VoiceCaptureDeviceTest.mm:116-124: of four devices, an output-only one and one without a UID are left out, and the default comes first.
func TestMacosAudioTheListingKeepsInputDevicesDefaultFirst(t *testing.T) {
	f := &audioTestFixture{t: t, defaultID: 13, devices: []audioTestDevice{
		{id: 11, input: true, uid: "uid-alpha", name: "Alpha Mic"},
		{id: 12, input: false, uid: "uid-output", name: "Speakers"},
		{id: 13, input: true, uid: "uid-default", name: "Zulu Mic"},
		{id: 14, input: true, name: "No UID"},
	}}
	got := audioListCaptureDevices(f.api())
	want := []VoiceCaptureDevice{{ID: "uid-default", Label: "Zulu Mic"}, {ID: "uid-alpha", Label: "Alpha Mic"}}
	if !slices.Equal(got, want) {
		t.Errorf("listed %+v", got)
	}
	slices.Sort(f.handed)
	slices.Sort(f.released)
	if !slices.Equal(f.handed, f.released) {
		t.Errorf("handed %d strings, released %d", len(f.handed), len(f.released))
	}
}

// TestMacosAudioTheListingSortsNamesAsFinderDoesAndChecksEachString covers the sort of VoiceCaptureDevice.h:71-76 (localizedStandardCompare: on the name, then the UID) and the Rust callback's checks (crates/host-macos/src/lib.rs:186-209): a device without a name is 未命名录音设备, and a UID or name with a control character or over 512 bytes is left out.
func TestMacosAudioTheListingSortsNamesAsFinderDoesAndChecksEachString(t *testing.T) {
	long := strings.Repeat("长", 171) // 513 bytes
	// Device ids start past 1, kAudioObjectSystemObject.
	f := &audioTestFixture{t: t, defaultID: audioObjectUnknown, devices: []audioTestDevice{
		{id: 21, input: true, uid: "uid-10", name: "Mic 10"},
		{id: 22, input: true, uid: "uid-9", name: "Mic 9"},
		{id: 23, input: true, uid: "uid-b", name: "Same"},
		{id: 24, input: true, uid: "uid-a", name: "Same"},
		{id: 25, input: true, uid: "uid-unnamed"},
		{id: 26, input: true, uid: "uid-control\x07", name: "Bell"},
		{id: 27, input: true, uid: "uid-long", name: long},
		{id: 28, input: true, uid: "uid-tab", name: "Tab\tName"},
	}}
	got := audioListCaptureDevices(f.api())
	unnamed := VoiceCaptureDevice{ID: "uid-unnamed", Label: audioUnnamedDevice}
	if !slices.Contains(got, unnamed) {
		t.Errorf("no unnamed device in %+v", got)
	}
	// Where the Han name sorts among the Latin ones depends on the locale, so only the Latin ones are compared in order.
	latin := slices.DeleteFunc(slices.Clone(got), func(d VoiceCaptureDevice) bool { return d == unnamed })
	want := []VoiceCaptureDevice{
		{ID: "uid-9", Label: "Mic 9"},
		{ID: "uid-10", Label: "Mic 10"},
		{ID: "uid-a", Label: "Same"},
		{ID: "uid-b", Label: "Same"},
	}
	if !slices.Equal(latin, want) {
		t.Errorf("listed %+v", got)
	}
	if len(f.handed) != len(f.released) {
		t.Errorf("handed %d strings, released %d", len(f.handed), len(f.released))
	}
}

// TestMacosAudioAnEmptyOrFailedListingIsNone lists nothing when the system reports no devices.
func TestMacosAudioAnEmptyOrFailedListingIsNone(t *testing.T) {
	f := &audioTestFixture{t: t}
	if got := audioListCaptureDevices(f.api()); len(got) != 0 {
		t.Errorf("listed %+v", got)
	}
}

// TestMacosAudioTheSystemListingNeverOpensADevice lists this machine's devices (none on a headless runner), as host-api's listing test does (crates/host-api/src/tests.rs:23639-23650): every entry has a UID and a label.
func TestMacosAudioTheSystemListingNeverOpensADevice(t *testing.T) {
	for _, d := range VoiceCaptureDevices() {
		if d.ID == "" || d.Label == "" {
			t.Errorf("listed %+v", d)
		}
	}
}
