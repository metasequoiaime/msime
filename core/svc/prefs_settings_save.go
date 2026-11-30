//go:build !linux

package svc

import (
	"msime/core/wire"
)

// This file is the prefs_settings_save area: settings.save_preferences {directory, expected_revision, snapshot} with writes_preferences, the settings host's name for save_preferences (crates/settings-host/src/settings.rs:463-473, registered at :587-597), off Linux. There it is dispatch::call("save_preferences", params): the save_preferences row itself, its invalid params naming save_preferences, and the post hooks of save_preferences, of which darwin and windows have none (the only ones are linux_runtime.rs:36-55). On Linux the method saves and publishes the runtime options (linux_runtime::save_preferences), which is P2-44's file under //go:build linux && !android, so exactly one Go registration exists per GOOS. settings-host registers it on the desktop only (register_desktop), so the area registers it where Init accepts a platform: darwin and windows here.

func init() {
	addArea("prefs_settings_save", prefsSettingsSaveRegister)
}

func prefsSettingsSaveRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	spec := Spec{Name: "settings.save_preferences", Flags: FlagWritesPreferences, Shape: wire.ShapeMulti, Args: prefsSaveRow.spec.Args}
	state := newPrefsContext(d)
	Handle(c, spec, func(r *Request) []byte {
		return prefsInvoke(state, prefsSaveRow, prefsSaveRow.spec.Name, r.Params)
	})
}
