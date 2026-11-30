//go:build darwin

package macos

import (
	"runtime"
	"sort"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"msime/core/base/text"
)

// This file lists the CoreAudio capture devices for desktop.voice_capture_devices, as crates/host-macos's voice_capture_devices (src/lib.rs:169-230) does over native/voice_capture_devices.mm and MSIMEListVoiceCaptureDevices (platforms/macos/src/voice/VoiceCaptureDevice.h:30-79): CoreAudio through purego, the strings it returns through the NSString methods of objc_darwin.go. No device is opened.

const (
	audioCoreAudioPath      = "/System/Library/Frameworks/CoreAudio.framework/CoreAudio"
	audioCoreFoundationPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"

	// The CoreAudio constants the listing uses (CoreAudio/AudioHardware.h, AudioHardwareBase.h).
	audioSystemObject         uint32 = 1                                 // kAudioObjectSystemObject
	audioObjectUnknown        uint32 = 0                                 // kAudioObjectUnknown
	audioPropertyDevices      uint32 = 'd'<<24 | 'e'<<16 | 'v'<<8 | '#'  // kAudioHardwarePropertyDevices
	audioPropertyDefaultInput uint32 = 'd'<<24 | 'I'<<16 | 'n'<<8 | ' '  // kAudioHardwarePropertyDefaultInputDevice
	audioPropertyStreams      uint32 = 's'<<24 | 't'<<16 | 'm'<<8 | '#'  // kAudioDevicePropertyStreams
	audioPropertyDeviceUID    uint32 = 'u'<<24 | 'i'<<16 | 'd'<<8 | ' '  // kAudioDevicePropertyDeviceUID
	audioPropertyName         uint32 = 'l'<<24 | 'n'<<16 | 'a'<<8 | 'm'  // kAudioObjectPropertyName
	audioScopeGlobal          uint32 = 'g'<<24 | 'l'<<16 | 'o'<<8 | 'b'  // kAudioObjectPropertyScopeGlobal
	audioScopeInput           uint32 = 'i'<<24 | 'n'<<16 | 'p'<<8 | 't'  // kAudioDevicePropertyScopeInput
	audioElementMain          uint32 = 0                                 // kAudioObjectPropertyElementMain
	audioDeviceIDBytes               = 4                                 // sizeof(AudioDeviceID)
	audioStreamIDBytes               = 4                                 // sizeof(AudioStreamID)
	audioStringRefBytes              = uint32(unsafe.Sizeof(uintptr(0))) // sizeof(CFStringRef)
	audioMaxTextBytes                = 512                               // the bound on a UID and a label (lib.rs:197-201)
	audioUnnamedDevice               = "未命名录音设备"
)

// audioAddress is AudioObjectPropertyAddress.
type audioAddress struct {
	Selector, Scope, Element uint32
}

// audioAPI is the CoreAudio functions the listing calls, and CFRelease for the strings they return, so tests list devices without real hardware (MSIMEVoiceCaptureDeviceListAPI, VoiceCaptureDevice.h:24-27).
type audioAPI struct {
	size    func(object uint32, address *audioAddress, qualifierSize uint32, qualifier unsafe.Pointer, bytes *uint32) int32
	get     func(object uint32, address *audioAddress, qualifierSize uint32, qualifier unsafe.Pointer, bytes *uint32, data unsafe.Pointer) int32
	release func(ref uintptr)
}

var (
	audioOnce   sync.Once
	audioLoaded *audioAPI
)

// audioLoad loads CoreAudio and CoreFoundation once; nil when either cannot be loaded.
func audioLoad() *audioAPI {
	audioOnce.Do(func() {
		coreAudio, err := purego.Dlopen(audioCoreAudioPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		coreFoundation, err := purego.Dlopen(audioCoreFoundationPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		api := &audioAPI{}
		purego.RegisterLibFunc(&api.size, coreAudio, "AudioObjectGetPropertyDataSize")
		purego.RegisterLibFunc(&api.get, coreAudio, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&api.release, coreFoundation, "CFRelease")
		audioLoaded = api
	})
	return audioLoaded
}

// VoiceCaptureDevice is one input-capable CoreAudio device: ID is its stable UID, Label its name.
type VoiceCaptureDevice struct {
	ID, Label string
}

// VoiceCaptureDevices lists the input-capable CoreAudio devices without opening them: the system default first, then by name as Finder sorts names, then by UID, leaving out devices whose UID or name is not UTF-8, empty, longer than 512 bytes or holds a control character (voice_capture_devices, crates/host-macos/src/lib.rs:182-230). None when CoreAudio cannot be loaded or lists nothing.
func VoiceCaptureDevices() []VoiceCaptureDevice {
	api := audioLoad()
	if api == nil {
		return nil
	}
	return audioListCaptureDevices(*api)
}

// audioCandidate is one device of the listing with the NSStrings it is sorted by.
type audioCandidate struct {
	uid, name objc.ID
	isDefault bool
}

// audioListCaptureDevices is MSIMEListVoiceCaptureDevices (VoiceCaptureDevice.h:30-79) followed by the checks of msime_macos_list_voice_capture_devices (native/voice_capture_devices.mm:8-24) and its Rust callback (lib.rs:186-209), inside one autorelease pool on one OS thread.
func audioListCaptureDevices(api audioAPI) []VoiceCaptureDevice {
	r, err := objcLoad()
	if err != nil {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := r.poolPush()
	defer r.poolPop(pool)
	n := audioLoadSelectors()

	var owned []uintptr
	defer func() {
		for _, ref := range owned {
			api.release(ref)
		}
	}()
	// copyString reads a CFStringRef property of object: the reference, which the caller releases, or 0.
	copyString := func(object uint32, selector uint32) (objc.ID, bool) {
		address := audioAddress{selector, audioScopeGlobal, audioElementMain}
		var value uintptr
		bytes := audioStringRefBytes
		status := api.get(object, &address, 0, nil, &bytes, unsafe.Pointer(&value))
		if status == 0 && value != 0 {
			owned = append(owned, value)
		}
		if status != 0 || bytes != audioStringRefBytes || value == 0 {
			return 0, false
		}
		return objc.ID(value), true
	}

	devicesAddress := audioAddress{audioPropertyDevices, audioScopeGlobal, audioElementMain}
	var bytes uint32
	if api.size(audioSystemObject, &devicesAddress, 0, nil, &bytes) != 0 || bytes == 0 || bytes%audioDeviceIDBytes != 0 {
		return nil
	}
	count := bytes / audioDeviceIDBytes
	ids := make([]uint32, count)
	if api.get(audioSystemObject, &devicesAddress, 0, nil, &bytes, unsafe.Pointer(&ids[0])) != 0 || bytes != count*audioDeviceIDBytes {
		return nil
	}
	defaultID := audioObjectUnknown
	defaultAddress := audioAddress{audioPropertyDefaultInput, audioScopeGlobal, audioElementMain}
	defaultBytes := uint32(audioDeviceIDBytes)
	_ = api.get(audioSystemObject, &defaultAddress, 0, nil, &defaultBytes, unsafe.Pointer(&defaultID))

	var candidates []audioCandidate
	for _, device := range ids {
		streamsAddress := audioAddress{audioPropertyStreams, audioScopeInput, audioElementMain}
		var streamBytes uint32
		if api.size(device, &streamsAddress, 0, nil, &streamBytes) != 0 || streamBytes < audioStreamIDBytes || streamBytes%audioStreamIDBytes != 0 {
			continue
		}
		uid, ok := copyString(device, audioPropertyDeviceUID)
		if !ok || objc.Send[uint](uid, r.length) == 0 {
			continue
		}
		name, ok := copyString(device, audioPropertyName)
		if !ok || objc.Send[uint](name, r.length) == 0 {
			name = r.objcString(audioUnnamedDevice)
		}
		candidates = append(candidates, audioCandidate{uid: uid, name: name, isDefault: device == defaultID})
	}
	// The comparator of sortUsingComparator: (VoiceCaptureDevice.h:71-76).
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if left.isDefault != right.isDefault {
			return left.isDefault
		}
		order := objc.Send[int64](left.name, n.localizedStandardCompare, right.name)
		if order == 0 {
			order = objc.Send[int64](left.uid, n.compare, right.uid)
		}
		return order < 0
	})

	var devices []VoiceCaptureDevice
	for _, c := range candidates {
		uid, uidOK := r.goString(c.uid)
		name, nameOK := r.goString(c.name)
		if !uidOK || !nameOK || !audioAcceptable(uid) || !audioAcceptable(name) {
			continue
		}
		devices = append(devices, VoiceCaptureDevice{ID: uid, Label: name})
	}
	return devices
}

// audioAcceptable is the Rust callback's check of one string, which goString has already found non-empty UTF-8 (lib.rs:197-201).
func audioAcceptable(value string) bool {
	return len(value) <= audioMaxTextBytes && !text.HasDisallowedControlWithOptions(value, false)
}

// audioSelectors are the NSString comparisons the sort uses.
type audioSelectors struct {
	localizedStandardCompare, compare objc.SEL
}

var (
	audioSelectorsOnce   sync.Once
	audioSelectorsLoaded audioSelectors
)

func audioLoadSelectors() audioSelectors {
	audioSelectorsOnce.Do(func() {
		audioSelectorsLoaded = audioSelectors{
			localizedStandardCompare: objc.RegisterName("localizedStandardCompare:"),
			compare:                  objc.RegisterName("compare:"),
		}
	})
	return audioSelectorsLoaded
}
