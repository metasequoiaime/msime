// gentyping 从交付的打字字段清单和 Preferences 的真实 Go 声明生成只读访问器。
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
)

type typingDocument struct {
	_       sjson.DenyUnknownFields
	Version uint32        `json:"version"`
	Fields  []typingEntry `json:"fields"`
}

type typingEntry struct {
	_              sjson.DenyUnknownFields
	Key            string         `json:"key"`
	Type           string         `json:"type"`
	Opaque         *bool          `json:"opaque"`
	Default        typingDefault  `json:"default"`
	EngineOption   jsontext.Value `json:"engine_option"`
	Surfaces       []string       `json:"surfaces"`
	ReadMigrations *[]string      `json:"read_migrations"`
	options        []string
	goField        typingDeclaration
}

type typingDefault struct {
	_          sjson.DenyUnknownFields
	Default    jsontext.Value            `json:"default"`
	ByEdition  map[string]jsontext.Value `json:"by_edition"`
	ByPlatform map[string]jsontext.Value `json:"by_platform"`
}

type typingDeclaration struct{ name, kind string }

var typingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func main() {
	in := flag.String("in", "shared/contracts/preferences/typing-fields.json", "输入清单")
	out := flag.String("o", "core/prefs/typing_gen.go", "生成的 Go 文件")
	flag.Parse()
	if err := typingRun(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gentyping:", err)
		os.Exit(1)
	}
}

func typingRun(in, out string) error {
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	root, err := typingRoot()
	if err != nil {
		return err
	}
	declarations, err := typingDeclarations(filepath.Join(root, "core", "prefs", "preferences.go"))
	if err != nil {
		return err
	}
	generated, err := typingGenerate(data, declarations)
	if err != nil {
		return err
	}
	return os.WriteFile(out, generated, 0o644)
}

func typingRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "core", "prefs", "preferences.go")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("当前目录不在包含 core/prefs/preferences.go 的仓库中")
		}
		dir = parent
	}
}

func typingDeclarations(path string) (map[string]typingDeclaration, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	declarations := make(map[string]typingDeclaration)
	for _, declaration := range f.Decls {
		g, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range g.Specs {
			t, ok := spec.(*ast.TypeSpec)
			if !ok || t.Name.Name != "Preferences" {
				continue
			}
			body, ok := t.Type.(*ast.StructType)
			if !ok {
				return nil, errors.New("Preferences 不再是 struct")
			}
			for _, field := range body.Fields.List {
				if field.Tag == nil || len(field.Names) != 1 {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					return nil, err
				}
				key, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				var kind bytes.Buffer
				if err := format.Node(&kind, token.NewFileSet(), field.Type); err != nil {
					return nil, err
				}
				declarations[key] = typingDeclaration{field.Names[0].Name, kind.String()}
			}
			return declarations, nil
		}
	}
	return nil, errors.New("没有找到 Preferences 声明")
}

func typingGoType(kind string) (string, error) {
	primitives := map[string]string{"bool": "bool", "u8": "uint8", "u16": "uint16", "u32": "uint32", "u64": "uint64", "usize": "uint", "i8": "int8", "i16": "int16", "i32": "int32", "i64": "int64", "f32": "float32", "f64": "float64", "String": "string"}
	if p, ok := primitives[kind]; ok {
		return p, nil
	}
	prefix := ""
	for wrapper, goPrefix := range map[string]string{"Option<": "*", "Vec<": "[]"} {
		if strings.HasPrefix(kind, wrapper) && strings.HasSuffix(kind, ">") {
			prefix, kind = goPrefix, strings.TrimSuffix(strings.TrimPrefix(kind, wrapper), ">")
			break
		}
	}
	if !strings.HasPrefix(kind, "msime_engine_runtime::") {
		return "", fmt.Errorf("不支持的 Rust 类型 %q", kind)
	}
	parts := strings.Split(kind, "::")
	for _, part := range parts {
		if !token.IsIdentifier(part) {
			return "", fmt.Errorf("无效的 Rust 类型路径 %q", kind)
		}
	}
	return prefix + parts[len(parts)-1], nil
}

func typingStrings(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = strconv.Quote(value)
	}
	return "[]string{" + strings.Join(quoted, ",") + "}"
}

func typingUnique(values []string, valid func(string) bool) bool {
	seen := make(map[string]bool)
	for _, value := range values {
		if seen[value] || !valid(value) {
			return false
		}
		seen[value] = true
	}
	return true
}

func typingGenerate(data []byte, declarations map[string]typingDeclaration) ([]byte, error) {
	var doc typingDocument
	if err := sjson.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Version == 0 || len(doc.Fields) == 0 {
		return nil, errors.New("version 必须为正，fields 必须非空")
	}
	seen := make(map[string]bool)
	for i := range doc.Fields {
		f := &doc.Fields[i]
		if seen[f.Key] || !typingKeyPattern.MatchString(f.Key) || f.Opaque == nil || len(f.Default.Default) == 0 || len(f.EngineOption) == 0 || f.ReadMigrations == nil {
			return nil, fmt.Errorf("%q: 重复字段、无效键或缺少必需成员", f.Key)
		}
		seen[f.Key] = true
		declaration, ok := declarations[f.Key]
		if !ok {
			return nil, fmt.Errorf("%s: Preferences 中没有该顶层字段", f.Key)
		}
		f.goField = declaration
		if *f.Opaque != (f.Type == "serde_json::Value") {
			return nil, fmt.Errorf("%s: opaque 必须与 serde_json::Value 一致", f.Key)
		}
		if !*f.Opaque {
			want, err := typingGoType(f.Type)
			if err != nil || want != declaration.kind {
				return nil, fmt.Errorf("%s: Rust 类型 %s 与 Go 声明 %s 不兼容: %v", f.Key, f.Type, declaration.kind, err)
			}
		}
		if len(f.Surfaces) == 0 || !typingUnique(f.Surfaces, func(s string) bool {
			switch s {
			case "engine_options", "session", "punctuation", "online", "translation", "commit", "response", "spool":
				return true
			}
			return false
		}) || !typingUnique(*f.ReadMigrations, typingKeyPattern.MatchString) {
			return nil, fmt.Errorf("%s: 无效的 surfaces 或 read_migrations", f.Key)
		}
		if string(bytes.TrimSpace(f.EngineOption)) != "null" {
			var option string
			if err := sjson.Unmarshal(f.EngineOption, &option); err == nil {
				f.options = []string{option}
			} else if err := sjson.Unmarshal(f.EngineOption, &f.options); err != nil || len(f.options) < 2 {
				return nil, fmt.Errorf("%s: engine_option 必须是 null、字符串或至少两个字符串", f.Key)
			}
			if !typingUnique(f.options, typingKeyPattern.MatchString) {
				return nil, fmt.Errorf("%s: engine_option 含无效或重复键", f.Key)
			}
		}
	}
	var output bytes.Buffer
	fmt.Fprintln(&output, "// Code generated by core/prefs/internal/gentyping; DO NOT EDIT.")
	fmt.Fprintln(&output, "\npackage prefs\n\nimport \"github.com/go-json-experiment/json/jsontext\"")
	fmt.Fprintf(&output, "\n// TypingFieldsVersion 是交付字段清单的版本。\nconst TypingFieldsVersion = %d\n", doc.Version)
	fmt.Fprintf(&output, "\n// TypingFieldsSHA256 标识生成时完整清单的字节，包含默认值和迁移元数据。\nconst TypingFieldsSHA256 = %q\n", fmt.Sprintf("%x", sha256.Sum256(data)))
	for _, f := range doc.Fields {
		name := "Typing" + f.goField.name
		if *f.Opaque {
			fmt.Fprintf(&output, "\n// %s 只返回 %s 的 JSON，不解释其内部结构。\nfunc (p Preferences) %s() (jsontext.Value, error) { return typingJSON(p.%s) }\n", name, f.Key, name, f.goField.name)
		} else {
			fmt.Fprintf(&output, "\n// %s 读取 %s，保留 Preferences 声明的类型。\nfunc (p Preferences) %s() %s { return p.%s }\n", name, f.Key, name, f.goField.kind, f.goField.name)
		}
	}
	fmt.Fprintln(&output, "\nvar typingAccessors = []typingAccessor{")
	for _, f := range doc.Fields {
		fmt.Fprintf(&output, "{field: TypingField{Key:%q, RustType:%q, GoField:%q, GoType:%q, Opaque:%t, EngineOptions:%s, Surfaces:%s, ReadMigrations:%s}, read: func(p Preferences) (jsontext.Value,error) {", f.Key, f.Type, f.goField.name, f.goField.kind, *f.Opaque, typingStrings(f.options), typingStrings(f.Surfaces), typingStrings(*f.ReadMigrations))
		if *f.Opaque {
			fmt.Fprintf(&output, "return p.Typing%s()", f.goField.name)
		} else {
			fmt.Fprintf(&output, "return typingJSON(p.Typing%s())", f.goField.name)
		}
		fmt.Fprintln(&output, "}},")
	}
	fmt.Fprintln(&output, "}")
	return format.Source(output.Bytes())
}
