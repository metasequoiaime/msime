package svc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypingStatisticsEnabledReadsTheRustDocumentShape(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, typingStatisticsEnabledFileName)
	for _, test := range []struct {
		name string
		doc  string
		want string
	}{
		{name: "missing", want: `{"ok":true,"value":0}`},
		{name: "default", doc: `{}`, want: `{"ok":true,"value":0}`},
		{name: "enabled", doc: `{"enabled":true,"total":1,"days":{"2026-11-19":1}}`, want: `{"ok":true,"value":1}`},
		{name: "disabled", doc: `{"enabled":false,"total":1}`, want: `{"ok":true,"value":0}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.doc == "" {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte(test.doc), 0o600); err != nil {
				t.Fatal(err)
			}
			got := string(typingStatisticsEnabled(&Request{Method: "typing_statistics_enabled", Params: []byte(`"` + directory + `"`)}))
			if got != test.want {
				t.Fatalf("response = %s, want %s", got, test.want)
			}
		})
	}
}

func TestTypingStatisticsEnabledRejectsInvalidStorage(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, typingStatisticsEnabledFileName)
	for _, document := range []string{"null", `[]`, `{"enabled":"yes"}`, `{"enabled":true}` + strings.Repeat(" ", typingStatisticsEnabledDocumentLimit)} {
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		got := string(typingStatisticsEnabled(&Request{Method: "typing_statistics_enabled", Params: []byte(`"` + directory + `"`)}))
		if got != `{"error":"invalid","ok":false}` {
			t.Errorf("document %q response = %s", document[:min(len(document), 32)], got)
		}
	}
	for _, directory := range []string{"relative", strings.Repeat("/", typingStatisticsEnabledDirectoryLimit+1)} {
		got := string(typingStatisticsEnabled(&Request{Method: "typing_statistics_enabled", Params: []byte(`"` + directory + `"`)}))
		if got != `{"error":"invalid","ok":false}` {
			t.Errorf("directory %q response = %s", directory[:min(len(directory), 32)], got)
		}
	}
}

func TestTypingStatisticsEnabledRejectsMalformedParams(t *testing.T) {
	for _, params := range []string{`null`, `{}`, `1`, `"unterminated`} {
		got := string(typingStatisticsEnabled(&Request{Method: "typing_statistics_enabled", Params: []byte(params)}))
		if !strings.Contains(got, `"error":"dispatch_invalid_params"`) {
			t.Errorf("params %s response = %s", params, got)
		}
	}
}
