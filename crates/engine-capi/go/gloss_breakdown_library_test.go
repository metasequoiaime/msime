// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlossBreakdownUsesGoAlgorithmWithEngineOwnedGlosses(t *testing.T) {
	lib := testLibrary(t)
	root := t.TempDir()
	resources := filepath.Join(root, "generation")
	if err := os.MkdirAll(filepath.Join(root, "character-glosses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "word-glosses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatal(err)
	}
	makeGlossDatabase(t, filepath.Join(root, "character-glosses", "zh-en.db"), "我", "I")
	makeGlossDatabase(t, filepath.Join(root, "word-glosses", "zh-en.db"), "喜欢", "like; enjoy")
	makeGlossDatabase(t, filepath.Join(root, "word-glosses", "zh-en.db"), "你", "you")

	raw, err := lib.GlossBreakdown([]byte(`{"generation":9,"texts":["我喜欢你"]}`), resources)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"generation":9,"breakdowns":[{"text":"我喜欢你","breakdown":"我 I · 喜欢 like · 你 you"}]}` {
		t.Fatalf("breakdown = %s", raw)
	}
}

func makeGlossDatabase(t *testing.T, path, text, gloss string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		runPython(t, "-c", `import sqlite3,sys
connection = sqlite3.connect(sys.argv[1])
connection.execute("INSERT INTO zh_glosses VALUES(?,?,'synthetic')", (sys.argv[2],sys.argv[3]))
connection.commit()
connection.close()`, path, text, gloss)
		return
	}
	runPython(t, "-c", `import sqlite3,sys
connection = sqlite3.connect(sys.argv[1])
connection.executescript("PRAGMA user_version=1; CREATE TABLE meta(key TEXT PRIMARY KEY,value TEXT NOT NULL); INSERT INTO meta VALUES('target_language','en'); CREATE TABLE zh_glosses(chinese TEXT PRIMARY KEY,gloss TEXT NOT NULL,source TEXT NOT NULL);")
connection.execute("INSERT INTO zh_glosses VALUES(?,?, 'synthetic')", (sys.argv[2],sys.argv[3]))
connection.commit()
connection.close()`, path, text, gloss)
}
