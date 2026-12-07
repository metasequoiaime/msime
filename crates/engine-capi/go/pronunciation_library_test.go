// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPronunciationUsesGoAlgorithmWithEngineOwnedTables(t *testing.T) {
	lib := testLibrary(t)
	root := t.TempDir()
	resources := filepath.Join(root, "generation")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatal(err)
	}
	makePhoneticDatabase(t, filepath.Join(root, "pronunciations", "en-phonetic.db"), "en", "love", "lʌv")
	makePhoneticDatabase(t, filepath.Join(root, "target-pronunciations", "fr-phonetic.db"), "fr", "chat", "/ʃa/")

	raw, err := lib.Pronunciation([]byte(`{"generation":7,"items":[{"text":"to love","language":"en"},{"text":"chat (noun)","language":"fr"},{"text":"missing","language":"en"}]}`), resources)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"generation":7,"pronunciations":[{"text":"to love","language":"en","pronunciation":"/lʌv/"},{"text":"chat (noun)","language":"fr","pronunciation":"/ʃa/"}]}` {
		t.Fatalf("pronunciation = %s", raw)
	}
}

func makePhoneticDatabase(t *testing.T, path, language, word, phonetic string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	table := language + "_phonetics"
	runPython(t, "-c", `import sqlite3,sys
connection = sqlite3.connect(sys.argv[1])
table = sys.argv[2]
language = sys.argv[3]
connection.executescript(f"PRAGMA user_version=1; CREATE TABLE meta(key TEXT PRIMARY KEY,value TEXT NOT NULL); INSERT INTO meta VALUES('kind', '{language}_phonetic'); CREATE TABLE {table}(word TEXT PRIMARY KEY,phonetic TEXT NOT NULL) WITHOUT ROWID;")
connection.execute(f"INSERT INTO {table} VALUES(?,?)", (sys.argv[4],sys.argv[5]))
connection.commit()
connection.close()`, path, table, language, word, phonetic)
}
