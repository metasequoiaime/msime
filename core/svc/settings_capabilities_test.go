package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/edition"
	"msime/core/hostsurface"
	"msime/core/prefs"
	"msime/core/wire"
)

// settingsCapabilitiesTestPlatform is this_platform (settings.rs:663-671).
func settingsCapabilitiesTestPlatform(t *testing.T) hostplatform.Platform {
	t.Helper()
	p, ok := compiledPlatform()
	if !ok {
		t.Fatalf("%s has no settings host", runtime.GOOS)
	}
	return p
}

// TestSettingsCapabilitiesPlistReportsAReleaseNumberOrNothing is the_plist_reports_a_release_number_or_nothing (settings.rs:645-661).
func TestSettingsCapabilitiesPlistReportsAReleaseNumberOrNothing(t *testing.T) {
	plist := func(version string) string {
		return "<dict><key>ProductName</key><string>macOS</string><key>ProductVersion</key><string>" + version + "</string></dict>"
	}
	for value, want := range map[string]string{"26.1": "26.1", " 15.7.2 ": "15.7.2"} {
		if got, ok := settingsCapabilitiesProductVersion(plist(value)); !ok || got != want {
			t.Errorf("%q: %q, %v", value, got, ok)
		}
	}
	for _, text := range []string{plist("beta"), plist(""), "<dict></dict>", plist(strings.Repeat("1", 33)), "<key>ProductVersion</key><string>1.0"} {
		if got, ok := settingsCapabilitiesProductVersion(text); ok {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// TestSettingsCapabilitiesAreNarrowedToTheInitEditionElseTheDocuments is capabilities_are_narrowed_to_the_init_edition_else_the_documents (settings.rs:673-724).
func TestSettingsCapabilitiesAreNarrowedToTheInitEditionElseTheDocuments(t *testing.T) {
	platform := settingsCapabilitiesTestPlatform(t)
	none := desktopVoiceTestEnv(nil)
	japanese := edition.ByID("japanese")
	narrowed := settingsCapabilitiesFor(platform, japanese, map[string]any{}, true, none)
	if narrowed.Edition == nil || narrowed.Edition.ID != "japanese" {
		t.Fatalf("edition %+v", narrowed.Edition)
	}
	if len(narrowed.InputSchemes) == 0 {
		t.Error("no schemes")
	}
	for _, s := range narrowed.InputSchemes {
		if !japanese.Offers(s.String()) {
			t.Errorf("japanese offers %s", s)
		}
	}
	if narrowed.FloatingToolbarHandwriting {
		t.Error("an edition without handwriting offers no toolbar button for it")
	}
	tibetan := edition.ByID("tibetan")
	fromDocument := settingsCapabilitiesFor(platform, nil, map[string]any{"edition": "tibetan"}, true, none)
	if fromDocument.Edition == nil || fromDocument.Edition.ID != "tibetan" {
		t.Errorf("document edition %+v", fromDocument.Edition)
	}
	for _, s := range fromDocument.InputSchemes {
		if !tibetan.Offers(s.String()) {
			t.Errorf("tibetan offers %s", s)
		}
	}
	// The init edition wins over the document's.
	if both := settingsCapabilitiesFor(platform, japanese, map[string]any{"edition": "tibetan"}, true, none); both.Edition == nil || both.Edition.ID != "japanese" {
		t.Errorf("both: %+v", both.Edition)
	}
	// Full, from no edition anywhere or an unknown one, is not narrowed.
	for _, c := range []struct {
		document any
		has      bool
	}{{nil, false}, {map[string]any{}, true}, {map[string]any{"edition": "no-such"}, true}} {
		if full := settingsCapabilitiesFor(platform, nil, c.document, c.has, none); full.Edition != nil {
			t.Errorf("%v: %+v", c.document, full.Edition)
		}
	}
}

// TestSettingsCapabilitiesLanguageSchemesNeedTheirInstalledDictionary is language_schemes_need_their_installed_dictionary (settings.rs:726-750).
func TestSettingsCapabilitiesLanguageSchemesNeedTheirInstalledDictionary(t *testing.T) {
	directory := t.TempDir()
	dictionaries := filepath.Join(directory, "language-dictionaries")
	if err := os.Mkdir(dictionaries, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dictionaries, "msime-cantonese.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	schemes := func(document any, besideResources bool) []prefs.InputScheme {
		c := hostsurface.ForPlatform(hostplatform.Windows)
		c.InputSchemes = []prefs.InputScheme{prefs.InputSchemeQuanpin, prefs.InputSchemeCantonese, prefs.InputSchemeZhuyin, prefs.InputSchemeStroke}
		settingsCapabilitiesDropUninstalled(&c, document, true, besideResources)
		return c.InputSchemes
	}
	installed := []prefs.InputScheme{prefs.InputSchemeQuanpin, prefs.InputSchemeCantonese}
	named := map[string]any{"language_dictionaries": dictionaries}
	if got := schemes(named, false); !slices.Equal(got, installed) {
		t.Errorf("named: %v", got)
	}
	beside := map[string]any{"resources": filepath.Join(directory, "resources")}
	if got := schemes(beside, true); !slices.Equal(got, installed) {
		t.Errorf("beside: %v", got)
	}
	if got := schemes(beside, false); !slices.Equal(got, []prefs.InputScheme{prefs.InputSchemeQuanpin}) {
		t.Errorf("only Windows looks beside the resources: %v", got)
	}
	// A relative directory and a dictionary that is a directory do not count.
	if got := schemes(map[string]any{"language_dictionaries": "language-dictionaries"}, false); !slices.Equal(got, []prefs.InputScheme{prefs.InputSchemeQuanpin}) {
		t.Errorf("relative: %v", got)
	}
	if err := os.Mkdir(filepath.Join(dictionaries, "msime-zhuyin.db"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := schemes(named, false); !slices.Equal(got, installed) {
		t.Errorf("a directory in place of the dictionary: %v", got)
	}
}

// TestSettingsCapabilitiesUnpinnedSchemesAreDroppedWhereThePackDownloadsThem shows drop_unpinned_language_schemes (settings.rs:254-268): the schemes the language dictionaries lock pins stay, every other scheme is untouched, and the platform's own list is not changed in place.
func TestSettingsCapabilitiesUnpinnedSchemesAreDroppedWhereThePackDownloadsThem(t *testing.T) {
	c := hostsurface.ForPlatform(hostplatform.MacOS)
	before := slices.Clone(c.InputSchemes)
	original := c.InputSchemes
	settingsCapabilitiesDropUnpinned(&c)
	if !slices.Equal(c.InputSchemes, before) || !slices.Equal(original, before) {
		t.Errorf("the lock pins all three: %v, before %v", c.InputSchemes, before)
	}
}

// TestSettingsCapabilitiesFollowTheBuildTarget shows the runtime fields capabilities fills for this build target (settings.rs:270-277): system fonts on every desktop, the architecture as Rust names it, and the language scheme rule: macOS always keeps the pinned schemes, Windows and Linux keep them while the document does not say the install ships the dictionaries, and offer what it ships once it does.
func TestSettingsCapabilitiesFollowTheBuildTarget(t *testing.T) {
	platform := settingsCapabilitiesTestPlatform(t)
	none := desktopVoiceTestEnv(nil)
	c := settingsCapabilitiesFor(platform, nil, nil, false, none)
	if !c.SystemFonts {
		t.Error("system fonts are not supported")
	}
	if want, ok := settingsCapabilitiesArch(runtime.GOARCH); !ok || c.Arch == nil || *c.Arch != want {
		t.Errorf("arch %v, want %q", c.Arch, want)
	}
	if !slices.Contains(c.InputSchemes, prefs.InputSchemeCantonese) {
		t.Errorf("without a document the pack offers Cantonese: %v", c.InputSchemes)
	}
	// A document whose recorded directory holds two of the three: not packaged, so the pack still offers all three; only macOS ignores the document.
	dictionaries := filepath.Join(t.TempDir(), "language-dictionaries")
	if err := os.Mkdir(dictionaries, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"msime-cantonese.db", "msime-zhuyin.db"} {
		if err := os.WriteFile(filepath.Join(dictionaries, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	document := map[string]any{"language_dictionaries": dictionaries}
	if got := settingsCapabilitiesFor(platform, nil, document, true, none); !slices.Contains(got.InputSchemes, prefs.InputSchemeStroke) {
		t.Errorf("two of three: %v", got.InputSchemes)
	}
	if err := os.WriteFile(filepath.Join(dictionaries, "msime-stroke.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dictionaries, "msime-zhuyin.db")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dictionaries, "msime-zhuyin.db"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Still two of three files: the pack offers all.
	if got := settingsCapabilitiesFor(platform, nil, document, true, none); !slices.Contains(got.InputSchemes, prefs.InputSchemeZhuyin) {
		t.Errorf("a directory for a dictionary: %v", got.InputSchemes)
	}
}

// TestSettingsCapabilitiesAnswerAsTheSettingsHost shows host_capabilities (settings.rs:308-322): PlatformParams as serde reads them, unknown platform, and the value with its keys sorted.
func TestSettingsCapabilitiesAnswerAsTheSettingsHost(t *testing.T) {
	platform := settingsCapabilitiesTestPlatform(t)
	none := desktopVoiceTestEnv(nil)
	before := func() (HostParams, bool) { return HostParams{}, false }
	call := func(params string, hostParams func() (HostParams, bool)) string {
		return string(settingsCapabilitiesAnswer(supportTestRequest("settings.host_capabilities", params), hostParams, none))
	}
	for params, want := range map[string]string{
		`{"platform":""}`:      `{"detail":"unknown platform","error":"dispatch_invalid_params","method":"settings.host_capabilities","ok":false}`,
		`{"platform":"MacOS"}`: `{"detail":"unknown platform","error":"dispatch_invalid_params","method":"settings.host_capabilities","ok":false}`,
	} {
		if got := call(params, before); got != want {
			t.Errorf("%s: %s", params, got)
		}
	}
	for _, params := range []string{`null`, `{}`, `{"platform":7}`, `{"platform":"macos","x":1}`, `[]`} {
		if got := call(params, before); !strings.Contains(got, `"error":"dispatch_invalid_params"`) || strings.Contains(got, "unknown platform") {
			t.Errorf("%s: %s", params, got)
		}
	}
	for _, name := range []string{"macos", "windows", "linux", "ios", "android", "harmony"} {
		got := call(`{"platform":"`+name+`"}`, before)
		var envelope struct {
			OK    bool            `json:"ok"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal([]byte(got), &envelope); err != nil || !envelope.OK {
			t.Fatalf("%s: %s", name, got)
		}
		sorted, err := CanonicalJSON(envelope.Value)
		if err != nil || string(sorted) != string(envelope.Value) {
			t.Errorf("%s: keys not sorted: %s", name, envelope.Value)
		}
		var c hostsurface.HostCapabilities
		if err := json.Unmarshal(envelope.Value, &c); err != nil || c.Platform.AsStr() != name {
			t.Errorf("%s: %v %v", name, c.Platform, err)
		}
	}
	// The edition comes from Init's params, else from the document Init named.
	document := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(document, []byte(`{"edition":"wubi"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []HostParams{{Platform: platform, Edition: edition.ByID("wubi")}, {Platform: platform, HostOptionsPath: document}} {
		got := call(`{"platform":"`+platform.AsStr()+`"}`, func() (HostParams, bool) { return p, true })
		if !strings.Contains(got, `"edition":{"default_scheme":"wubi"`) {
			t.Errorf("%+v: %s", p, got)
		}
	}
}

// TestSettingsCapabilitiesAreasDescribeAsTheRecordedRustDescribe shows the four methods of the settings_capabilities, settings_paths, support and desktop_voice areas describe as the recorded Rust describe answered for them (settings.rs:574-578, support.rs:98-109, desktop_voice.rs:164-172).
func TestSettingsCapabilitiesAreasDescribeAsTheRecordedRustDescribe(t *testing.T) {
	recorded := svcTestRecordedMethods(t)
	c := wire.New(wire.Options{})
	settingsCapabilitiesRegister(c, &Deps{})
	settingsPathsRegister(c, &Deps{})
	supportRegister(c, &Deps{})
	desktopVoiceRegister(c, &Deps{})
	for _, name := range []string{"settings.host_capabilities", "settings.host_paths", "support.app_info", "desktop.voice_model_root"} {
		got, ok := c.Lookup(name)
		if !ok {
			t.Errorf("%s is not registered", name)
			continue
		}
		want, ok := recorded[name]
		if !ok {
			t.Errorf("%s is not in the recorded describe", name)
			continue
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if !svcTestSameJSON(t, raw, want) {
			t.Errorf("%s: %s, recorded %s", name, raw, want)
		}
	}
}
