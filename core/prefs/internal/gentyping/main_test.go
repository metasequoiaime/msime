package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
)

func typingTestDocument() map[string]any {
	return map[string]any{"version": uint64(1), "fields": []any{map[string]any{
		"key": "candidate_page_size", "type": "u8", "opaque": false,
		"default": map[string]any{"default": uint64(6)}, "engine_option": "first_page_rows", "surfaces": []string{"engine_options"}, "read_migrations": []string{},
	}}}
}

func typingTestBytes(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTypingGeneratorUsesRealDeclaration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.go")
	if err := os.WriteFile(path, []byte("package prefs\ntype Preferences struct { ActualSize uint8 `json:\"candidate_page_size\"` }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	declarations, err := typingDeclarations(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := typingTestDocument()
	raw := typingTestBytes(t, doc)
	generated, err := typingGenerate(raw, declarations)
	if err != nil {
		t.Fatal(err)
	}
	again, err := typingGenerate(raw, declarations)
	if err != nil || !bytes.Equal(generated, again) {
		t.Fatal("同一输入的生成字节不稳定")
	}
	file, err := parser.ParseFile(token.NewFileSet(), "typing_gen.go", generated, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, declaration := range file.Decls {
		getter, ok := declaration.(*ast.FuncDecl)
		if !ok || getter.Name.Name != "TypingActualSize" {
			continue
		}
		found = true
		if getter.Type.Results.List[0].Type.(*ast.Ident).Name != "uint8" {
			t.Fatal("getter 没有使用声明的 Go 类型")
		}
		returned := getter.Body.List[0].(*ast.ReturnStmt).Results[0].(*ast.SelectorExpr)
		if returned.Sel.Name != "ActualSize" {
			t.Fatal("getter 从 key 猜字段名，没有使用实际声明")
		}
	}
	if !found {
		t.Fatal("没有生成真实字段的 getter")
	}
	doc["fields"].([]any)[0].(map[string]any)["default"] = map[string]any{"default": uint64(7)}
	changed, err := typingGenerate(typingTestBytes(t, doc), declarations)
	if err != nil || bytes.Equal(changed, generated) {
		t.Fatal("默认值变更没有使生成物陈旧")
	}
}

func TestTypingGeneratorRejectsInvalidContract(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(map[string]any, map[string]any)
	}{
		{"version", func(d, f map[string]any) { d["version"] = 0 }},
		{"missing_field", func(d, f map[string]any) { f["key"] = "missing" }},
		{"wrong_type", func(d, f map[string]any) { f["type"] = "bool" }},
		{"opaque_type", func(d, f map[string]any) { f["opaque"] = true }},
		{"missing_migrations", func(d, f map[string]any) { delete(f, "read_migrations") }},
		{"missing_default", func(d, f map[string]any) { f["default"] = map[string]any{} }},
		{"unknown_member", func(d, f map[string]any) { f["typo"] = true }},
		{"duplicate_key", func(d, f map[string]any) { d["fields"] = []any{f, f} }},
		{"surface", func(d, f map[string]any) { f["surfaces"] = []string{"unknown"} }},
		{"engine_option", func(d, f map[string]any) { f["engine_option"] = []string{"same", "same"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := typingTestDocument()
			field := doc["fields"].([]any)[0].(map[string]any)
			c.change(doc, field)
			_, err := typingGenerate(typingTestBytes(t, doc), map[string]typingDeclaration{"candidate_page_size": {"ActualSize", "uint8"}})
			if err == nil {
				t.Fatal("接受了无效或不兼容的清单")
			}
		})
	}
}
