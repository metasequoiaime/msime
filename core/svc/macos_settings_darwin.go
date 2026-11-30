//go:build darwin

package svc

import (
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/wire"
)

// This file is the macos_settings area: the macos.* methods of crates/settings-host (macos_shell.rs, macos_input.rs, macos_apps.rs, macos_translation.rs) with the envelopes, params checks and descriptions the Rust handlers answer, over core/platform/macos, and the macOS settings.host_paths resolver and system input probe they install. settings-host registers them on macOS only (registry.rs:57-65), so this area builds on darwin only.

func init() {
	addArea("macos_settings", macosSettingsRegister)
}

// macosSettingsMaxNames bounds the identifiers macos.application_names looks up: the preferences keep at most 32 rules per list, so more can only come from a broken page (macos_apps.rs:16-17).
const macosSettingsMaxNames = 64

// macosSettingsMaxIdentifierBytes is the longest identifier looked up: the preferences refuse rule identifiers over 64 bytes (macos_apps.rs:18-19).
const macosSettingsMaxIdentifierBytes = 256

// macosSettingsHost is how the area reaches the system; tests replace every member.
type macosSettingsHost struct {
	// run runs every child: open, defaults, plutil and the installed input method's probe.
	run macos.Runner
	// getenv reads HOME and MSIME_CLIENT_STATE_DIR.
	getenv func(string) string
	// params is what settings_host.init recorded.
	params func() (HostParams, bool)
	// inputMethods is /Library/Input Methods.
	inputMethods string
	// The bundle lookups of host-macos.
	bundleIdentifierAt func(string) (string, bool)
	displayNameAt      func(string) (string, bool)
	applicationName    func(string) (string, bool)
}

// macosSettingsRegister registers the area's methods and installs the macOS settings.host_paths resolver and system input probe (macos_shell.rs:33-56, macos_input.rs:357-378, macos_apps.rs:91-110, macos_translation.rs:102-121).
func macosSettingsRegister(c *wire.Core, d *Deps) {
	h := &macosSettingsHost{
		run:                macos.Run,
		getenv:             d.Getenv,
		params:             d.HostParams,
		inputMethods:       macos.SystemInputMethodsDir,
		bundleIdentifierAt: macos.BundleIdentifierAt,
		displayNameAt:      macos.DisplayNameAt,
		applicationName:    macos.ApplicationName,
	}
	SetHostPathsResolver(h.hostPaths)
	SetSystemInputProbe(h.systemInputStatus)
	h.handle(c)
}

// macosSettingsPathArgs is the one text argument of macos.open_directory and macos.application_info.
var macosSettingsPathArgs = []wire.Arg{{Name: "path", Enc: wire.EncText}}

// handle registers the methods on c, described as the Rust registrations describe them.
func (h *macosSettingsHost) handle(c *wire.Core) {
	Handle(c, Spec{Name: "macos.open_directory", Shape: wire.ShapeMulti, Args: macosSettingsPathArgs}, h.openDirectory)
	Handle(c, Spec{Name: "macos.open_input_source_settings", Shape: wire.ShapeVoid}, h.openInputSourceSettings)
	Handle(c, Spec{Name: "macos.enabled_input_modes", Shape: wire.ShapeVoid}, h.enabledInputModes)
	Handle(c, Spec{Name: "macos.shuangpin_keymap_legacy", Shape: wire.ShapeVoid}, h.shuangpinKeymapLegacy)
	Handle(c, Spec{Name: "macos.application_info", Shape: wire.ShapeMulti, Args: macosSettingsPathArgs}, h.applicationInfo)
	Handle(c, Spec{Name: "macos.application_names", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "bundle_identifiers", Enc: wire.EncJSON}}}, h.applicationNames)
	Handle(c, Spec{Name: "macos.on_device_translation_languages", Shape: wire.ShapeVoid}, h.onDeviceTranslationLanguages)
	Handle(c, Spec{Name: "macos.open_translation_language_settings", Shape: wire.ShapeVoid}, h.openTranslationLanguageSettings)
}

// hostPaths is the macOS settings.host_paths resolver (macos_shell.rs:58-60).
func (h *macosSettingsHost) hostPaths(p HostParams) (HostPaths, error) {
	paths, err := macos.ResolveHostPaths(macos.HostPathsRequest{
		HostOptionsPath: p.HostOptionsPath,
		Edition:         p.Edition,
		Getenv:          h.getenv,
		ParseJSON:       ParseValue,
	})
	if err != nil {
		return HostPaths{}, err
	}
	return HostPaths{
		PreferencesDirectory: paths.PreferencesDirectory,
		AccountDirectory:     paths.AccountDirectory,
		Resources:            paths.Resources,
		StateDirectory:       paths.StateDirectory,
	}, nil
}

// edition is the edition the settings speak for: the one init named, else the HostOptions document's, else full (macos_input.rs:42-56, macos_translation.rs:23-34). Before init it is full.
func (h *macosSettingsHost) edition() *edition.Edition {
	p, ok := h.params()
	if !ok {
		return edition.Full()
	}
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

// inputSources reads the input source lists and defaults of identity's input method.
func (h *macosSettingsHost) inputSources(identity *edition.MacosIdentity) macos.InputSources {
	return macos.InputSources{
		Identity:           identity,
		Home:               h.getenv("HOME"),
		SystemInputMethods: h.inputMethods,
		Run:                h.run,
		ParseJSON:          ParseValue,
	}
}

// systemInputStatus is whether the user has this input method in the system's input source list, for settings.oobe_status (macos_input.rs:278-291).
func (h *macosSettingsHost) systemInputStatus() SystemInputStatus {
	identity := h.edition().Macos()
	if identity == nil {
		return SystemInputStatus{}
	}
	return SystemInputStatus{Enabled: h.inputSources(identity).SystemInputEnabled()}
}

// macosSettingsOpenDirectoryParams is macos_shell.rs's OpenDirectoryParams.
type macosSettingsOpenDirectoryParams struct {
	_    Serde  `serde:"OpenDirectoryParams,deny_unknown_fields"`
	Path string `serde:"path"`
}

// openDirectory is macos.open_directory {path}: create the absolute directory path when it is missing and show it in the Finder; storage when it cannot be created through real directories or the Finder does not open it (macos_shell.rs:242-253).
func (h *macosSettingsHost) openDirectory(r *Request) []byte {
	var p macosSettingsOpenDirectoryParams
	if env := r.Parse(&p); env != nil {
		return env
	}
	if len(p.Path) > macos.MaxPathBytes || !pathtrust.IsAbs(p.Path) {
		return InvalidParams(r.Method, "path must be absolute")
	}
	// Do not canonicalize: the Finder shows the path the page named.
	return h.openDirectoryAt(p.Path)
}

// openDirectoryAt creates path and opens it with /usr/bin/open (macos_shell.rs:231-240).
func (h *macosSettingsHost) openDirectoryAt(path string) []byte {
	if macos.CreateDirectoryAndCheck(path) != nil {
		return Err("storage", nil)
	}
	if !macos.Open(h.run, macos.OpenTool, path) {
		return Err("storage", nil)
	}
	return OK(nil)
}

// openInputSourceSettings is macos.open_input_source_settings: open System Settings on 键盘, where 输入法 adds and removes input sources; unavailable when it does not open (macos_shell.rs:255-271).
func (h *macosSettingsHost) openInputSourceSettings(r *Request) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "open_input_source_settings takes no params")
	}
	if !macos.Open(h.run, macos.OpenTool, macos.KeyboardSettingsURL) {
		return Err("unavailable", nil)
	}
	return OK(nil)
}

// macosSettingsNoParams is macos_input.rs's no_params: nil, or the envelope refusing the params (macos_input.rs:305-311).
func macosSettingsNoParams(r *Request) []byte {
	if TakesNoParams(r.Params) {
		return nil
	}
	return InvalidParams(r.Method, "takes no params")
}

// enabledInputModes is macos.enabled_input_modes: the full identifiers of this input method's modes in the input source list, sorted, or null when no list can be read (macos_input.rs:313-325).
func (h *macosSettingsHost) enabledInputModes(r *Request) []byte {
	if env := macosSettingsNoParams(r); env != nil {
		return env
	}
	identity := h.edition().Macos()
	if identity == nil {
		return OK(nil)
	}
	modes, ok := h.inputSources(identity).EnabledInputModes()
	if !ok {
		return OK(nil)
	}
	return OK(modes)
}

// shuangpinKeymapLegacy is macos.shuangpin_keymap_legacy: the shuangpin key map switch the input method kept in its own defaults; unavailable when defaults cannot run or prints something that is not a boolean (macos_input.rs:327-355).
func (h *macosSettingsHost) shuangpinKeymapLegacy(r *Request) []byte {
	if env := macosSettingsNoParams(r); env != nil {
		return env
	}
	identity := h.edition().Macos()
	if identity == nil {
		return Err("unavailable", nil)
	}
	value, ok := h.inputSources(identity).ShuangpinKeymapLegacy()
	if !ok {
		return Err("unavailable", nil)
	}
	return OK(value)
}

// macosSettingsInfoParams is macos_apps.rs's InfoParams.
type macosSettingsInfoParams struct {
	_    Serde  `serde:"InfoParams,deny_unknown_fields"`
	Path string `serde:"path"`
}

// macosSettingsNamesParams is macos_apps.rs's NamesParams.
type macosSettingsNamesParams struct {
	_                 Serde    `serde:"NamesParams,deny_unknown_fields"`
	BundleIdentifiers []string `serde:"bundle_identifiers"`
}

// macosSettingsApplicationInfo is macos.application_info's value, as json! writes it: members in key order.
type macosSettingsApplicationInfo struct {
	BundleIdentifier string `json:"bundle_identifier"`
	DisplayName      string `json:"display_name"`
}

// macosSettingsApplicationNames is macos.application_names' value.
type macosSettingsApplicationNames struct {
	Names map[string]string `json:"names"`
}

// applicationInfo is macos.application_info {path}: the bundle identifier and the name the Finder shows of the application at an absolute path (macos_apps.rs:35-48).
func (h *macosSettingsHost) applicationInfo(r *Request) []byte {
	var p macosSettingsInfoParams
	if env := r.Parse(&p); env != nil {
		return env
	}
	if len(p.Path) > macos.MaxPathBytes || !pathtrust.IsAbs(p.Path) {
		return InvalidParams(r.Method, "path must be absolute")
	}
	return h.infoAt(p.Path)
}

// infoAt is the answer for path (macos_apps.rs:50-63): a bundle without an identifier can only be a broken package or no application at all, which no rule can name, so it is not_application; a missing display name falls back to the identifier.
func (h *macosSettingsHost) infoAt(path string) []byte {
	identifier, ok := h.bundleIdentifierAt(path)
	if !ok || strings.TrimSpace(identifier) == "" {
		return Err("not_application", nil)
	}
	name, ok := h.displayNameAt(path)
	if !ok || strings.TrimSpace(name) == "" {
		name = identifier
	}
	return OK(macosSettingsApplicationInfo{BundleIdentifier: identifier, DisplayName: name})
}

// applicationNames is macos.application_names {bundle_identifiers}: the names of the installed applications among the identifiers (macos_apps.rs:65-75).
func (h *macosSettingsHost) applicationNames(r *Request) []byte {
	var p macosSettingsNamesParams
	if env := r.Parse(&p); env != nil {
		return env
	}
	return h.namesOf(p.BundleIdentifiers)
}

// namesOf is the names applicationName finds for the identifiers, at most macosSettingsMaxNames of them, skipping empty, oversized and repeated ones (macos_apps.rs:77-89).
func (h *macosSettingsHost) namesOf(identifiers []string) []byte {
	names := map[string]string{}
	if len(identifiers) > macosSettingsMaxNames {
		identifiers = identifiers[:macosSettingsMaxNames]
	}
	for _, identifier := range identifiers {
		if identifier == "" || len(identifier) > macosSettingsMaxIdentifierBytes {
			continue
		}
		if _, seen := names[identifier]; seen {
			continue
		}
		if name, ok := h.applicationName(identifier); ok && strings.TrimSpace(name) != "" {
			names[identifier] = name
		}
	}
	return OK(macosSettingsApplicationNames{Names: names})
}

// onDeviceTranslationLanguages is macos.on_device_translation_languages: the target codes whose Simplified Chinese pair the input method found downloadable but not yet downloaded; unavailable when defaults cannot run (macos_translation.rs:58-81). It takes whatever params it is given, as the Rust handler does not read them.
func (h *macosSettingsHost) onDeviceTranslationLanguages(*Request) []byte {
	identity := h.edition().Macos()
	if identity == nil {
		return Err("unavailable", nil)
	}
	codes, ok := macos.OnDeviceTranslationLanguages(identity, h.run)
	if !ok {
		return Err("unavailable", nil)
	}
	return OK(codes)
}

// openTranslationLanguageSettings is macos.open_translation_language_settings: open 系统设置 > 通用 > 语言与地区, where translation languages are downloaded; unavailable when System Settings does not open (macos_translation.rs:83-100). It takes whatever params it is given.
func (h *macosSettingsHost) openTranslationLanguageSettings(*Request) []byte {
	if !macos.Open(h.run, macos.TranslationOpenTool, macos.LanguageSettingsURL) {
		return Err("unavailable", nil)
	}
	return OK(nil)
}
