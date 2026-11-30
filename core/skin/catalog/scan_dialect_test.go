package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type dialectFixture struct {
	Templates map[string]dialectManifest
	Cases     []dialectCase
}

type dialectManifest struct {
	ID       string
	Manifest string
	Files    []string
}

type dialectCase struct {
	dialectManifest
	Name     string
	Template string
	Reason   *string
	Base     *string
	Replace  [][2]string
	Prepend  string
	Append   string
	PadTo    int `json:"pad_to"`
}

func TestCatalogScanMatchesSharedDialect(t *testing.T) {
	file := filepath.Join("..", "..", "..", "crates", "client-services", "src", "skin", "catalog", "client_dialect.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var fixture dialectFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) < 150 {
		t.Fatalf("shared dialect has only %d cases", len(fixture.Cases))
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			manifest, ok := fixture.Templates[tc.Template]
			if tc.Template == "raw" {
				manifest = dialectManifest{ID: "sample", Manifest: tc.Manifest}
			} else if !ok {
				t.Fatalf("unknown template %q", tc.Template)
			}
			if tc.ID != "" {
				manifest.ID = tc.ID
			}
			body := strings.ReplaceAll(manifest.Manifest, "{id}", manifest.ID)
			for _, edit := range tc.Replace {
				if !strings.Contains(body, edit[0]) {
					t.Fatalf("fixture text missing %q", edit[0])
				}
				body = strings.Replace(body, edit[0], edit[1], 1)
			}
			body = tc.Prepend + body + tc.Append
			if tc.PadTo > 0 {
				body += "#" + strings.Repeat("x", tc.PadTo-len(body)-1)
			}
			if tc.Files != nil {
				manifest.Files = tc.Files
			}
			root := t.TempDir()
			skin := filepath.Join(root, manifest.ID)
			if err := os.MkdirAll(skin, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, file := range manifest.Files {
				asset := filepath.Join(skin, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(asset), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(asset, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(skin, "skin.toml"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			value, err := Load(root, manifest.ID)
			if tc.Reason != nil {
				if err == nil || err.Error() != *tc.Reason {
					t.Fatalf("err=%v, want %q", err, *tc.Reason)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.Base != nil && value.Base.ID() != *tc.Base {
				t.Fatalf("base=%s, want %s", value.Base, *tc.Base)
			}
		})
	}
}
