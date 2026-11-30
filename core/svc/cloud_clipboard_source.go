package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/prefs"
	"msime/core/wire"
)

const cloudClipboardSourceDirectoryLimit = 16384

func init() { addArea("cloud_clipboard_source", cloudClipboardSourceRegister) }

func cloudClipboardSourceRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "cloud_clipboard_source", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}}}, func(r *Request) []byte {
		return cloudClipboardSource(r, d.preferencesStore)
	})
}

func cloudClipboardSource(r *Request, stores func(string) *prefs.PreferencesStore) []byte {
	var directory string
	if failure := r.Parse(&directory); failure != nil {
		return failure
	}
	if len(directory) > cloudClipboardSourceDirectoryLimit {
		return Err("invalid preferences directory buffer", nil)
	}
	if !pathtrust.IsAbs(directory) {
		return Err("preferences directory must be absolute", nil)
	}
	snapshot, err := stores(directory).Load()
	if err != nil {
		return Err("storage", nil)
	}
	preferences := snapshot.Preferences
	if preferences.CloudClipboardWebDav.IsConfigured() {
		if preferences.CloudClipboardRelay.IsConfigured() || !preferences.CloudClipboardWebDav.Validate() {
			return Err("relay_not_configured", nil)
		}
		return OK(map[string]any{"source": "relay", "backend": "webdav", "revision": snapshot.Revision})
	}
	if preferences.CloudClipboardRelay.IsConfigured() {
		if !preferences.CloudClipboardRelay.Validate() {
			return Err("relay_not_configured", nil)
		}
		return OK(map[string]any{"source": "relay", "backend": "relay", "revision": snapshot.Revision})
	}
	return OK(map[string]any{"source": "account", "revision": snapshot.Revision})
}
