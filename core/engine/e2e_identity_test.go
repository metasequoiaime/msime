package engine

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestE2EHasIdentityMatchesClipboardAndLearningFormats(t *testing.T) {
	secret := strings.Repeat("\x01", 32)
	key := strings.Repeat("\x02", 32)
	approver := strings.Repeat("\x03", 32)
	encode := func(value string) string { return base64.RawURLEncoding.EncodeToString([]byte(value)) }

	clipboardKey := "adbf2e90f1a25f07c0ed00dab2fe0111"
	learningKey := "623094f752e30f5a8cc9ca3b612d1a42"
	cases := []struct {
		name   string
		domain string
		value  string
		valid  bool
	}{
		{"clipboard pending", "clipboard", "v1." + encode(secret), true},
		{"clipboard approved", "clipboard", "v1." + encode(secret) + "." + clipboardKey + "." + encode(key), true},
		{"clipboard wrong key id", "clipboard", "v1." + encode(secret) + "." + strings.Repeat("0", 32) + "." + encode(key), false},
		{"learning pending", "learning", "v1." + encode(secret), true},
		{"learning confirmed", "learning", "v1." + encode(secret) + "." + learningKey + "." + encode(key) + "." + encode(approver) + ".confirmed", true},
		{"learning rejected", "learning", "v1." + encode(secret) + "." + learningKey + ".-." + encode(approver) + ".rejected", true},
		{"learning rejected with key", "learning", "v1." + encode(secret) + "." + learningKey + "." + encode(key) + "." + encode(approver) + ".rejected", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			valid, err := (&Engine{}).E2EHasIdentity(testCase.domain, testCase.value)
			if err != nil || valid != testCase.valid {
				t.Fatalf("valid=%v err=%v, want %v", valid, err, testCase.valid)
			}
		})
	}
}

func TestE2EIdentityMatchesFrozenCorpus(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "go", "testdata", "e2e-codec.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Inputs []struct {
			Kind   string  `json:"kind"`
			Domain string  `json:"domain"`
			Value  string  `json:"value"`
			Stored *string `json:"stored"`
		} `json:"inputs"`
		Results []struct {
			Value json.RawMessage `json:"value"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	for index, input := range corpus.Inputs {
		if input.Kind == "drive" {
			continue
		}
		t.Run(string(rune('a'+index)), func(t *testing.T) {
			result := corpus.Results[index].Value
			if len(result) == 0 {
				t.Fatal("missing corpus result")
			}
			var expected any
			if err := json.Unmarshal(result, &expected); err != nil {
				t.Fatal(err)
			}
			var actual any
			engine := &Engine{}
			switch input.Kind {
			case "valid":
				valid, err := engine.E2EHasIdentity(input.Domain, input.Value)
				if err != nil {
					t.Fatal(err)
				}
				actual = valid
			case "other_identity":
				value, err := engine.E2EOtherIdentity(input.Domain, input.Stored, input.Value)
				if err != nil {
					t.Fatal(err)
				}
				actual = value
			default:
				t.Fatalf("unexpected kind %q", input.Kind)
			}
			if !equalJSONValue(actual, expected) {
				t.Fatalf("actual=%#v expected=%#v", actual, expected)
			}
		})
	}
}

func equalJSONValue(actual, expected any) bool {
	actualJSON, err := json.Marshal(actual)
	if err != nil {
		return false
	}
	expectedJSON, err := json.Marshal(expected)
	return err == nil && string(actualJSON) == string(expectedJSON)
}

func TestE2EOtherIdentityPreservesRustConflictSemantics(t *testing.T) {
	secret := strings.Repeat("\x01", 32)
	other := strings.Repeat("\x04", 32)
	encode := func(value string) string { return base64.RawURLEncoding.EncodeToString([]byte(value)) }
	first := "v1." + encode(secret)
	second := "v1." + encode(other)

	engine := &Engine{}
	if conflict, err := engine.E2EOtherIdentity("clipboard", &first, first); err != nil || conflict != nil {
		t.Fatalf("same identity conflict=%v err=%v", conflict, err)
	}
	if conflict, err := engine.E2EOtherIdentity("clipboard", &first, second); err != nil || conflict == nil || *conflict != first {
		t.Fatalf("other identity conflict=%v err=%v", conflict, err)
	}
	invalid := "not-a-keystore"
	if conflict, err := engine.E2EOtherIdentity("clipboard", &invalid, second); err != nil || conflict != nil {
		t.Fatalf("invalid stored conflict=%v err=%v", conflict, err)
	}
}

func TestE2EIdentityRejectsUnknownDomain(t *testing.T) {
	_, err := (&Engine{}).E2EHasIdentity("unknown", "synthetic")
	if err == nil || !strings.Contains(err.Error(), "unknown E2E domain") {
		t.Fatalf("err=%v", err)
	}
}
