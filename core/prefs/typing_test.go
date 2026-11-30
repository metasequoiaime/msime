package prefs_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

type typingTestDocument struct {
	Version uint32            `json:"version"`
	Fields  []typingTestField `json:"fields"`
}

type typingTestField struct {
	Key            string         `json:"key"`
	Type           string         `json:"type"`
	Opaque         bool           `json:"opaque"`
	EngineOption   jsontext.Value `json:"engine_option"`
	Surfaces       []string       `json:"surfaces"`
	ReadMigrations []string       `json:"read_migrations"`
	Default        struct {
		Default    jsontext.Value            `json:"default"`
		ByEdition  map[string]jsontext.Value `json:"by_edition"`
		ByPlatform map[string]jsontext.Value `json:"by_platform"`
	} `json:"default"`
}

func typingTestRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func typingTestContract(t *testing.T) typingTestDocument {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(typingTestRoot(t), "shared", "contracts", "preferences", "typing-fields.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != prefs.TypingFieldsSHA256 {
		t.Fatal("生成代码与完整字段清单摘要不同")
	}
	var doc typingTestDocument
	if err := sjson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != prefs.TypingFieldsVersion {
		t.Fatal("生成版本不同")
	}
	return doc
}

func typingTestJSON(t *testing.T, raw []byte) []byte {
	t.Helper()
	var value any
	if err := sjson.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	encoded, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func typingTestDefault(field typingTestField, editionID, platform string) jsontext.Value {
	value := field.Default.Default
	if overridden, ok := field.Default.ByEdition[editionID]; ok {
		value = overridden
	}
	if overridden, ok := field.Default.ByPlatform[platform]; ok {
		value = overridden
	}
	return value
}

func typingTestTypeName(kind reflect.Type) string {
	switch kind.Kind() {
	case reflect.Pointer:
		return "*" + typingTestTypeName(kind.Elem())
	case reflect.Slice:
		return "[]" + typingTestTypeName(kind.Elem())
	}
	if kind.PkgPath() == reflect.TypeFor[prefs.Preferences]().PkgPath() {
		return kind.Name()
	}
	return kind.String()
}

func typingTestChange(value reflect.Value) bool {
	if !value.CanSet() {
		return false
	}
	switch value.Kind() {
	case reflect.Bool:
		value.SetBool(!value.Bool())
	case reflect.String:
		value.SetString("typing-test")
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value.SetUint(1 - value.Uint()%2)
	case reflect.Pointer:
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		} else {
			value.SetZero()
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if typingTestChange(value.Field(i)) {
				return true
			}
		}
		return false
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), value.Len()+1, value.Len()+1))
	default:
		return false
	}
	return true
}

func TestTypingFieldsTypesAndAccessors(t *testing.T) {
	doc := typingTestContract(t)
	metadata := prefs.TypingFields()
	if len(doc.Fields) != len(metadata) {
		t.Fatal("字段数不同")
	}
	opaque := 0
	for i, field := range doc.Fields {
		t.Run(field.Key, func(t *testing.T) {
			meta := metadata[i]
			if meta.Key != field.Key || meta.RustType != field.Type || meta.Opaque != field.Opaque || !reflect.DeepEqual(meta.Surfaces, field.Surfaces) || !reflect.DeepEqual(meta.ReadMigrations, field.ReadMigrations) {
				t.Fatal("生成元数据与交付清单不同")
			}
			var options []string
			if string(field.EngineOption) != "null" {
				var option string
				if sjson.Unmarshal(field.EngineOption, &option) == nil {
					options = []string{option}
				} else if err := sjson.Unmarshal(field.EngineOption, &options); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(meta.EngineOptions, options) {
				t.Fatal("engine_option 的 null/单值/多值映射不同")
			}
			p := prefs.DefaultPreferences()
			value := reflect.ValueOf(&p).Elem().FieldByName(meta.GoField)
			declaration, ok := reflect.TypeFor[prefs.Preferences]().FieldByName(meta.GoField)
			if !ok || strings.Split(declaration.Tag.Get("json"), ",")[0] != field.Key || typingTestTypeName(declaration.Type) != meta.GoType {
				t.Fatal("字段不是同名顶层声明或 Go 类型不同")
			}
			typingTestChange(value)
			getter := reflect.ValueOf(p).MethodByName("Typing" + meta.GoField)
			if !getter.IsValid() || getter.Type().NumIn() != 0 {
				t.Fatal("没有无参数的 typed getter")
			}
			result := getter.Call(nil)
			if field.Opaque {
				opaque++
				if getter.Type().NumOut() != 2 || getter.Type().Out(0) != reflect.TypeFor[jsontext.Value]() || !result[1].IsNil() {
					t.Fatal("opaque getter 没有返回 raw JSON/error")
				}
				want, err := sjson.Marshal(value.Interface())
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(typingTestJSON(t, result[0].Interface().(jsontext.Value)), typingTestJSON(t, want)) {
					t.Error("opaque JSON 与原字段不同")
				}
			} else if getter.Type().NumOut() != 1 || getter.Type().Out(0) != declaration.Type || !reflect.DeepEqual(result[0].Interface(), value.Interface()) {
				t.Error("typed getter 改变了字段值或声明类型")
			}
		})
	}
	if opaque != 7 {
		t.Fatalf("opaque=%d，期望交付的 7 个", opaque)
	}
	metadata[0].Surfaces[0] = "changed"
	if prefs.TypingFields()[0].Surfaces[0] == "changed" {
		t.Error("元数据泄漏了可修改的生成表")
	}
}

func TestTypingFieldsDefaults(t *testing.T) {
	doc := typingTestContract(t)
	platform := os.Getenv("MSIME_TYPING_TEST_PLATFORM")
	if platform == "" {
		platform = runtime.GOOS
		if platform == "darwin" {
			platform = "macos"
		}
	}
	checked := 0
	for _, product := range edition.All() {
		t.Run(product.ID, func(t *testing.T) {
			projected, err := prefs.PreferencesForEdition(product).TypingProjection()
			if err != nil {
				t.Fatal(err)
			}
			if len(projected) != len(doc.Fields) {
				t.Fatal("投影字段数不同")
			}
			for _, field := range doc.Fields {
				want := typingTestDefault(field, product.ID, platform)
				if !bytes.Equal(typingTestJSON(t, projected[field.Key]), typingTestJSON(t, want)) {
					t.Errorf("%s/%s 默认不同: Go=%s contract=%s", platform, field.Key, projected[field.Key], want)
				}
				checked++
			}
		})
	}
	// full 的出厂值也必须直接来自 DefaultPreferences，而非由清单反灌。
	a, err := prefs.DefaultPreferences().TypingProjection()
	if err != nil {
		t.Fatal(err)
	}
	b, err := prefs.PreferencesForEdition(edition.Full()).TypingProjection()
	if err != nil {
		t.Fatal(err)
	}
	x, _ := sjson.Marshal(a)
	y, _ := sjson.Marshal(b)
	if !bytes.Equal(x, y) {
		t.Error("full 与 DefaultPreferences 不一致")
	}
	t.Logf("platform=%s editions=%d fields=%d defaults_checked=%d", platform, len(edition.All()), len(doc.Fields), checked)
}
