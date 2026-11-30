// SPDX-License-Identifier: MPL-2.0

//go:build cgo && msime_engine_static && msime_engine_lib

package msimeengine

import (
	"os"
	"path/filepath"
	"testing"
)

// 此测试只链接重命名为 libmsime_engine.a 的 host archive；系统库参数从同次构建的 host dylib 导入，测试文件不加 cgo 声明。
func TestHostAPIStaticInputUsesTheLinkedExecutable(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !staticVariant {
		t.Fatal("host archive 验证需要静态 loader")
	}
	t.Setenv("MSIME_ENGINE_LIB", executable)
	f, document := inputFixture(t)
	if filepath.Clean(f.lib.Path()) != filepath.Clean(executable) {
		t.Fatalf("library path = %s, want executable %s", f.lib.Path(), executable)
	}
	session := openInput(t, f, document)
	inputType(t, session, "nihao")
	view := inputView(t, session)
	candidate, err := session.Candidate(view.Generation, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "你好" || candidate.Generation != view.Generation {
		t.Fatalf("candidate = %+v", candidate)
	}
	result, err := session.Select(view.Generation, candidate.Seat, InputSelect, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags&InputHasCommit == 0 || result.Commit != "你好" {
		t.Fatalf("commit = %+v", result)
	}
}
