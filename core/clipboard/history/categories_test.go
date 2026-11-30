package history

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Ports of the tests in crates/client-core/src/clipboard/categories.rs; the Unix-only one is in categories_unix_test.go.

func historyCategoryStore(directory string) *Store {
	return Open(filepath.Join(directory, "history.json"))
}

func historyCategory(t *testing.T) func(Category, error) Category {
	return func(category Category, err error) Category {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return category
	}
}

func historyCategories(t *testing.T, store *Store) []Category {
	t.Helper()
	categories, err := store.Categories()
	if err != nil {
		t.Fatal(err)
	}
	return categories
}

func historyCategoryOf(store *Store, index int) *string {
	return store.Entries()[index].CategoryID
}

// names_are_bounded_unique_and_unicode_aware
func TestClipboardHistoryCategoryNamesAreBoundedUniqueAndUnicodeAware(t *testing.T) {
	history := historyCategoryStore(t.TempDir())
	for _, name := range []string{"", "  ", "bad\nname", "十三个汉字十三个汉字十三个汉字", strings.Repeat("a", 1025)} {
		if _, err := history.AddCategory(name); err == nil {
			t.Fatalf("name %.20q was accepted", name)
		}
	}
	category := historyCategory(t)(history.AddCategory("  合成分类  "))
	if category.Name != "合成分类" {
		t.Fatalf("name %q", category.Name)
	}
	if _, err := history.AddCategory("合成分类"); err == nil {
		t.Fatal("a duplicate name was accepted")
	}
	historyCategory(t)(history.AddCategory(strings.Repeat("👩‍💻", 12)))
	if _, err := history.AddCategory(strings.Repeat("👩‍💻", 13)); err == nil {
		t.Fatal("13 grapheme clusters were accepted")
	}
	for index := range 3 {
		historyCategory(t)(history.AddCategory(fmt.Sprintf("分类%d", index)))
	}
	if _, err := history.AddCategory("第六个"); err == nil {
		t.Fatal("a sixth category was accepted")
	}
	if count := len(historyCategories(t, history)); count != 5 {
		t.Fatalf("%d categories", count)
	}
}

// migration_capture_edit_pin_and_undo_preserve_membership
func TestClipboardHistoryCategoryMigrationCaptureEditPinAndUndoPreserveMembership(t *testing.T) {
	history := historyCategoryStore(t.TempDir())
	historyWrite(t, history.path, []byte(`["synthetic legacy"]`))
	if err := history.Load(); err != nil {
		t.Fatal(err)
	}
	if historyCategoryOf(history, 0) != nil {
		t.Fatal("a legacy entry has a category")
	}
	category := historyCategory(t)(history.AddCategory("合成分类"))
	historyOK(t)(history.SetCategory("synthetic legacy", &category.ID))
	historyOK(t)(history.PushMobile("synthetic legacy"))
	historyOK(t)(history.SetPinned("synthetic legacy", true))
	historyOK(t)(history.PushMobile("synthetic duplicate"))
	historyOutcome(t)(history.Replace("synthetic legacy", "synthetic duplicate"))
	if len(history.Entries()) != 1 {
		t.Fatalf("%d entries", len(history.Entries()))
	}
	if id := historyCategoryOf(history, 0); id == nil || *id != category.ID {
		t.Fatal("the merged entry lost its category")
	}
	removed := historyRemoved(t)(history.RemoveMany([]string{"synthetic duplicate"}))
	if err := history.RestoreMany(removed); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(history.Entries(), removed) {
		t.Fatalf("restored %+v, want %+v", history.Entries(), removed)
	}
	if !historyOK(t)(history.RenameCategory(category.ID, "改名")) {
		t.Fatal("rename found nothing")
	}
	if err := history.Load(); err != nil {
		t.Fatal(err)
	}
	if id := historyCategoryOf(history, 0); id == nil || *id != category.ID {
		t.Fatal("rename dropped the membership")
	}
	historyOK(t)(history.RemoveCategory(category.ID))
	if err := history.Load(); err != nil {
		t.Fatal(err)
	}
	if historyCategoryOf(history, 0) != nil {
		t.Fatal("an entry kept a removed category")
	}
	if entry := history.Entries()[0]; entry.Text != "synthetic duplicate" || !entry.Pinned {
		t.Fatalf("entry %+v", entry)
	}
	next := historyCategory(t)(history.AddCategory("改名"))
	if next.ID == category.ID {
		t.Fatal("a new category reused the removed id")
	}
	historyRemoved(t)(history.RemoveMany([]string{"synthetic duplicate"}))
	if err := history.RestoreMany(removed); err != nil {
		t.Fatal(err)
	}
	if historyCategoryOf(history, 0) != nil {
		t.Fatal("undo revived a removed category")
	}
	if err := history.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := historyCategories(t, history); !reflect.DeepEqual(got, []Category{next}) {
		t.Fatalf("categories after clear %+v", got)
	}
}

// stale_writers_reload_membership_and_do_not_revive_deleted_categories
func TestClipboardHistoryCategoryStaleWritersReloadMembershipAndDoNotReviveDeletedCategories(t *testing.T) {
	directory := t.TempDir()
	first := historyCategoryStore(directory)
	second := historyCategoryStore(directory)
	historyOK(t)(first.PushMobile("synthetic a"))
	if err := second.Load(); err != nil {
		t.Fatal(err)
	}
	category := historyCategory(t)(first.AddCategory("合成"))
	historyOK(t)(first.SetCategory("synthetic a", &category.ID))
	historyOK(t)(second.PushMobile("synthetic b"))
	found := false
	for _, entry := range second.Entries() {
		if entry.CategoryID != nil && *entry.CategoryID == category.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("the stale writer dropped another writer's membership")
	}
	historyOK(t)(first.RemoveCategory(category.ID))
	historyOK(t)(second.SetPinned("synthetic a", true))
	for _, entry := range second.Entries() {
		if entry.CategoryID != nil {
			t.Fatalf("entry %q kept a removed category", entry.Text)
		}
	}
	if _, err := second.SetCategory("synthetic a", &category.ID); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("moving into a removed category = %v, want ErrInvalidInput", err)
	}
	if historyOK(t)(second.SetCategory("absent", nil)) {
		t.Fatal("moving an absent entry reported success")
	}
	if len(second.Entries()) != 2 {
		t.Fatalf("%d entries", len(second.Entries()))
	}
}

// concurrent_category_creators_enforce_global_capacity
func TestClipboardHistoryCategoryConcurrentCategoryCreatorsEnforceGlobalCapacity(t *testing.T) {
	directory := t.TempDir()
	var accepted sync.WaitGroup
	results := make(chan bool, 12)
	for index := range 12 {
		accepted.Go(func() {
			_, err := historyCategoryStore(directory).AddCategory(fmt.Sprintf("合成%d", index))
			results <- err == nil
		})
	}
	accepted.Wait()
	close(results)
	count := 0
	for ok := range results {
		if ok {
			count++
		}
	}
	if count != MaxCategories {
		t.Fatalf("%d categories accepted, want %d", count, MaxCategories)
	}
	if stored := len(historyCategories(t, historyCategoryStore(directory))); stored != MaxCategories {
		t.Fatalf("%d categories stored", stored)
	}
}

// malformed_catalog_is_not_overwritten
func TestClipboardHistoryCategoryMalformedCatalogIsNotOverwritten(t *testing.T) {
	history := historyCategoryStore(t.TempDir())
	historyWrite(t, history.categoriesPath(), []byte("not json"))
	if _, err := history.AddCategory("合成"); err == nil {
		t.Fatal("a category was added over a malformed catalog")
	}
	if got := string(historyRead(t, history.categoriesPath())); got != "not json" {
		t.Fatalf("catalog became %q", got)
	}
}
