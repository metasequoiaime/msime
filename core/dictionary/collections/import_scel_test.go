package collections

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/dictionary/personal"
	"msime/core/dictionary/scel/sceltest"
)

func TestImportSCELWritesCollectionWithSCELSource(t *testing.T) {
	directory := t.TempDir()
	view, err := ImportSCEL(directory, nil, "细胞词库", "pinyin", sceltest.Build([]sceltest.Group{
		{Reading: []string{"ni", "hao"}, Words: []string{"你好", "妮好"}},
		{Reading: []string{"shi", "jie"}, Words: []string{"世界"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if view.Import == nil || view.Import.Imported != 3 || view.Import.Failed != 0 || len(view.Collections) != 1 {
		t.Fatalf("view = %#v", view)
	}
	if view.Collections[0].Source.Type != "import" || view.Collections[0].Source.Format != "scel" || view.Collections[0].EntryCount != 3 {
		t.Fatalf("collection = %#v", view.Collections[0])
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 3 {
		t.Fatalf("personal state = %#v, err=%v", state, err)
	}
}

func TestImportSCELIntoExistingCollectionAndKeepsColumnOrder(t *testing.T) {
	directory := t.TempDir()
	created, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	id := created.Collections[0].ID.String()
	view, err := ImportSCEL(directory, &id, "", "pinyin", sceltest.Build([]sceltest.Group{
		{Reading: []string{"ni", "hao"}, Words: []string{"你好"}},
	}))
	if err != nil || view.Import == nil || view.Import.Imported != 1 || view.Import.Swapped || view.Collections[0].EntryCount != 1 {
		t.Fatalf("into existing = %#v, err=%v", view, err)
	}
	if _, err := ImportSCEL(directory, &id, "", "pinyin", sceltest.Build([]sceltest.Group{
		{Reading: []string{"ni", "hao"}, Words: []string{"你好"}},
	})); err != nil {
		t.Fatalf("duplicate import error = %v", err)
	}
}

func TestImportSCELRejectsUnreadableRowsAndBadFiles(t *testing.T) {
	directory := t.TempDir()
	unreadable, err := ImportSCEL(directory, nil, "读不出读音", "pinyin", sceltest.Build([]sceltest.Group{
		{Reading: []string{"?", "jie"}, Words: []string{"越界"}},
	}))
	if err != ErrImportNoUsable {
		t.Fatalf("unreadable rows = %#v, err=%v", unreadable, err)
	}
	if _, err := ImportSCEL(directory, nil, "不是拼音", "wubi", sceltest.Build([]sceltest.Group{
		{Reading: []string{"ni"}, Words: []string{"你"}},
	})); err != ErrInvalid {
		t.Fatalf("kind error = %v", err)
	}
	if _, err := ImportSCEL(directory, nil, "空文件", "pinyin", sceltest.Empty()); err != ErrImportEmpty {
		t.Fatalf("empty error = %v", err)
	}
	unsupported := sceltest.Build(nil)
	unsupported[4] = 'X'
	if _, err := ImportSCEL(directory, nil, "旧版本", "pinyin", unsupported); err != ErrUnsupportedFormat {
		t.Fatalf("version error = %v", err)
	}
	malformed := sceltest.Build([]sceltest.Group{{Reading: []string{"ni"}, Words: []string{"你"}}})
	if _, err := ImportSCEL(directory, nil, "截断", "pinyin", malformed[:len(malformed)-3]); err != ErrImportMalformed {
		t.Fatalf("truncated error = %v", err)
	}
}

func TestImportMatchesFormatCaseSensitively(t *testing.T) {
	directory := t.TempDir()
	if _, err := Import(directory, nil, "大写格式", "pinyin", "TXT", "你好\tni'hao\n"); err != ErrUnsupportedFormat {
		t.Fatalf("uppercase format error = %v", err)
	}
}

func TestImportChecksIdAndNameBeforeTextAndTheDirectory(t *testing.T) {
	directory := t.TempDir()
	// 空 id 要按 Rust 的 `parse_id` 报无效，而不是当成「没有 id」新建集合。
	empty := ""
	if _, err := Import(directory, &empty, "词库", "pinyin", "standard", "你好\tni'hao\n"); err != ErrInvalid {
		t.Fatalf("empty id error = %v", err)
	}
	// 内建词库的保留 id 是 `builtin_locked`。
	builtin := "builtin:dictionary"
	if _, err := Import(directory, &builtin, "词库", "pinyin", "standard", "你好\tni'hao\n"); err != ErrBuiltinLocked {
		t.Fatalf("builtin id error = %v", err)
	}
	// id 与名称的问题先于文本，与 Rust `import_text` 的顺序一致。
	if _, err := Import(directory, nil, " ", "pinyin", "standard", ""); err != ErrInvalidName {
		t.Fatalf("name before empty text = %v", err)
	}
	// 名称无效时连集合目录都不该建出来。
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatalf("directory after invalid name = %v, err=%v", entries, err)
	}
}
