package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/resources"
	"msime/core/skin/catalog"
	"msime/core/vocabulary"
	"msime/core/wire"
)

// This file is the settings_misc area: four of the settings.* methods every desktop platform shares (crates/settings-host/src/settings.rs): settings.restored_draft {directory} (:446-462), settings.read_skin_stylesheet {directory, id, relative} (:484-508), settings.export_personal_vocabulary {directory} (:536-550) and settings.oobe_status {directory} (:552-572), with the error codes the Tauri commands answered (preferences_error_code :27-47, wordbook_error_code :49-58). settings-host registers them on the desktop only (register_desktop, :574-640), so the area registers them where Init accepts a platform.
//
// Persisted state, all read only: preferences (<directory>/preferences.json under its read lock, prefs.PreferencesStore.Load) and edition-state-record (<directory>/edition, prefs.PreferencesStore.Edition) for restored_draft and oobe_status; candidate-skins (<directory>/skins/<id>/) for read_skin_stylesheet; vocabulary-wordbooks (<directory>/vocabulary-wordbooks/ under wordbooks.lock, vocabulary.ExportPersonal) for export_personal_vocabulary; dictionary-updates-state (installed.json) and verified-resources-marker for oobe_status's resources_ready (resources.RuntimeResourcesReady), which never rewrites the marker.

func init() {
	addArea("settings_misc", settingsMiscRegister)
}

// settingsMiscDirectoryParams is DirectoryParams (settings.rs:439-443).
type settingsMiscDirectoryParams struct {
	_         Serde  `serde:"DirectoryParams,deny_unknown_fields"`
	Directory string `serde:"directory"`
}

// settingsMiscStylesheetParams is StylesheetParams (settings.rs:475-481).
type settingsMiscStylesheetParams struct {
	_         Serde  `serde:"StylesheetParams,deny_unknown_fields"`
	Directory string `serde:"directory"`
	ID        string `serde:"id"`
	Relative  string `serde:"relative"`
}

// settingsMiscOobeState is OobeState (crates/client-core/src/oobe.rs:9-23) as serde_json::to_value writes it: every member, null for unknown, keys sorted.
type settingsMiscOobeState struct {
	OnboardingSeen   *bool `json:"onboarding_seen"`
	PreferencesSaved *bool `json:"preferences_saved"`
	ResourcesReady   *bool `json:"resources_ready"`
	SystemCurrent    *bool `json:"system_current"`
	SystemEnabled    *bool `json:"system_enabled"`
}

func settingsMiscRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	directoryArgs := []wire.Arg{{Name: "directory", Enc: wire.EncText}}
	// settings.rs:583-586, :599-611, :627-638: no flags, with the text arguments listed.
	Handle(c, Spec{Name: "settings.restored_draft", Shape: wire.ShapeMulti, Args: directoryArgs}, func(r *Request) []byte {
		return settingsMiscRestoredDraft(r, d.HostParams, d.preferencesStore)
	})
	Handle(c, Spec{Name: "settings.read_skin_stylesheet", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}, {Name: "id", Enc: wire.EncText}, {Name: "relative", Enc: wire.EncText}}}, func(r *Request) []byte {
		return settingsMiscReadSkinStylesheet(r, catalog.CheckPackage)
	})
	Handle(c, Spec{Name: "settings.export_personal_vocabulary", Shape: wire.ShapeMulti, Args: directoryArgs}, settingsMiscExportPersonalVocabulary)
	Handle(c, Spec{Name: "settings.oobe_status", Shape: wire.ShapeMulti, Args: directoryArgs}, func(r *Request) []byte {
		return settingsMiscOobeStatus(r, d.HostParams, d.preferencesStore)
	})
}

// settingsMiscPreferencesErrorCode is preferences_error_code (settings.rs:27-47): the code the Tauri settings commands answered for a preferences failure, which the pages act on.
func settingsMiscPreferencesErrorCode(err error) string {
	switch prefs.PreferencesErrorKindOf(err) {
	case prefs.PreferencesConflict:
		return "conflict"
	case prefs.PreferencesInvalidPageSize:
		return "invalid"
	case prefs.PreferencesInvalidFrequency:
		return "frequency_invalid"
	case prefs.PreferencesInvalidMixedInput:
		return "mixed_input_invalid"
	case prefs.PreferencesInvalidFloatingToolbar:
		return "floating_toolbar_invalid"
	case prefs.PreferencesConflictingKeyBindings:
		return "key_conflict"
	case prefs.PreferencesInvalidPlugins:
		return "plugins_invalid"
	case prefs.PreferencesInvalidGameCompatibility:
		return "game_compatibility_invalid"
	case prefs.PreferencesInvalidAppInputModeRules:
		return "app_input_mode_rules_invalid"
	case prefs.PreferencesInvalidVimModeApps:
		return "vim_mode_apps_invalid"
	case prefs.PreferencesInvalidCloudClipboardRelay:
		return "cloud_clipboard_relay_invalid"
	case prefs.PreferencesInvalidCloudClipboardWebDav:
		return "cloud_clipboard_webdav_invalid"
	case prefs.PreferencesInvalidDictionarySyncWebDav:
		return "dictionary_sync_webdav_invalid"
	case prefs.PreferencesUnsupportedFormat, prefs.PreferencesJSON:
		return "format"
	}
	return "storage"
}

// settingsMiscWordbookErrorCode is wordbook_error_code (settings.rs:49-58): the code the Tauri vocabulary commands answered for a word book library failure.
func settingsMiscWordbookErrorCode(err error) string {
	switch vocabulary.ErrorKindOf(err) {
	case vocabulary.ErrorLibraryFull:
		return "wordbook_full"
	case vocabulary.ErrorInvalidWordbook:
		return "invalid"
	case vocabulary.ErrorUnknownWordbook:
		return "wordbook_missing"
	case vocabulary.ErrorImport:
		return "wordbook_unreadable"
	}
	return "storage"
}

// settingsMiscDirectory is directory (settings.rs:70-77): the request's directory when it is an absolute path of at most MAX_PATH_BYTES, else the dispatch_invalid_params envelope to answer with.
func settingsMiscDirectory(r *Request, value string) (string, []byte) {
	if len(value) <= settingsPathsMaxPathBytes && pathtrust.IsAbs(value) {
		return value, nil
	}
	return "", InvalidParams(r.Method, "directory must be absolute")
}

// settingsMiscEdition is edition (settings.rs:95-104): the edition Init named, else the one of the HostOptions document Init named (the store's recorded edition when the document names one that is not a table id), else full; full also before Init and when the document cannot be read.
func settingsMiscEdition(store *prefs.PreferencesStore, hostParams func() (HostParams, bool)) *edition.Edition {
	p, ok := hostParams()
	if !ok {
		return edition.Full()
	}
	if p.Edition != nil {
		return p.Edition
	}
	if p.HostOptionsPath == "" {
		return edition.Full()
	}
	document, ok := ReadHostOptions(p.HostOptionsPath)
	if !ok {
		return edition.Full()
	}
	if e := edition.OfHostOptions(document); e != nil {
		return e
	}
	return store.Edition()
}

// settingsMiscHostOptionsDocument is host_options_document (settings.rs:79-83) for the params hostParams answers.
func settingsMiscHostOptionsDocument(hostParams func() (HostParams, bool)) (any, bool) {
	p, ok := hostParams()
	if !ok || p.HostOptionsPath == "" {
		return nil, false
	}
	return ReadHostOptions(p.HostOptionsPath)
}

// settingsMiscRestoredDraft is restored_draft (settings.rs:445-462): the preferences the restore-defaults button would write for the edition settingsMiscEdition picks, without writing them, written as serde_json::to_value writes Preferences (keys sorted); a failed load answers its preferences error code.
func settingsMiscRestoredDraft(r *Request, hostParams func() (HostParams, bool), stores func(string) *prefs.PreferencesStore) []byte {
	var params settingsMiscDirectoryParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	directory, env := settingsMiscDirectory(r, params.Directory)
	if env != nil {
		return env
	}
	store := stores(directory)
	ed := settingsMiscEdition(store, hostParams)
	snapshot, err := store.Load()
	if err != nil {
		return Err(settingsMiscPreferencesErrorCode(err), nil)
	}
	raw, err := sjson.Marshal(snapshot.Preferences.RestoredToDefaultsFor(ed))
	if err != nil {
		return Err("storage", nil)
	}
	sorted, err := CanonicalJSON(raw)
	if err != nil {
		return Err("storage", nil)
	}
	return OK(json.RawMessage(sorted))
}

// settingsMiscReadSkinStylesheet is read_skin_stylesheet (settings.rs:484-508): a stylesheet of the installed skin id under <directory>/skins, as catalog.ReadStylesheet reads it; every failure answers storage.
func settingsMiscReadSkinStylesheet(r *Request, check catalog.PackageCheck) []byte {
	var params settingsMiscStylesheetParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	directory, env := settingsMiscDirectory(r, params.Directory)
	if env != nil {
		return env
	}
	stylesheet, err := catalog.ReadStylesheet(pathtrust.Join(directory, "skins"), params.ID, params.Relative, check)
	if err != nil {
		return Err("storage", nil)
	}
	return OK(stylesheet)
}

// settingsMiscExportPersonalVocabulary is export_personal_vocabulary (settings.rs:535-550): the personal word book as CSV text, null when there is none yet; a library failure answers its word book error code.
func settingsMiscExportPersonalVocabulary(r *Request) []byte {
	var params settingsMiscDirectoryParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	directory, env := settingsMiscDirectory(r, params.Directory)
	if env != nil {
		return env
	}
	text, ok, err := vocabulary.ExportPersonal(directory)
	if err != nil {
		return Err(settingsMiscWordbookErrorCode(err), nil)
	}
	if !ok {
		return OK(json.RawMessage("null"))
	}
	return OK(text)
}

// settingsMiscOobeStatus is oobe_status (settings.rs:552-572): the first-run facts this process can establish. Resources are ready when the HostOptions document Init named says so (resources.RuntimeResourcesReady, false without a readable document); the preferences are saved when the document in directory loads; the system input source facts come from the probe the platform area installed (SystemInputStatusNow) and stay unknown without one. The desktop installers record no "welcome seen" fact, so that one is always unknown.
func settingsMiscOobeStatus(r *Request, hostParams func() (HostParams, bool), stores func(string) *prefs.PreferencesStore) []byte {
	var params settingsMiscDirectoryParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	directory, env := settingsMiscDirectory(r, params.Directory)
	if env != nil {
		return env
	}
	system := SystemInputStatusNow()
	ready := false
	if document, ok := settingsMiscHostOptionsDocument(hostParams); ok {
		ready = resources.RuntimeResourcesReady(document, func() (resources.ResourceSet, bool) {
			ed := edition.OfHostOptions(document)
			if ed == nil {
				return resources.ResourceSet{}, false
			}
			set, err := ed.ResourceSet()
			return set, err == nil
		})
	}
	_, err := stores(directory).Load()
	saved := err == nil
	return OK(settingsMiscOobeState{
		PreferencesSaved: &saved,
		ResourcesReady:   &ready,
		SystemCurrent:    system.Current,
		SystemEnabled:    system.Enabled,
	})
}
