package phrases

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"uuid"

	"msime/core/base/sjson"
)

func TestStoreOperationsAndRustJSONShape(t *testing.T) {
	store := Open(t.TempDir())
	document, err := store.Add("第一条\n第二行", "用途说明")
	if err != nil {
		t.Fatal(err)
	}
	id := document.Phrases[0].ID
	document, err = store.Replace(id, "改写后的正文", nil)
	if err != nil || document.Phrases[0].Note != "用途说明" {
		t.Fatalf("replace = %#v, %v", document, err)
	}
	category, err := store.AddCategory("工作")
	if err != nil {
		t.Fatal(err)
	}
	categoryID := category.Categories[0].ID
	if _, err := store.Categorize(id, &categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetExpandedCategory(""); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil || loaded.ExpandedCategory != "" || loaded.Phrases[0].Category == nil {
		t.Fatalf("load = %#v, %v", loaded, err)
	}
	raw, err := sjson.Marshal(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"note":""`) || !strings.Contains(string(raw), `"pack":null`) {
		t.Fatalf("unexpected JSON %s", raw)
	}
	if _, err := store.Move(id, 1); err == nil {
		t.Fatal("move past end unexpectedly succeeded")
	}
	if _, err := store.Remove(id); err != nil {
		t.Fatal(err)
	}
}

func TestStoreLegacyMissingExpandedDefaultsToAllAndExplicitEmptySurvives(t *testing.T) {
	directory := t.TempDir()
	store := Open(directory)
	if err := os.WriteFile(filepath.Join(directory, FileName), []byte(`{"phrases":[],"packs":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	document, err := store.Load()
	if err != nil || document.ExpandedCategory != "all" {
		t.Fatalf("legacy load = %#v, %v", document, err)
	}
	if err := os.WriteFile(filepath.Join(directory, FileName), []byte(`{"phrases":[],"packs":[],"expanded_category":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	document, err = store.Load()
	if err != nil || document.ExpandedCategory != "" {
		t.Fatalf("explicit empty load = %#v, %v", document, err)
	}
}

func TestInstallPackNormalizesAndReplacesEntries(t *testing.T) {
	store := Open(t.TempDir())
	resource := Resource{ID: uuid.New(), Kind: "phrase", Name: "合成包", Author: "测试作者", Revision: 1, Content: ResourceContent{Phrases: []SharedPhrase{
		{Text: "短语\r\n换行"},
		{Text: "短语\r\n换行"},
		{Text: strings.Repeat("长", 1001)},
	}}}
	if !validResource(resource) {
		t.Fatal("resource unexpectedly invalid")
	}
	outcome, err := store.InstallPack(resource)
	if err != nil || outcome.Skipped != 2 || len(outcome.Phrases) != 1 || outcome.Phrases[0].Text != "短语\n换行" {
		t.Fatalf("install = %#v, %v", outcome, err)
	}
	resource.Revision = 2
	resource.Content.Phrases = []SharedPhrase{{Text: "更新"}}
	outcome, err = store.InstallPack(resource)
	if err != nil || len(outcome.Phrases) != 1 || outcome.Phrases[0].Text != "更新" || outcome.Packs[0].Revision != 2 {
		t.Fatalf("replace pack = %#v, %v", outcome, err)
	}
}

func TestCorruptFileIsReportedWithoutOverwriting(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, FileName)
	if err := os.WriteFile(path, []byte(`{"phrases":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := Open(directory)
	if _, err := store.Load(); err != ErrCorrupt {
		t.Fatalf("load error = %v", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != `{"phrases":[` {
		t.Fatalf("corrupt file changed: %q", data)
	}
}
