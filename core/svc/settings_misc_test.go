package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

func settingsMiscTestParams(t *testing.T, value any) string {
	t.Helper()
	raw, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func settingsMiscTestHost() (HostParams, bool) { return HostParams{}, false }

func TestSettingsMiscInvalidParamsAndDirectory(t *testing.T) {
	handlers := map[string]func(*Request) []byte{
		"settings.restored_draft": func(r *Request) []byte {
			return settingsMiscRestoredDraft(r, settingsMiscTestHost, prefs.NewPreferencesStore)
		},
		"settings.oobe_status": func(r *Request) []byte {
			return settingsMiscOobeStatus(r, settingsMiscTestHost, prefs.NewPreferencesStore)
		},
		"settings.export_personal_vocabulary": settingsMiscExportPersonalVocabulary,
		"settings.read_skin_stylesheet": func(r *Request) []byte {
			return settingsMiscReadSkinStylesheet(r, func(string, string) bool { return false })
		},
	}
	for name, call := range handlers {
		for _, params := range []string{`null`, `{}`, `{"directory":7}`, `{"directory":"/tmp","unknown":true}`} {
			if got := string(call(supportTestRequest(name, params))); !strings.Contains(got, `"error":"dispatch_invalid_params"`) {
				t.Errorf("%s %s: %s", name, params, got)
			}
		}
		params := map[string]string{"directory": "relative"}
		if name == "settings.read_skin_stylesheet" {
			params["id"], params["relative"] = "sample", "a.css"
		}
		if got := string(call(supportTestRequest(name, settingsMiscTestParams(t, params)))); !strings.Contains(got, `"detail":"directory must be absolute"`) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestSettingsMiscRestoredDraftUsesInitEditionWithoutSaving(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "preferences.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := edition.ByID("wubi")
	got := settingsMiscRestoredDraft(supportTestRequest("settings.restored_draft", settingsMiscTestParams(t, map[string]string{"directory": directory})), func() (HostParams, bool) { return HostParams{Edition: ed}, true }, prefs.NewPreferencesStore)
	want, err := sjson.Marshal(snapshot.Preferences.RestoredToDefaultsFor(ed))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(got, &envelope); err != nil || !envelope.OK || !svcTestSameJSON(t, envelope.Value, want) {
		t.Fatalf("draft: %s (%v)", got, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("draft changed saved preferences: %v", err)
	}
}

func TestSettingsMiscStylesheetAndMissingVocabulary(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, "skins", "sample")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.css"), []byte("\ufeffbody {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	params := settingsMiscTestParams(t, map[string]string{"directory": directory, "id": "sample", "relative": "a.css"})
	r := supportTestRequest("settings.read_skin_stylesheet", params)
	if got := string(settingsMiscReadSkinStylesheet(r, func(string, string) bool { return true })); got != `{"ok":true,"value":"body {}"}` {
		t.Fatal(got)
	}
	if got := string(settingsMiscReadSkinStylesheet(r, func(string, string) bool { return false })); !strings.Contains(got, `"error":"storage"`) {
		t.Fatal(got)
	}
	if got := string(settingsMiscExportPersonalVocabulary(supportTestRequest("settings.export_personal_vocabulary", settingsMiscTestParams(t, map[string]string{"directory": directory})))); got != `{"ok":true,"value":null}` {
		t.Fatal(got)
	}
}

func TestSettingsMiscBasicStylesheetCheckUsesGo(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, "skins", "sample")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'sample'\nname = 'Sample'\nversion = '1'\nbase = 'system'\ntoolbar_stylesheet = 'a.css'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(root, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.css"), []byte("body {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	params := settingsMiscTestParams(t, map[string]string{"directory": directory, "id": "sample", "relative": "a.css"})
	request := supportTestRequest("settings.read_skin_stylesheet", params)
	if got := string(settingsMiscReadSkinStylesheet(request, catalog.CheckPackage)); got != `{"ok":true,"value":"body {}"}` {
		t.Fatal(got)
	}
}

func TestSettingsMiscOobeStatusReportsUnreadablePreferences(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "preferences.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := settingsMiscOobeStatus(supportTestRequest("settings.oobe_status", settingsMiscTestParams(t, map[string]string{"directory": directory})), settingsMiscTestHost, prefs.NewPreferencesStore)
	var envelope struct {
		OK    bool                  `json:"ok"`
		Value settingsMiscOobeState `json:"value"`
	}
	if err := json.Unmarshal(got, &envelope); err != nil || !envelope.OK {
		t.Fatalf("%s: %v", got, err)
	}
	if envelope.Value.PreferencesSaved == nil || *envelope.Value.PreferencesSaved || envelope.Value.ResourcesReady == nil || *envelope.Value.ResourcesReady || envelope.Value.OnboardingSeen != nil {
		t.Fatalf("%s", got)
	}
}

func TestSettingsMiscDescriptionsMatchRust(t *testing.T) {
	recorded := svcTestRecordedMethods(t)
	c := wire.New(wire.Options{})
	settingsMiscRegister(c, &Deps{})
	for _, name := range []string{"settings.restored_draft", "settings.read_skin_stylesheet", "settings.export_personal_vocabulary", "settings.oobe_status"} {
		got, ok := c.Lookup(name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		raw, err := sjson.Marshal(got)
		if err != nil || !svcTestSameJSON(t, raw, recorded[name]) {
			t.Fatalf("%s: %s (%v)", name, raw, err)
		}
	}
}
