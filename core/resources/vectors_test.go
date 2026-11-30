package resources_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime"
	"msime/core/base/sjson"
	"msime/core/resources"
)

// resourcesVectorsDir holds the Rust bytes crates/client-core/tests/serde_bytes_vectors.rs:588-610 writes for every resource-set case.
const resourcesVectorsDir = "../../shared/contracts/serde-bytes"

// resourcesVectorCase is the part of an encode case of cases.json the resource sets use; the manifest is test input, read with encoding/json because nothing here is written or digested.
type resourcesVectorCase struct {
	Name          string          `json:"name"`
	Compact       string          `json:"compact"`
	Pretty        string          `json:"pretty"`
	CompactSHA256 string          `json:"compact_sha256"`
	RawInput      json.RawMessage `json:"input"`
	Input         struct {
		Lock    string   `json:"lock"`
		Without []string `json:"without"`
	} `json:"-"`
}

func resourcesVectorCases(t *testing.T) []resourcesVectorCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(resourcesVectorsDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Encode []resourcesVectorCase `json:"encode"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	var cases []resourcesVectorCase
	for _, c := range manifest.Encode {
		if strings.HasPrefix(c.Name, "resource-set-") {
			if err := json.Unmarshal(c.RawInput, &c.Input); err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			cases = append(cases, c)
		}
	}
	return cases
}

// Every resource-set vector: the lock embedded in package msime, minus the case's on-demand files, encodes to the Rust bytes, and Generation is their SHA-256.
func TestResourceSetGenerationMatchesTheRustVectors(t *testing.T) {
	cases := resourcesVectorCases(t)
	if len(cases) != 9 {
		t.Fatalf("%d resource-set vectors, want 9 (six locks and three desktop subsets)", len(cases))
	}
	locks := map[string]bool{}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := fs.ReadFile(msime.ResourceLocks, c.Input.Lock)
			if err != nil {
				t.Fatal(err)
			}
			lock, err := resources.DecodeResourceSet(data)
			if err != nil {
				t.Fatal(err)
			}
			locks[c.Input.Lock] = true
			set := lock.Without(c.Input.Without)
			compact, err := sjson.Marshal(set)
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(resourcesVectorsDir, c.Compact))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(compact, want) {
				t.Fatalf("compact bytes differ from %s:\n go   %s\n rust %s", c.Compact, compact, want)
			}
			pretty, err := sjson.MarshalPretty(set)
			if err != nil {
				t.Fatal(err)
			}
			wantPretty, err := os.ReadFile(filepath.Join(resourcesVectorsDir, c.Pretty))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(pretty, wantPretty) {
				t.Fatalf("pretty bytes differ from %s", c.Pretty)
			}
			generation, err := set.Generation()
			if err != nil {
				t.Fatal(err)
			}
			if generation != c.CompactSHA256 {
				t.Fatalf("generation %s, want %s", generation, c.CompactSHA256)
			}
			// The desktop subsets are what AsShippedInGroups gives for a directory without those groups.
			if c.Input.Lock == "resources/desktop-dictionary.lock.json" && len(c.Input.Without) != 0 {
				directory := t.TempDir()
				for _, artifact := range lock.Artifacts {
					if !slices.Contains(c.Input.Without, artifact.Name) {
						resourcesWrite(t, filepath.Join(directory, artifact.Name), nil)
					}
				}
				shipped := lock.AsShippedInGroups(directory, resources.OnDemandArtifacts("macos"))
				if got, _ := shipped.Generation(); got != c.CompactSHA256 {
					t.Fatalf("shipped generation %s, want %s", got, c.CompactSHA256)
				}
			}
		})
	}
	for _, lock := range []string{
		"resources/desktop-dictionary.lock.json",
		"resources/editions/pinyin.lock.json",
		"resources/editions/wubi.lock.json",
		"resources/editions/japanese.lock.json",
		"resources/editions/vietnamese.lock.json",
		"resources/editions/tibetan.lock.json",
	} {
		if !locks[lock] {
			t.Errorf("no vector covers %s", lock)
		}
	}
}
