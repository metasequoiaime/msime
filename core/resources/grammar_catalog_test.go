package resources

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func grammarCatalogTestFixture(t *testing.T) GrammarCatalog {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "grammar-models.catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseGrammarCatalog(data)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestGrammarCatalogValidatesPinnedModelsAndSelectsHighestChannel(t *testing.T) {
	catalog := grammarCatalogTestFixture(t)
	if len(catalog.models) != 3 {
		t.Fatalf("models = %d, want 3", len(catalog.models))
	}
	if got := selectGrammarModels(catalog, "stable"); len(got) != 3 {
		t.Fatalf("stable models = %d, want 3", len(got))
	}
	if got := selectGrammarModels(catalog, "beta"); len(got) != 3 {
		t.Fatalf("beta models = %d, want 3", len(got))
	}
	beta := catalog.models[0]
	beta.channel = "beta"
	beta.sourceCommit = strings.Repeat("b", 40)
	catalog.models = append(catalog.models, beta)
	if err := validateGrammarCatalog(catalog); err != nil {
		t.Fatal(err)
	}
	selected := selectGrammarModels(catalog, "beta")
	if selected[0].sourceCommit != strings.Repeat("b", 40) {
		t.Fatalf("selected channel = %q, want beta revision", selected[0].sourceCommit)
	}
}

func TestGrammarCatalogRejectsUntrustedURLAndDuplicateEntries(t *testing.T) {
	base := grammarCatalogTestFixture(t)
	for _, url := range []string{
		"https://example.invalid/model.gram",
		"https://github.com/lotem/rime-octagram-data/releases/download/20260712/wanxiang-lts-zh-hans.gram",
		"https://github.com/amzxyz/rime-wanxiang-data/releases/download/../evil/wanxiang-lts-zh-hans.gram",
		"https://github.com/amzxyz/rime-wanxiang-data/releases/download/LTS/other.gram",
	} {
		catalog := base
		catalog.models = slices.Clone(base.models)
		catalog.models[0].artifact.URL = url
		if validateGrammarCatalog(catalog) == nil {
			t.Fatalf("accepted URL %q", url)
		}
	}
	duplicate := base
	duplicate.models = append(slices.Clone(base.models), base.models[0])
	if validateGrammarCatalog(duplicate) == nil {
		t.Fatal("accepted duplicate model")
	}
}

func TestCheckGrammarUpdatesComparesInstalledManifestDigest(t *testing.T) {
	state := t.TempDir()
	packDir := filepath.Join(state, "resource-packs", "grammar-model-wanxiang")
	if err := os.MkdirAll(packDir, 0o700); err != nil {
		t.Fatal(err)
	}
	catalog := grammarCatalogTestFixture(t)
	manifest := struct {
		Pack      string `json:"pack"`
		Artifacts []struct {
			SHA256 string `json:"sha256"`
		} `json:"artifacts"`
	}{Pack: "grammar-model-wanxiang", Artifacts: []struct {
		SHA256 string `json:"sha256"`
	}{{SHA256: catalog.models[0].artifact.SHA256}}}
	data, err := sjson.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "msime-model.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	updates := CheckGrammarUpdates(state, "stable", catalog)
	if len(updates) != 2 || updates[0].Pack != "grammar-model-baguwen" || updates[1].Pack != "grammar-model-baguwen-compact" {
		t.Fatalf("updates = %+v", updates)
	}
}
