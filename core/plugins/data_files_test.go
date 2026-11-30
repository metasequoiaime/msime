package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestDataPackagesUseSameSummaryForDirectoryAndZIP(t *testing.T) {
	for _, tc := range []struct {
		kind, content string
		files         map[string][]byte
	}{
		{"helpcode", "[helpcode]\ntable=\"table.txt\"", map[string][]byte{"table.txt": []byte("\xef\xbb\xbf# 合成码表\r\n甲=a\r\n𠀀=bc\r\n")}},
		{"wordbook", "[wordbook]\nfile=\"words.tsv\"", map[string][]byte{"words.tsv": []byte("\xef\xbb\xbf# 合成词表\r\nalpha\ta\r\nbeta\t/b/\tb\r\n")}},
		{"symbol_set", "[[groups]]\ntab=\"symbols\"\ntitle=\"合成\"\nitems=[\"😀\"]", nil},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			files := map[string][]byte{"plugin.toml": []byte(manifest(tc.kind, tc.content))}
			for name, data := range tc.files {
				files[name] = data
			}
			directory := packageFolder(t, files)
			folder, err := ReadSource(directory)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(files))
			for name := range files {
				names = append(names, name)
			}
			sort.Strings(names)
			paths := make([]string, len(names))
			contents := make([][]byte, len(names))
			for i, name := range names {
				paths[i] = "wrapper/" + name
				contents[i] = files[name]
			}
			archive, err := ReadSource(zipSource(t, paths, contents))
			if err != nil || !reflect.DeepEqual(archive.Summary, folder.Summary) {
				t.Fatalf("source mismatch: %#v %#v %v", archive, folder, err)
			}
			switch Kind(tc.kind) {
			case Helpcode:
				preview := folder.Summary["preview"].([]HelpcodeEntry)
				if folder.Summary["entries"] != 2 || len(preview) != 2 || preview[1].Character != "𠀀" || preview[1].Code != "bc" {
					t.Fatalf("helpcode summary: %#v", folder.Summary)
				}
			case Wordbook:
				if folder.Summary["word_count"] != 2 || len(folder.WordbookEntries) != 2 || folder.WordbookEntries[1].Phonetic != "/b/" {
					t.Fatalf("wordbook summary: %#v", folder.Summary)
				}
			case SymbolSet:
				groups := folder.Summary["groups"].([]SymbolGroup)
				if len(groups) != 1 || groups[0].Keywords != "" {
					t.Fatalf("symbol groups: %#v", groups)
				}
			}
		})
	}
}

func TestDataPackagePreviewBoundsAndEntryLimits(t *testing.T) {
	var table strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&table, "%c=a\n", rune('甲'+i))
	}
	pack, err := ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("helpcode", "[helpcode]\ntable=\"table.txt\"")), "table.txt": []byte(table.String())}))
	if err != nil || pack.Summary["entries"] != 10 || len(pack.Summary["preview"].([]HelpcodeEntry)) != 8 {
		t.Fatalf("helpcode preview: %#v %v", pack, err)
	}
	var words strings.Builder
	for i := 0; i < 20_001; i++ {
		fmt.Fprintf(&words, "word%d\t合成\n", i)
	}
	_, err = ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("wordbook", "[wordbook]\nfile=\"words.tsv\"")), "words.tsv": []byte(words.String())}))
	assertFailure(t, err, "plugin_invalid", "words.tsv 的单词数超过 20000")
}

func TestReadDirectoryRetainsReservedPackageIdentityWithoutAllowingImport(t *testing.T) {
	data := strings.Replace(manifest("phrase_table", "phrases=[{key=\"a\",text=\"合成\"}]"), `id = "synthetic"`, `id = "latex-symbols"`, 1)
	directory := packageFolder(t, map[string][]byte{"plugin.toml": []byte(data)})
	_, err := ReadSource(directory)
	assertFailure(t, err, "plugin_reserved", "")
	pack, err := ReadDirectory(directory)
	if err != nil || pack.ID != "latex-symbols" {
		t.Fatalf("installed official identity: %#v %v", pack, err)
	}
}

func TestDataFileLimitsAreCheckedBeforeContents(t *testing.T) {
	for _, tc := range []struct {
		kind, field, file string
		limit             int
	}{{"helpcode", "table", "table.txt", MaxHelpcodeBytes}, {"wordbook", "file", "words.tsv", MaxWordbookBytes}} {
		source := packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest(tc.kind, fmt.Sprintf("[%s]\n%s=%q", tc.kind, tc.field, tc.file))), tc.file: nil})
		if err := os.Truncate(filepath.Join(source, tc.file), int64(tc.limit+1)); err != nil {
			t.Fatal(err)
		}
		_, err := ReadSource(source)
		assertFailure(t, err, "plugin_invalid", tc.file+" 为空或太大")
	}
}
