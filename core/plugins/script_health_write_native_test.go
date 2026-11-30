//go:build bridge

package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/base/pathtrust"
)

func TestScriptHealthPublicationMatchesRustFileTransactions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("权限矩阵在 Unix 上执行")
	}
	binary := os.Getenv("MSIME_SCRIPT_STORAGE_ORACLE")
	if binary == "" {
		t.Fatal("MSIME_SCRIPT_STORAGE_ORACLE must name the built Rust oracle")
	}
	var requests []map[string]any
	var actual []bool
	var pairs [][2]string
	var names []string
	for _, variant := range []string{"fresh", "old", "readonly file", "final link", "hardlink", "directory", "readonly root", "search root", "missing root", "root file", "root link", "linked parent", "missing parent"} {
		for _, records := range [][]map[string]string{
			{},
			{{"id": "synthetic", "hash": "a", "disabled": "init"}},
			{{"id": "z", "hash": "2", "disabled": "slow"}, {"id": "a<&\u2028", "hash": "2", "disabled": "failed"}, {"id": "a<&\u2028", "hash": "1", "disabled": "invalid"}},
		} {
			var roots [2]string
			for side := range 2 {
				base := t.TempDir()
				root := filepath.Join(base, "user")
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(root, ScriptHealthFile)
				write := func(path string) {
					t.Helper()
					if err := os.WriteFile(path, []byte("synthetic-old"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				link := func(target, path string) {
					t.Helper()
					if err := os.Symlink(target, path); err != nil {
						t.Fatal(err)
					}
				}
				switch variant {
				case "old":
					write(path)
				case "readonly file":
					write(path)
					if err := os.Chmod(path, 0400); err != nil {
						t.Fatal(err)
					}
				case "final link":
					write(filepath.Join(base, "outside"))
					link(filepath.Join(base, "outside"), path)
				case "hardlink":
					write(filepath.Join(base, "outside"))
					if err := os.Link(filepath.Join(base, "outside"), path); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				case "readonly root", "search root":
					write(path)
					permissionsRoot := root
					t.Cleanup(func() { _ = os.Chmod(permissionsRoot, 0700) })
					mode := os.FileMode(0500)
					if variant == "search root" {
						mode = 0100
					}
					if err := os.Chmod(root, mode); err != nil {
						t.Fatal(err)
					}
				case "missing root":
					root = filepath.Join(base, "missing")
				case "root file":
					root = filepath.Join(base, "file")
					write(root)
				case "root link":
					link(root, filepath.Join(base, "link"))
					root = filepath.Join(base, "link")
				case "linked parent":
					link(root, filepath.Join(root, "link"))
					root += "/link/.."
				case "missing parent":
					root += "/missing/.."
				}
				roots[side] = root
			}
			raw, err := json.Marshal(records)
			if err != nil {
				t.Fatal(err)
			}
			actual = append(actual, PublishScriptHealth(roots[0], raw) == nil)
			requests = append(requests, map[string]any{"user_data": roots[1], "records": records})
			pairs = append(pairs, roots)
			names = append(names, fmt.Sprintf("%s/%d records", variant, len(records)))
		}
	}
	input, output := filepath.Join(t.TempDir(), "requests.json"), filepath.Join(t.TempDir(), "responses.json")
	raw, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "--ignored", "--exact", "compare_health_write", "--nocapture")
	command.Env = append(os.Environ(), "MSIME_SCRIPT_HEALTH_REQUESTS="+input, "MSIME_SCRIPT_HEALTH_RESPONSES="+output)
	if log, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Rust health writer: %v %s", err, log)
	}
	raw, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var expected []bool
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(actual) {
		t.Fatal("oracle result count changed")
	}
	for i, pair := range pairs {
		if actual[i] != expected[i] {
			t.Errorf("%s: Go saved=%v Rust=%v", names[i], actual[i], expected[i])
		}
		for _, name := range []string{ScriptHealthFile, "../outside"} {
			paths := [2]string{pathtrust.Join(pair[0], name), pathtrust.Join(pair[1], name)}
			a, aerr := os.ReadFile(paths[0])
			b, berr := os.ReadFile(paths[1])
			if (aerr == nil) != (berr == nil) || !bytes.Equal(a, b) {
				t.Errorf("%s %s: bytes differ", names[i], name)
			}
			ainfo, aerr := os.Lstat(paths[0])
			binfo, berr := os.Lstat(paths[1])
			if (aerr == nil) != (berr == nil) || aerr == nil && ainfo.Mode() != binfo.Mode() {
				t.Errorf("%s %s: file mode differs", names[i], name)
			}
		}
	}
	t.Logf("%d 个健康文件事务与 Rust 对照", len(actual))
}
