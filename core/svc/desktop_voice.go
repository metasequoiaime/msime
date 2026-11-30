package svc

import (
	"errors"

	"msime/core/base/hostplatform"
	"msime/core/base/pathtrust"
	"msime/core/edition"
	"msime/core/wire"
)

// This file is the desktop_voice area: desktop.voice_model_root -> {root}, the directory the on-device speech models are installed under, <app data>/voice-models of the Tauri settings app (its local_model_root), so models installed from either settings app are the same models (crates/settings-host/src/desktop_voice.rs:1-5, :62-147, :164-174). The app data directory is Tauri's app_data_dir: ~/Library/Application Support/<settings_bundle_id> on macOS, %APPDATA%\<tauri_identifier> on Windows and $XDG_DATA_HOME/<tauri_identifier> (else ~/.local/share/...) on Linux, for the edition Init named, else the HostOptions document's, else full. Nothing is created; the models themselves are the inventory entry voice-local-models. desktop.voice_capture_devices, the module's other method, is the linux_audio and macos_audio areas'. settings-host registers the method on the desktop only (register_desktop), so the area registers it where Init accepts a platform.

func init() {
	addArea("desktop_voice", desktopVoiceRegister)
}

// desktopVoiceModelDirectory is MODEL_DIRECTORY (desktop_voice.rs:18-19).
const desktopVoiceModelDirectory = "voice-models"

// desktopVoiceRoot is the value json!({"root": ...}) writes.
type desktopVoiceRoot struct {
	Root string `json:"root"`
}

func desktopVoiceRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	// desktop_voice.rs:164-172: no flags, without params.
	Handle(c, Spec{Name: "desktop.voice_model_root", Shape: wire.ShapeVoid}, func(r *Request) []byte {
		return desktopVoiceModelRootAnswer(r, d.HostParams, d.Getenv)
	})
}

// desktopVoiceModelRootAnswer is voice_model_root (desktop_voice.rs:131-147): params other than null or {} are refused with "takes no params"; before Init, or without the directories the root is made from, it fails with voice_model_root_unavailable {detail}.
func desktopVoiceModelRootAnswer(r *Request, hostParams func() (HostParams, bool), getenv func(string) string) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	params, ok := hostParams()
	if !ok {
		return Err("voice_model_root_unavailable", map[string]string{"detail": "the settings host is not initialized"})
	}
	root, err := desktopVoiceModelRoot(params.Platform, desktopVoiceEdition(params), getenv)
	if err != nil {
		return Err("voice_model_root_unavailable", map[string]string{"detail": err.Error()})
	}
	return OK(desktopVoiceRoot{Root: root})
}

// desktopVoiceEdition is edition (desktop_voice.rs:62-76): the one Init named, else the HostOptions document's; a document that cannot be read or names an unknown edition is full.
func desktopVoiceEdition(p HostParams) *edition.Edition {
	if p.Edition != nil {
		return p.Edition
	}
	if p.HostOptionsPath != "" {
		if document, ok := ReadHostOptions(p.HostOptionsPath); ok {
			if ed := edition.OfHostOptions(document); ed != nil {
				return ed
			}
		}
	}
	return edition.Full()
}

// desktopVoiceAbsoluteEnv is absolute_env (desktop_voice.rs:88-93): the variable when it is an absolute path; unset and empty are not.
func desktopVoiceAbsoluteEnv(getenv func(string) string, key string) (string, bool) {
	value := getenv(key)
	return value, value != "" && pathtrust.IsAbs(value)
}

// desktopVoiceModelRoot is model_root (desktop_voice.rs:95-129): the Tauri settings app's app_data_dir on platform for ed, joined with voice-models. The error texts are the voice_model_root_unavailable details.
func desktopVoiceModelRoot(platform hostplatform.Platform, ed *edition.Edition, getenv func(string) string) (string, error) {
	var appData string
	switch platform {
	case hostplatform.MacOS:
		home, ok := desktopVoiceAbsoluteEnv(getenv, "HOME")
		if !ok {
			return "", errors.New("HOME is not an absolute directory")
		}
		identity := ed.Macos()
		if identity == nil {
			return "", errors.New("the edition has no macOS identifiers")
		}
		appData = pathtrust.Join(pathtrust.Join(home, "Library/Application Support"), identity.SettingsBundleID)
	case hostplatform.Windows:
		roaming, ok := desktopVoiceAbsoluteEnv(getenv, "APPDATA")
		if !ok {
			return "", errors.New("APPDATA is not an absolute directory")
		}
		identity := ed.Windows()
		if identity == nil {
			return "", errors.New("the edition has no Windows identifiers")
		}
		appData = pathtrust.Join(roaming, identity.TauriIdentifier)
	case hostplatform.Linux:
		data, ok := desktopVoiceAbsoluteEnv(getenv, "XDG_DATA_HOME")
		if !ok {
			home, hasHome := desktopVoiceAbsoluteEnv(getenv, "HOME")
			if !hasHome {
				return "", errors.New("neither XDG_DATA_HOME nor HOME is an absolute directory")
			}
			data = pathtrust.Join(home, ".local/share")
		}
		identity := ed.Linux()
		if identity == nil {
			return "", errors.New("the edition has no Linux identifiers")
		}
		appData = pathtrust.Join(data, identity.TauriIdentifier)
	default:
		return "", errors.New("not a desktop platform")
	}
	return pathtrust.Join(appData, desktopVoiceModelDirectory), nil
}
