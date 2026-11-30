package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

// 存储错误对外沿用 serde_json 的响应；语法错误带原文位置，from_value 语义错误只带原因。
func TestPrefsStoreJSONErrorsMatchRust(t *testing.T) {
	for _, row := range []struct{ name, document, want string }{
		{"empty", "", "EOF while parsing a value at line 1 column 0"},
		{"object_eof", "{\n", "EOF while parsing an object at line 2 column 0"},
		{"literal", "not json\n", "expected ident at line 1 column 2"},
		{"missing", `{"format_version":1,"revision":0,"preferences":{}}`, "missing field `scheme`"},
		{"sequence", `[1,2,3]`, "invalid type: integer `3`, expected struct Preferences"},
		{"unknown", `{"format_version":1,"revision":0,"preferences":{},"future":1}`, "unknown field `future`, expected one of `format_version`, `revision`, `preferences`"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte(row.document), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := NewPreferencesStore(dir).Load()
			if want := "invalid preferences document: " + row.want; err == nil || err.Error() != want {
				t.Fatalf("got %v, want %s", err, want)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "preferences.json")); err != nil || string(got) != row.document {
				t.Fatalf("读取损坏文档改变了原文件：%q, %v", got, err)
			}
		})
	}
}
