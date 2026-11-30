package vocabulary

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPluginWordbookReadsValidatedTSV(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "wordbook", "demo")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"wordbook\"\nid = \"demo\"\nname = \"合成词书\"\nversion = \"1.0.0\"\nlicense = \"MIT\"\n\n[wordbook]\nfile = \"words.tsv\"\n"
	if err := os.WriteFile(filepath.Join(directory, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "words.tsv"), []byte("\xef\xbb\xbf# 合成词表\r\nalpha\t释义\r\nbeta\t/beta/\t第二条\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	book, ok := LoadPluginWordbook(root, "pack-demo")
	if !ok {
		t.Fatal("plugin wordbook was rejected")
	}
	if book.ID != "pack-demo" || book.Name != "合成词书" || len(book.Entries) != 2 || book.Entries[1].Phonetic != "/beta/" {
		t.Fatalf("book = %#v", book)
	}
}

func TestLoadPluginWordbookRejectsDuplicateAndExtraFiles(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "wordbook", "demo")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"wordbook\"\nid = \"demo\"\nname = \"Demo\"\nversion = \"1.0.0\"\nlicense = \"MIT\"\n\n[wordbook]\nfile = \"words.tsv\"\n"
	if err := os.WriteFile(filepath.Join(directory, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "words.tsv"), []byte("alpha\ta\nalpha\tb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadPluginWordbook(root, "pack-demo"); ok {
		t.Fatal("duplicate word was accepted")
	}
	if err := os.WriteFile(filepath.Join(directory, "words.tsv"), []byte("alpha\ta\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadPluginWordbook(root, "pack-demo"); !ok {
		t.Fatal("valid wordbook was rejected before adding an extra file")
	}
	if err := os.WriteFile(filepath.Join(directory, "unexpected.bin"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadPluginWordbook(root, "pack-demo"); ok {
		t.Fatal("unlisted file was accepted")
	}
}
