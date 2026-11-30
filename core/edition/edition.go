// Package edition is the Go port of crates/client-core/src/edition.rs: the product editions of shared/contracts/editions.json (msime.EditionsJSON), their platform identities and derived names, their resource locks, the edition a HostOptions document, an installed package or a state root records, and writing that state root record.
//
// The edition table is the single source of truth for which input schemes an edition offers, its default scheme, the preference defaults it lays over the factory defaults, and the resources and features it ships. full is the existing product; the other editions narrow it. Several editions can be installed side by side and are fully isolated, so this package only describes one edition's own shape.
//
// Input schemes and touch keyboard schemes are plain string ids here (the snake_case serde names of InputScheme and TouchKeyboardScheme, crates/engine-runtime/src/prefs/types.rs:11-24,123-167), not preference types: in Rust edition.rs:7 imports the preference types, but in Go core/prefs depends on core/edition (preference defaults are per edition), so the dependency points from prefs to edition and this package must not import core/prefs.
//
// 账号设置的版本过滤位于 core/account/settings_edition.go，避免 edition 与 prefs 形成循环依赖。
package edition

import (
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"sync"

	"msime"
	"msime/core/base/sjson"
	"msime/core/resources"
)

// SchemaVersion is the edition table format this package reads (edition.rs:22).
const SchemaVersion = 1

// FullID is the id of the full edition (edition.rs:233-234). Documents and callers without any edition information are treated as full.
const FullID = "full"

// HostOptionsKey is the key a HostOptions document records the edition id under (edition.rs:251-252). full's documents do not write it, so they stay byte for byte what they were before editions existed and older readers (HostOptions rejects unknown keys) still read them.
const HostOptionsKey = "edition"

// InputSchemeIDs are the serde ids of every InputScheme in declaration order (crates/engine-runtime/src/prefs/types.rs:11-24), which is also the order of compiled_input_schemes (crates/client-core/src/host_surface.rs:551-567). The edition table may only name these; Rust rejects any other value while parsing the table.
var InputSchemeIDs = [10]string{
	"quanpin",
	"shuangpin",
	"wubi",
	"japanese",
	"korean",
	"cantonese",
	"zhuyin",
	"vietnamese",
	"tibetan",
	"stroke",
}

// Edition is one product edition (edition.rs:25-46). Editions come from the embedded table and are shared: callers must not modify the values All and ByID return.
type Edition struct {
	// ID is the edition id, for example full, pinyin or wubi. It is never renamed once written.
	ID string `json:"id"`
	// DisplayName is the product name the system input method list and the settings app show. All editions share one icon.
	DisplayName DisplayName `json:"display_name"`
	// InputSchemes are the input scheme ids this edition offers, in the order of compiled_input_schemes. A scheme not listed does not exist in this edition.
	InputSchemes []string `json:"input_schemes"`
	// DefaultScheme is the default scheme, also the fallback when the preferences name a scheme outside InputSchemes.
	DefaultScheme string `json:"default_scheme"`
	// PreferenceDefaults are the edition defaults laid over the factory preference defaults; the user can still change them.
	PreferenceDefaults PreferenceDefaults `json:"preference_defaults"`
	// Resources are the resources the package carries.
	Resources EditionResources `json:"resources"`
	// Features are the optional features this edition offers.
	Features EditionFeatures `json:"features"`
	// LanguageDictionaries are the language dictionaries this edition needs, entry names of resources/language-dictionaries.lock.json.
	LanguageDictionaries []string `json:"language_dictionaries"`
	// platforms holds the platform identity sections a Go process uses; it is optional in the table (#[serde(default)]) and read through Macos, Windows and Linux.
	platforms *editionPlatforms
}

// editionWire is Edition as the table spells it: Edition keeps its platforms private as Rust does, which a decoder cannot fill.
type editionWire struct {
	ID                   string             `json:"id"`
	DisplayName          DisplayName        `json:"display_name"`
	InputSchemes         []string           `json:"input_schemes"`
	DefaultScheme        string             `json:"default_scheme"`
	PreferenceDefaults   PreferenceDefaults `json:"preference_defaults"`
	Resources            EditionResources   `json:"resources"`
	Features             EditionFeatures    `json:"features"`
	LanguageDictionaries []string           `json:"language_dictionaries"`
	Platforms            *editionPlatforms  `json:"platforms"`
}

// editionPlatforms are the sections of the table's platforms object this package parses (edition.rs:48-57). The keys of the other platforms are read by their build scripts and ignored here, so unknown members are allowed.
type editionPlatforms struct {
	Macos   *MacosIdentity   `json:"macos"`
	Windows *WindowsIdentity `json:"windows"`
	Linux   *LinuxIdentity   `json:"linux"`
}

// LinuxIdentity is an edition's identity on Linux, the table's platforms.linux (edition.rs:59-75). Each edition is its own package and editions can be installed side by side: full installs under /usr, the others under their own /opt/<package>. The C++ host reads the same values through the generated platforms/linux/src/core/LinuxEdition.h and the scripts are rewritten per edition by platforms/linux/scripts/edition_linux.py; the directories, sockets and unit names all three build must agree.
type LinuxIdentity struct {
	_ sjson.DenyUnknownFields
	// Package is the deb and rpm package name, also the prefix of the systemd user units, the icons and the /usr/bin command names.
	Package string `json:"package"`
	// InstallPrefix is /usr for full and /opt/<package> for the other editions.
	InstallPrefix string `json:"install_prefix"`
	// ClientDirectory names each user's state, runtime, downloaded dictionary and cache directories ($XDG_CONFIG_HOME/<client_directory> and so on), and the subdirectories under the prefix's share and lib.
	ClientDirectory string `json:"client_directory"`
	// IBusEngine is the IBus component and engine name.
	IBusEngine string `json:"ibus_engine"`
	// Fcitx5Addon is the Fcitx5 addon and input method entry name.
	Fcitx5Addon string `json:"fcitx5_addon"`
	// TauriIdentifier is the settings app's (Tauri) identifier.
	TauriIdentifier string `json:"tauri_identifier"`
}

// UserUnit is one systemd user unit of this edition (edition.rs:78-81); unit is the part after the package prefix, so voice.socket gives msime-linux-wubi-voice.socket, and msime-linux-voice.socket for full.
func (l *LinuxIdentity) UserUnit(unit string) string {
	return l.Package + "-" + unit
}

// SetupProgram is this edition's first-run setup command (edition.rs:83-86): msime-linux-setup for full, msime-linux-<id>-setup otherwise.
func (l *LinuxIdentity) SetupProgram() string {
	return l.Package + "-setup"
}

// SettingsProgram is this edition's settings app launcher (edition.rs:88-91): msime-linux-settings for full, msime-linux-<id>-settings otherwise.
func (l *LinuxIdentity) SettingsProgram() string {
	return l.Package + "-settings"
}

// WindowsIdentity is an edition's identity on Windows, the table's platforms.windows (edition.rs:94-132). All editions differ pairwise, so several can be installed together and one application can load two editions' TIPs at once. The C++ side (TSF, Server, watchdog, settings window) reads the same values through the generated shared/contracts/msime_edition.h; the pipe, event and directory names both sides build must agree.
type WindowsIdentity struct {
	_ sjson.DenyUnknownFields
	// LangID is the language the input method registers for (a hexadecimal LANGID such as 0x0804).
	LangID string `json:"langid"`
	// CLSID is the TSF text service CLSID, {A1160FE1-...}.
	CLSID string `json:"clsid"`
	// ProfileGUID is the TSF language profile GUID.
	ProfileGUID string `json:"profile_guid"`
	// TSFGuids are the other GUIDs the TSF text service registers, keyed as the table schema names them.
	TSFGuids map[string]string `json:"tsf_guids"`
	// InnoAppID is the Inno Setup AppId.
	InnoAppID string `json:"inno_app_id"`
	// AppName is the product name the installer and Installed apps show.
	AppName string `json:"app_name"`
	// TextServiceDescription is the text service name registered in the system input method list.
	TextServiceDescription string `json:"text_service_description"`
	// InstallDir is the directory under Program Files, also the installer's default data directory %LOCALAPPDATA%\<install_dir>.
	InstallDir string `json:"install_dir"`
	// RegistryKey is the HKLM key that records VersionDir, ServerPath and DataDir.
	RegistryKey string `json:"registry_key"`
	// StateDirectory is the state directory under %LOCALAPPDATA% when there is no DataDir.
	StateDirectory string `json:"state_directory"`
	// UserDataDirectory is the directory under %LOCALAPPDATA% holding each Windows user's anonymous account and usage statistics.
	UserDataDirectory string `json:"user_data_directory"`
	// DataDirEnvironmentVariable is the environment variable that overrides the state directory.
	DataDirEnvironmentVariable string `json:"data_dir_environment_variable"`
	// NameSuffix is appended to named pipes, named events, mutexes and window class names: .<id> for every edition including full. Names without a suffix belong to msime-windows, which no edition of this repository uses.
	NameSuffix string `json:"name_suffix"`
	// WatchdogTask is the watchdog's logon scheduled task.
	WatchdogTask string `json:"watchdog_task"`
	// HostDLL is the file name of the msime-host-api DLL.
	HostDLL string `json:"host_dll"`
	// TauriIdentifier is the identifier of MSIME.exe (Tauri).
	TauriIdentifier string `json:"tauri_identifier"`
	// InstallerBaseName is the installer file name prefix.
	InstallerBaseName string `json:"installer_base_name"`
}

// Named is this edition's named object name (edition.rs:135-138): base followed by NameSuffix, for example <base>.full.
func (w *WindowsIdentity) Named(base string) string {
	return base + w.NameSuffix
}

// PipeName is this edition's named pipe path (edition.rs:140-143), for example \\.\pipe\FanyImeAuxNamedPipe.wubi. base is the pipe name without the edition suffix and the \\.\pipe\ prefix, as in shared/contracts/windows_ipc.h.
func (w *WindowsIdentity) PipeName(base string) string {
	return `\\.\pipe\` + w.Named(base)
}

// MacosIdentity is an edition's identity on macOS, the table's platforms.macos (edition.rs:146-162). All editions differ pairwise, so several can be installed without overwriting each other.
type MacosIdentity struct {
	_ sjson.DenyUnknownFields
	// InputMethodBundleID is the InputMethodKit bundle's CFBundleIdentifier, also its NSUserDefaults domain.
	InputMethodBundleID string `json:"input_method_bundle_id"`
	// InputMethodName is the input method bundle's file name without .app, and its executable name.
	InputMethodName string `json:"input_method_name"`
	// SettingsBundleID is the settings app's bundle identifier, also the name of its state directory under Application Support.
	SettingsBundleID string `json:"settings_bundle_id"`
	// KeychainService is the keychain service the native account window stores the access token under; the refresh token is under this name followed by .refresh.
	KeychainService string `json:"keychain_service"`
	// Cask is the Homebrew cask name.
	Cask string `json:"cask"`
	// DMGPrefix is the file name prefix of the release package (<dmg_prefix>-<version>-universal.pkg) and the Sparkle update archives. The field name dates from the DMG era and is frozen.
	DMGPrefix string `json:"dmg_prefix"`
}

// InputMethodBundleName is the input method bundle's file name (edition.rs:164-168), for example 水杉输入法.app.
func (m *MacosIdentity) InputMethodBundleName() string {
	return m.InputMethodName + ".app"
}

// DisplayName is an edition's product name (edition.rs:171-178).
type DisplayName struct {
	_      sjson.DenyUnknownFields
	ZhHans string `json:"zh-Hans"`
	En     string `json:"en"`
}

// PreferenceDefaults are an edition's defaults (edition.rs:180-189); nil keeps the factory default. Unknown members are rejected: a misspelled key silently ignored would ship the edition with a wrong default.
type PreferenceDefaults struct {
	_ sjson.DenyUnknownFields
	// WubiMixedPinyin is the default of Wubi mixed pinyin.
	WubiMixedPinyin *bool `json:"wubi_mixed_pinyin"`
}

// EditionResources are the resources an edition's package carries (edition.rs:191-197).
type EditionResources struct {
	_ sjson.DenyUnknownFields
	// Components are names of the table's resource_components.
	Components []string `json:"components"`
}

// EditionFeatures are the optional features an edition offers (edition.rs:199-211).
type EditionFeatures struct {
	_ sjson.DenyUnknownFields
	// TemporaryJapanese is temporary Japanese input.
	TemporaryJapanese bool `json:"temporary_japanese"`
	// NeuralKeyboard is the neural sentence reranking.
	NeuralKeyboard bool `json:"neural_keyboard"`
	// OfflineGlosses are the offline candidate glosses for target languages other than English (offline-glosses/zh-<language>.db). They look glosses up by Chinese candidate, so only editions offering a Chinese scheme carry them (scripts/test-editions.py checks the two are equal); editions where it is false package them on no platform.
	OfflineGlosses bool `json:"offline_glosses"`
	// Handwriting is handwriting input. The desktop Zinnia model (handwriting-zh_CN.model) and Android's ML Kit model (zh-Hani-CN) only know Han characters, so likewise only editions offering a Chinese scheme have it; where it is false the handwriting model is neither packaged nor downloaded and there is no handwriting panel, entry or settings page.
	Handwriting bool `json:"handwriting"`
}

// editionTable is the part of the table this package reads (edition.rs:213-217); resource_components is checked by scripts/test-editions.py and the tests.
type editionTable struct {
	SchemaVersion uint32    `json:"schema_version"`
	Editions      []Edition `json:"editions"`
}

// editionsLoaded parses the embedded table once (edition.rs:219-230). The table is part of the build, so a table this package cannot read is a build defect and panics, as Rust's expect and assert do.
var editionsLoaded = sync.OnceValue(func() []Edition {
	editions, err := editionsParse(msime.EditionsJSON)
	if err != nil {
		panic("shared/contracts/editions.json is valid: " + err.Error())
	}
	return editions
})

// editionsParse reads an edition table as serde_json::from_str::<EditionTable> does and checks its schema version. It also rejects scheme ids outside InputSchemeIDs, which Rust's InputScheme enum rejects while parsing.
func editionsParse(data []byte) ([]Edition, error) {
	var table editionTable
	if err := editionsUnmarshal(data, &table); err != nil {
		return nil, err
	}
	if table.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("shared/contracts/editions.json schema_version: %d, expected %d", table.SchemaVersion, SchemaVersion)
	}
	for _, edition := range table.Editions {
		for _, scheme := range append(slices.Clone(edition.InputSchemes), edition.DefaultScheme) {
			if !slices.Contains(InputSchemeIDs[:], scheme) {
				return nil, fmt.Errorf("edition %s: unknown variant `%s`", edition.ID, scheme)
			}
		}
	}
	return table.Editions, nil
}

// UnmarshalJSON reads an edition with serde's required-field rule (see editionsUnmarshal).
func (e *Edition) UnmarshalJSON(data []byte) error {
	var wire editionWire
	if err := editionsUnmarshal(data, &wire); err != nil {
		return err
	}
	*e = Edition{
		ID:                   wire.ID,
		DisplayName:          wire.DisplayName,
		InputSchemes:         wire.InputSchemes,
		DefaultScheme:        wire.DefaultScheme,
		PreferenceDefaults:   wire.PreferenceDefaults,
		Resources:            wire.Resources,
		Features:             wire.Features,
		LanguageDictionaries: wire.LanguageDictionaries,
		platforms:            wire.Platforms,
	}
	return nil
}

// UnmarshalJSON reads the section with serde's required-field rule (see editionsUnmarshal).
func (l *LinuxIdentity) UnmarshalJSON(data []byte) error {
	type plain LinuxIdentity
	return editionsUnmarshal(data, (*plain)(l))
}

// UnmarshalJSON reads the section with serde's required-field rule (see editionsUnmarshal).
func (w *WindowsIdentity) UnmarshalJSON(data []byte) error {
	type plain WindowsIdentity
	return editionsUnmarshal(data, (*plain)(w))
}

// UnmarshalJSON reads the section with serde's required-field rule (see editionsUnmarshal).
func (m *MacosIdentity) UnmarshalJSON(data []byte) error {
	type plain MacosIdentity
	return editionsUnmarshal(data, (*plain)(m))
}

// UnmarshalJSON reads the name with serde's required-field rule (see editionsUnmarshal).
func (d *DisplayName) UnmarshalJSON(data []byte) error {
	type plain DisplayName
	return editionsUnmarshal(data, (*plain)(d))
}

// UnmarshalJSON reads the defaults with serde's required-field rule (see editionsUnmarshal).
func (p *PreferenceDefaults) UnmarshalJSON(data []byte) error {
	type plain PreferenceDefaults
	return editionsUnmarshal(data, (*plain)(p))
}

// UnmarshalJSON reads the resources with serde's required-field rule (see editionsUnmarshal).
func (r *EditionResources) UnmarshalJSON(data []byte) error {
	type plain EditionResources
	return editionsUnmarshal(data, (*plain)(r))
}

// UnmarshalJSON reads the features with serde's required-field rule (see editionsUnmarshal).
func (f *EditionFeatures) UnmarshalJSON(data []byte) error {
	type plain EditionFeatures
	return editionsUnmarshal(data, (*plain)(f))
}

// editionsUnmarshal decodes data into target (a pointer to a struct) through sjson and then enforces what sjson leaves out: serde_json fails when a member without #[serde(default)] is missing, while sjson keeps the Go field as it was. In this package exactly the pointer fields are the defaulted ones (Option fields and Edition.platforms), so every other tagged field must be present and not null.
func editionsUnmarshal(data []byte, target any) error {
	if err := sjson.Unmarshal(data, target); err != nil {
		return err
	}
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil {
		return err
	}
	structType := reflect.TypeOf(target).Elem()
	for i := range structType.NumField() {
		field := structType.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || field.Type.Kind() == reflect.Pointer {
			continue
		}
		value, present := members[name]
		if !present {
			return fmt.Errorf("missing field `%s`", name)
		}
		if value == nil {
			return fmt.Errorf("invalid type: null, expected field `%s`", name)
		}
	}
	return nil
}

// All returns every edition, full first (edition.rs:236-239).
func All() []*Edition {
	editions := editionsLoaded()
	all := make([]*Edition, len(editions))
	for i := range editions {
		all[i] = &editions[i]
	}
	return all
}

// ByID looks an edition up by id; nil when the table has no such id (edition.rs:241-244).
func ByID(id string) *Edition {
	editions := editionsLoaded()
	for i := range editions {
		if editions[i].ID == id {
			return &editions[i]
		}
	}
	return nil
}

// Full is the full edition, the existing product itself (edition.rs:246-249).
func Full() *Edition {
	full := ByID(FullID)
	if full == nil {
		panic("shared/contracts/editions.json defines the full edition")
	}
	return full
}

// IsFull reports whether this is the full edition (edition.rs:254-257).
func (e *Edition) IsFull() bool {
	return e.ID == FullID
}

// editionResourceLockPaths are the lock files of the editions, under their paths in msime.ResourceLocks (edition.rs:259-280). full's lock is resources/desktop-dictionary.lock.json itself, so full's resource directory, digests and user dictionary generation (ResourceSet.Generation) are what they were before editions existed; the other editions' locks are generated mechanically from it by scripts/editions.py gen-locks according to the table's resources.components and committed, and scripts/test-editions.py checks they have not drifted. They are listed one by one as Rust lists its include_str! paths: adding an edition adds a line here.
var editionResourceLockPaths = map[string]string{
	FullID:       "resources/desktop-dictionary.lock.json",
	"pinyin":     "resources/editions/pinyin.lock.json",
	"wubi":       "resources/editions/wubi.lock.json",
	"japanese":   "resources/editions/japanese.lock.json",
	"vietnamese": "resources/editions/vietnamese.lock.json",
	"tibetan":    "resources/editions/tibetan.lock.json",
}

// ResourceLock returns the text of this edition's resource lock (edition.rs:259-280); false when the table's id has no lock file.
func (e *Edition) ResourceLock() ([]byte, bool) {
	path, ok := editionResourceLockPaths[e.ID]
	if !ok {
		return nil, false
	}
	lock, err := fs.ReadFile(msime.ResourceLocks, path)
	if err != nil {
		panic("the embedded resource lock " + path + " is readable: " + err.Error())
	}
	return lock, true
}

// ResourceSet returns this edition's resource lock: the resource directory must hold exactly these files and the user dictionary generation is computed from it (edition.rs:282-289). A missing or invalid lock is resources.ErrInvalidManifest.
func (e *Edition) ResourceSet() (resources.ResourceSet, error) {
	lock, ok := e.ResourceLock()
	if !ok {
		return resources.ResourceSet{}, resources.ErrInvalidManifest
	}
	set, err := resources.DecodeResourceSet(lock)
	if err != nil {
		return resources.ResourceSet{}, resources.ErrInvalidManifest
	}
	if err := set.Validate(); err != nil {
		return resources.ResourceSet{}, err
	}
	return set, nil
}

// Offers reports whether this edition offers the input scheme with id scheme (edition.rs:291-294).
func (e *Edition) Offers(scheme string) bool {
	return slices.Contains(e.InputSchemes, scheme)
}

// editionTouchInputSchemes maps each touch keyboard scheme id (TouchKeyboardScheme, crates/engine-runtime/src/prefs/types.rs:123-167) except handwriting to the input scheme id behind its entry (edition.rs:298-321).
var editionTouchInputSchemes = map[string]string{
	"quanpin":             "quanpin",
	"nine_key":            "quanpin",
	"fourteen_key":        "quanpin",
	"eighteen_key":        "quanpin",
	"nine_key_shuangpin":  "quanpin",
	"xiaohe":              "shuangpin",
	"ziranma":             "shuangpin",
	"microsoft":           "shuangpin",
	"shoudao":             "shuangpin",
	"wubi":                "wubi",
	"japanese_nine_key":   "japanese",
	"japanese":            "japanese",
	"korean":              "korean",
	"cantonese":           "cantonese",
	"cantonese_shuangpin": "cantonese",
	"zhuyin":              "zhuyin",
	"zhuyin_nine_key":     "zhuyin",
	"vietnamese":          "vietnamese",
	"tibetan":             "tibetan",
	"stroke":              "stroke",
}

// OffersTouchScheme reports whether this edition's touch keyboard offers the entry with touch scheme id scheme (edition.rs:296-323): it does when the input scheme behind the entry is in this edition. Handwriting belongs to no input scheme (the platform's recognizer does it, not an Engine scheme) and follows features.handwriting instead: the handwriting panel writes Han characters (Android uses ML Kit's zh-Hani-CN model), so only editions offering a Chinese scheme have it; full, pinyin and wubi do, the Japanese, Vietnamese and Tibetan editions do not. An id that is not a TouchKeyboardScheme is not offered; Rust's enum cannot hold one.
func (e *Edition) OffersTouchScheme(scheme string) bool {
	if scheme == "handwriting" {
		return e.Features.Handwriting
	}
	input, ok := editionTouchInputSchemes[scheme]
	return ok && e.Offers(input)
}

// MCPServerName is the key this edition registers msime-mcp under in an AI assistant's mcpServers configuration (edition.rs:325-332): msime for full, msime-<id> otherwise, so editions installed together each keep their own entry.
func (e *Edition) MCPServerName() string {
	if e.IsFull() {
		return "msime"
	}
	return "msime-" + e.ID
}

// OfHostOptions returns the edition a HostOptions document records (edition.rs:334-341); document is the document as sjson decodes it into an any value. No edition key (or null), and a document that is not an object, mean full, as serde_json::Value::get finds nothing there; a value that is not a table id gives nil, and the caller should reject the document rather than guess full.
func OfHostOptions(document any) *Edition {
	object, ok := document.(map[string]any)
	if !ok {
		return Full()
	}
	switch value := object[HostOptionsKey].(type) {
	case nil:
		return Full()
	case string:
		return ByID(value)
	default:
		return nil
	}
}

// Macos is this edition's macOS identity; nil when the table has no macOS section for it yet (edition.rs:343-346).
func (e *Edition) Macos() *MacosIdentity {
	if e.platforms == nil {
		return nil
	}
	return e.platforms.Macos
}

// Windows is this edition's Windows identity; nil when the table has no Windows section for it yet (edition.rs:348-351).
func (e *Edition) Windows() *WindowsIdentity {
	if e.platforms == nil {
		return nil
	}
	return e.platforms.Windows
}

// Linux is this edition's Linux identity; nil when the table has no Linux section for it yet (edition.rs:353-356).
func (e *Edition) Linux() *LinuxIdentity {
	if e.platforms == nil {
		return nil
	}
	return e.platforms.Linux
}
