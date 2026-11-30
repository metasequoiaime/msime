//go:build darwin

package macos

import (
	"bytes"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/edition"
)

// SystemInputMethodsDir holds the input methods every user shares (macos_input.rs:16-17).
const SystemInputMethodsDir = "/Library/Input Methods"

// DefaultsTool and PlutilTool are the preference tools, by absolute path (macos_input.rs:193-206, 306-313).
const (
	DefaultsTool = "/usr/bin/defaults"
	PlutilTool   = "/usr/bin/plutil"
)

// EnabledModesArgument is what the installed input method answers with its enabled modes: it asks TIS and writes nothing (macos_input.rs:1).
const EnabledModesArgument = "--enabled-input-modes"

// ShuangpinKeymapDefaultsKey is the input method's own defaults key the shuangpin key map switch lived under before the shared preference shuangpin_keymap_hint (macos_input.rs:30-31).
const ShuangpinKeymapDefaultsKey = "MSIMEClientShuangpinKeymap"

const (
	// ProbeTimeout is how long the installed input method may take to answer a probe (macos_input.rs:18-19).
	ProbeTimeout = 5 * time.Second
	// enabledModesProbeMaxBytes: --enabled-input-modes prints a dozen identifiers of under a hundred bytes (macos_input.rs:20-21).
	enabledModesProbeMaxBytes = 16 * 1024
	// maxInputSourcePreferencesBytes is the largest exported preference domain read (macos_input.rs:22-23).
	maxInputSourcePreferencesBytes = 1024 * 1024
	// maxInfoPlistBytes is the largest Info.plist read while checking the installed bundle (macos_input.rs:24-25).
	maxInfoPlistBytes = 1024 * 1024
	// maxDefaultsValueBytes is the largest answer of defaults read for one boolean (macos_input.rs:26-27).
	maxDefaultsValueBytes = 1024
)

// EnabledInputSourceLists are the preference lists macOS records enabled input sources in, as {domain, key}: current releases keep third-party input methods in com.apple.inputsources, older ones in the HIToolbox list (macos_input.rs:33-40).
var EnabledInputSourceLists = [2][2]string{
	{"com.apple.inputsources", "AppleEnabledThirdPartyInputSources"},
	{"com.apple.HIToolbox", "AppleEnabledInputSources"},
}

// InputSources reads which modes of one edition's input method the user has in the system's input source list, and the input method's own defaults, without writing anything (macos_input.rs).
type InputSources struct {
	// Identity is the edition's macOS identity.
	Identity *edition.MacosIdentity
	// Home is HOME as the environment has it; the user's input methods are below it when it is absolute.
	Home string
	// SystemInputMethods is SystemInputMethodsDir; tests point it elsewhere.
	SystemInputMethods string
	// Run runs the children: the probe, defaults and plutil.
	Run Runner
	// ParseJSON reads JSON as serde_json::from_slice::<Value> does (svc.ParseValue).
	ParseJSON func([]byte) (any, error)
}

// InstalledBundle is the installed input method bundle of this edition: the user's copy first, then the system one, as the input method itself is found (macos_input.rs:105-120). A symbolic link or a file in its place counts as none.
func (s InputSources) InstalledBundle() (string, bool) {
	name := s.Identity.InputMethodBundleName()
	var candidates []string
	if pathtrust.IsAbs(s.Home) {
		candidates = append(candidates, pathtrust.Join(pathtrust.Join(s.Home, "Library/Input Methods"), name))
	}
	candidates = append(candidates, pathtrust.Join(s.SystemInputMethods, name))
	for _, bundle := range candidates {
		if info, err := os.Lstat(bundle); err == nil && info.IsDir() {
			return bundle, true
		}
	}
	return "", false
}

// BundleExecutable is the bundle's executable when the bundle is this edition's input method: a regular executable file and an Info.plist naming its bundle id (macos_input.rs:122-145).
func BundleExecutable(bundle string, identity *edition.MacosIdentity) (string, bool) {
	info := pathtrust.Join(bundle, "Contents/Info.plist")
	executable := pathtrust.Join(pathtrust.Join(bundle, "Contents/MacOS"), identity.InputMethodName)
	for _, path := range []string{info, executable} {
		stat, err := os.Lstat(path)
		if err != nil || !stat.Mode().IsRegular() {
			return "", false
		}
	}
	file, err := os.Open(info)
	if err != nil {
		return "", false
	}
	defer file.Close()
	plist, err := io.ReadAll(io.LimitReader(file, maxInfoPlistBytes))
	if err != nil {
		return "", false
	}
	// String::from_utf8_lossy keeps every ASCII byte, so the identifier is found in the bytes exactly where it is found in the lossy text.
	if !bytes.Contains(plist, []byte(identity.InputMethodBundleID)) {
		return "", false
	}
	return executable, true
}

// EnabledModesFromProbeOutput is the probe's answer, one identifier a line, keeping only this input method's modes, which start with its bundle id and a dot (macos_input.rs:177-189). False when the output is not UTF-8.
func EnabledModesFromProbeOutput(output []byte, bundleID string) ([]string, bool) {
	if !utf8.Valid(output) {
		return nil, false
	}
	prefix := bundleID + "."
	modes := []string{}
	for _, line := range strings.Split(string(output), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, prefix) {
			modes = append(modes, line)
		}
	}
	return modes, true
}

// inputSourceEntries is one input source list as JSON: its entries, or false when it is no JSON array.
func (s InputSources) inputSourceEntries(list []byte) ([]any, bool) {
	value, err := s.ParseJSON(list)
	if err != nil {
		return nil, false
	}
	entries, ok := value.([]any)
	return entries, ok
}

// inputSourceString is entry[key] when entry is an object and that member a string, as Value::get and as_str read it.
func inputSourceString(entry any, key string) (string, bool) {
	object, ok := entry.(map[string]any)
	if !ok {
		return "", false
	}
	value, ok := object[key].(string)
	return value, ok
}

// EnabledModesInInputSourceList is the modes of this input method in one input source list's JSON, such as app.msime.inputmethod.MetasequoiaIME.Cantonese (macos_input.rs:191-201).
func (s InputSources) EnabledModesInInputSourceList(list []byte) ([]string, bool) {
	entries, ok := s.inputSourceEntries(list)
	if !ok {
		return nil, false
	}
	modes := []string{}
	for _, entry := range entries {
		if id, ok := inputSourceString(entry, "Bundle ID"); !ok || id != s.Identity.InputMethodBundleID {
			continue
		}
		if mode, ok := inputSourceString(entry, "Input Mode"); ok {
			modes = append(modes, mode)
		}
	}
	return modes, true
}

// EnabledInInputSourceList is whether one input source list's JSON has this input method at all (macos_input.rs:203-211).
func (s InputSources) EnabledInInputSourceList(list []byte) (enabled, ok bool) {
	entries, ok := s.inputSourceEntries(list)
	if !ok {
		return false, false
	}
	for _, entry := range entries {
		if id, ok := inputSourceString(entry, "Bundle ID"); ok && id == s.Identity.InputMethodBundleID {
			return true, true
		}
	}
	return false, true
}

// PreferenceListJSON is one list of a preference domain as JSON, through defaults export (cfprefsd, which is current where the plist file lags) and plutil (macos_input.rs:213-228).
func (s InputSources) PreferenceListJSON(domain, key string) ([]byte, bool) {
	exported, result := s.Run(Command{Path: DefaultsTool, Args: []string{"export", domain, "-"}, Output: true, Max: maxInputSourcePreferencesBytes})
	if result != RunOK {
		return nil, false
	}
	// An empty export still goes to plutil on a pipe, as Rust writes it to the child's standard input; nil would be /dev/null.
	if exported == nil {
		exported = []byte{}
	}
	list, result := s.Run(Command{Path: PlutilTool, Args: []string{"-extract", key, "json", "-o", "-", "-"}, Stdin: exported, Output: true, Max: maxInputSourcePreferencesBytes})
	if result != RunOK {
		return nil, false
	}
	return list, true
}

// Normalized is modes sorted and without duplicates (macos_input.rs:230-236).
func Normalized(modes []string) []string {
	out := slices.Clone(modes)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// EnabledInputModes is the enabled modes of this input method, sorted (macos_input.rs:238-268). The installed bundle is asked first: the preference lists only record the modes a user added by hand, while the ones enabled with the input method show as a single entry without Input Mode. Only when it cannot answer (not installed, too old for the argument, too slow) do the lists count; false when neither can be read.
func (s InputSources) EnabledInputModes() ([]string, bool) {
	if bundle, ok := s.InstalledBundle(); ok {
		if executable, ok := BundleExecutable(bundle, s.Identity); ok {
			if output, result := s.Run(Command{Path: executable, Args: []string{EnabledModesArgument}, Output: true, Max: enabledModesProbeMaxBytes, Timeout: ProbeTimeout}); result == RunOK {
				if modes, ok := EnabledModesFromProbeOutput(output, s.Identity.InputMethodBundleID); ok {
					return Normalized(modes), true
				}
			}
		}
	}
	var all []string
	read := false
	for _, list := range EnabledInputSourceLists {
		data, ok := s.PreferenceListJSON(list[0], list[1])
		if !ok {
			continue
		}
		modes, ok := s.EnabledModesInInputSourceList(data)
		if !ok {
			continue
		}
		all = append(all, modes...)
		read = true
	}
	if !read {
		return nil, false
	}
	return Normalized(all), true
}

// EnabledInAnyList is enabled when any list has this input method; nil only when no list could be read (macos_input.rs:270-276). A nil entry is a list that could not be read.
func EnabledInAnyList(lists []*bool) *bool {
	var found *bool
	for _, enabled := range lists {
		if enabled == nil {
			continue
		}
		v := *enabled
		if found != nil {
			v = *found || v
		}
		found = &v
	}
	return found
}

// SystemInputEnabled is whether the user has this input method in the system's input source list, for settings.oobe_status (macos_input.rs:278-291); nil when no list can be read.
func (s InputSources) SystemInputEnabled() *bool {
	lists := make([]*bool, 0, len(EnabledInputSourceLists))
	for _, list := range EnabledInputSourceLists {
		var enabled *bool
		if data, ok := s.PreferenceListJSON(list[0], list[1]); ok {
			if v, ok := s.EnabledInInputSourceList(data); ok {
				enabled = &v
			}
		}
		lists = append(lists, enabled)
	}
	return EnabledInAnyList(lists)
}

// DefaultsBoolean is the value defaults read printed for a boolean (macos_input.rs:293-303): an unset key, which defaults reports by failing (printed false), reads as false, as boolForKey: does in the input method; false ok when it printed something that is not a boolean.
func DefaultsBoolean(output []byte, printed bool) (value, ok bool) {
	if !printed {
		return false, true
	}
	switch strings.TrimSpace(strings.ToValidUTF8(string(output), "�")) {
	case "1", "true", "TRUE", "YES":
		return true, true
	case "0", "false", "FALSE", "NO":
		return false, true
	}
	return false, false
}

// ShuangpinKeymapLegacy is the shuangpin key map switch the input method kept in its own defaults (MSIMEClientShuangpinKeymap), which it still follows while the shared preferences have no shuangpin_keymap_hint (macos_input.rs:327-355). False ok when defaults cannot run or prints something that is not a boolean.
func (s InputSources) ShuangpinKeymapLegacy() (value, ok bool) {
	output, result := s.Run(Command{Path: DefaultsTool, Args: []string{"read", s.Identity.InputMethodBundleID, ShuangpinKeymapDefaultsKey}, Output: true, Max: maxDefaultsValueBytes})
	if result == RunNotStarted {
		return false, false
	}
	return DefaultsBoolean(output, result == RunOK)
}
