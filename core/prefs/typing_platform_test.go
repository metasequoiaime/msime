package prefs_test

import (
	"bytes"
	"context"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
)

// 五个平台的源码分支仿真只替换 runtime.GOOS，不把清单默认值写回 Go 工厂，也不冒充目标系统验收。
func TestTypingFieldsPlatformDefaults(t *testing.T) {
	root := typingTestRoot(t)
	for _, platform := range []string{"macos", "windows", "linux", "android", "ios"} {
		t.Run(platform, func(t *testing.T) {
			goos := platform
			if goos == "macos" {
				goos = "darwin"
			}
			temp := t.TempDir()
			replace := make(map[string]string)
			files, err := os.ReadDir(filepath.Join(root, "core", "prefs"))
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
					continue
				}
				path := filepath.Join(root, "core", "prefs", file.Name())
				original, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				changed, ok := typingTestPlatformSource(t, original, goos)
				if !ok {
					continue
				}
				overlay := filepath.Join(temp, file.Name())
				if err := os.WriteFile(overlay, changed, 0o600); err != nil {
					t.Fatal(err)
				}
				replace[path] = overlay
			}
			if len(replace) < 2 {
				t.Fatal("没有找到已有的 AI/混输平台分支")
			}
			mapping, err := sjson.Marshal(map[string]any{"Replace": replace})
			if err != nil {
				t.Fatal(err)
			}
			overlay := filepath.Join(temp, "overlay.json")
			if err := os.WriteFile(overlay, mapping, 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "go", "test", "-p", "1", "-parallel", "1", "-race", "-count", "1", "-overlay", overlay, "-run", "^TestTypingFieldsDefaults$", "-v", "./core/prefs/")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "MSIME_TYPING_TEST_PLATFORM="+platform, "GOMAXPROCS=2")
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s 源码默认分支不同: %v\n%s", platform, err, output)
			}
			t.Logf("platform=%s source_overlay_files=%d；子进程直接调用原 Go 默认工厂", platform, len(replace))
		})
	}
}

func typingTestPlatformSource(t *testing.T, source []byte, platform string) ([]byte, bool) {
	t.Helper()
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, "preferences.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var selections []*ast.SelectorExpr
	otherRuntimeUse := false
	ast.Inspect(file, func(node ast.Node) bool {
		selection, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name, ok := selection.X.(*ast.Ident)
		if !ok || name.Name != "runtime" {
			return true
		}
		if selection.Sel.Name == "GOOS" {
			selections = append(selections, selection)
		} else {
			otherRuntimeUse = true
		}
		return true
	})
	if len(selections) == 0 {
		return nil, false
	}
	for i := len(selections) - 1; i >= 0; i-- {
		start, end := positions.Position(selections[i].Pos()).Offset, positions.Position(selections[i].End()).Offset
		source = append(append(append([]byte(nil), source[:start]...), strconv.Quote(platform)...), source[end:]...)
	}
	rewrittenPositions := token.NewFileSet()
	file, err = parser.ParseFile(rewrittenPositions, "preferences.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	if !otherRuntimeUse {
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.IMPORT {
				continue
			}
			kept := group.Specs[:0]
			for _, spec := range group.Specs {
				if spec.(*ast.ImportSpec).Path.Value != `"runtime"` {
					kept = append(kept, spec)
				}
			}
			group.Specs = kept
		}
	}
	var output bytes.Buffer
	if err := format.Node(&output, rewrittenPositions, file); err != nil {
		t.Fatal(err)
	}
	return output.Bytes(), true
}
