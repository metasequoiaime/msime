package voice

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/settings-nsgo/internal/rust"
)

// shared is a file of packages/ui/src/voice, whose catalogs the Rust exporters write.
func shared(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "packages", "ui", "src", "voice", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTheEmbeddedCatalogsAreTheExportedOnes(t *testing.T) {
	var langs []language
	if err := json.Unmarshal(shared(t, "voice-language-catalog.json"), &langs); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(langs, languages) {
		t.Errorf("data/languages.json differs from voice-language-catalog.json; copy it again")
	}
	var prompts []polishPreset
	if err := json.Unmarshal(shared(t, "polish-prompt-catalog.json"), &prompts); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prompts, polishPresets) {
		t.Errorf("data/polish_prompts.json differs from polish-prompt-catalog.json; copy it again")
	}
	holds, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "packages", "ui", "src", "settings", "voice-hold-key-catalog.ts"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(holds)
	at := 0
	for _, h := range holdKeys {
		for _, s := range []string{h.Key, h.MacOSLabel, h.DesktopLabel, h.OtherLabel, h.MacOSAction, h.DesktopAction, h.OtherAction} {
			i := strings.Index(text[at:], `"`+s+`"`)
			if i < 0 {
				t.Fatalf("hold key %s: %q is not next in voice-hold-key-catalog.ts", h.Key, s)
			}
			at += i
		}
		fallback := "fallback: false"
		if h.Fallback {
			fallback = "fallback: true"
		}
		if i := strings.Index(text[at:], fallback); i < 0 {
			t.Fatalf("hold key %s: fallback differs", h.Key)
		} else {
			at += i
		}
	}
}

func TestLanguageChoicesFollowTheRecognizer(t *testing.T) {
	system := languageChoices(true)
	provider := languageChoices(false)
	if len(system) != 3 || system[0] != (languageChoice{"zh-CN", "中文（普通话）"}) || system[1].Value != "en-US" {
		t.Errorf("system choices %v", system)
	}
	if len(provider) != 4 || provider[3] != (languageChoice{"auto", "自动识别"}) {
		t.Errorf("provider choices %v", provider)
	}
}

func TestHoldKeyPatchWritesEveryChord(t *testing.T) {
	want := map[string]any{"hotkey_ralt": false, "hotkey_rctrl_ralt": false, "hotkey_ctrl_win": true}
	if got := holdKeyPatch("hotkey_ctrl_win"); !reflect.DeepEqual(got, want) {
		t.Errorf("patch %v", got)
	}
	for k, v := range holdKeyPatch("") {
		if v != false {
			t.Errorf("%s on with none chosen", k)
		}
	}
}

func TestModelHelpers(t *testing.T) {
	model := localModel{Path: "/m/sense", DesktopOnly: true}
	if !inUse(model, " /m/sense/ ") || inUse(model, "") || inUse(model, "/m/other") {
		t.Error("inUse")
	}
	if len(visible([]localModel{model}, true, "")) != 0 || len(visible([]localModel{model}, true, "/m/sense")) != 1 || len(visible([]localModel{model}, false, "")) != 1 {
		t.Error("visible")
	}
	if fraction(modelProgress{Downloaded: 1, Total: 3}, true) != 0.33 || fraction(modelProgress{Stage: "done", Total: 1}, true) != 1 || fraction(modelProgress{}, true) != -1 {
		t.Error("fraction")
	}
	for err, code := range map[error]string{
		&rust.Error{Code: "local_model_network: dns failed"}: "local_model_network",
		&rust.Error{Code: "local_model_cancelled"}:           "local_model_cancelled",
		errors.New("local_model_io: disk full"):              "local_model_io",
	} {
		if got := errorCode(err); got != code {
			t.Errorf("errorCode(%v) = %q", err, got)
		}
	}
}

func TestHostOptionsAreReadOnlyAsAnObject(t *testing.T) {
	read := func(doc string) func(string) ([]byte, error) {
		return func(string) ([]byte, error) { return []byte(doc), nil }
	}
	if hostOptions("", read(`{}`)) != nil || hostOptions("/o.json", read(`[]`)) != nil || hostOptions("/o.json", read(`nope`)) != nil {
		t.Error("a missing or malformed document was read")
	}
	if got := hostOptions("/o.json", read(`{"preferences_directory":"/p"}`)); string(got) != `{"preferences_directory":"/p"}` {
		t.Errorf("document %s", got)
	}
	if hostOptions("/o.json", func(string) ([]byte, error) { return nil, os.ErrNotExist }) != nil {
		t.Error("an unreadable document was read")
	}
}
