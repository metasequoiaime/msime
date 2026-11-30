//go:build bridge

package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

type storageOracleRequest struct {
	Root  string `json:"root"`
	ID    string `json:"id"`
	Epoch uint64 `json:"epoch"`
	Data  []int  `json:"data"`
}

type storageOracleResponse struct {
	Status      string `json:"status"`
	Before      []int  `json:"before"`
	BeforeEpoch uint64 `json:"before_epoch"`
	After       []int  `json:"after"`
	AfterEpoch  uint64 `json:"after_epoch"`
}

func storageIntegers(data []byte) []int {
	result := make([]int, len(data))
	for i, value := range data {
		result[i] = int(value)
	}
	return result
}

func TestScriptStorageMatchesRust(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("权限、硬链接与符号链接矩阵在 Unix 上对照")
	}
	binary := os.Getenv("MSIME_SCRIPT_STORAGE_ORACLE")
	if binary == "" {
		t.Fatal("MSIME_SCRIPT_STORAGE_ORACLE must name the built script_storage_oracle Rust test binary")
	}
	type fileState struct {
		Type fs.FileMode
		Mode fs.FileMode
		Data string
	}
	snapshot := func(root string) map[string]fileState {
		result := map[string]fileState{}
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			relative, _ := filepath.Rel(root, path)
			if relative == "." {
				return nil
			}
			info, _ := entry.Info()
			state := fileState{Type: entry.Type(), Mode: info.Mode().Perm()}
			if entry.Type().IsRegular() {
				data, err := os.ReadFile(path)
				state.Data = fmt.Sprintf("%v:%s", err == nil, data)
			}
			result[relative] = state
			return nil
		})
		return result
	}
	type comparison struct {
		name         string
		root         string
		state        map[string]fileState
		newDirectory bool
	}
	var requests []storageOracleRequest
	var actual []storageOracleResponse
	var cases []comparison
	for _, variant := range []string{"normal", "disabled", "ungranted", "missing grants", "broken grants", "unknown grants", "broken settings", "unknown settings", "missing root", "root file", "root link", "missing parent", "linked parent", "root search", "root read only", "data read only", "data search", "missing data", "missing leaf", "data file", "data link", "leaf directory", "leaf link", "leaf hardlink", "leaf unreadable", "leaf oversized", "lock directory", "lock link", "lock unreadable"} {
		for _, size := range []int{0, 19, MaxScriptStorageBytes, MaxScriptStorageBytes + 1} {
			var pair, stateRoots []string
			for range 2 {
				capabilities := []string{"persist_data"}
				if variant == "ungranted" {
					capabilities = []string{}
				}
				root, _ := storageFixture(t, variant != "disabled", capabilities, 7)
				stateRoots = append(stateRoots, root)
				dataDir := filepath.Join(root, ScriptDataDirectory)
				if err := os.Mkdir(dataDir, 0700); err != nil {
					t.Fatal(err)
				}
				leaf := filepath.Join(dataDir, "synthetic.bin")
				if err := os.WriteFile(leaf, []byte("synthetic-old"), 0600); err != nil {
					t.Fatal(err)
				}
				write := func(path, contents string) {
					if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
						t.Fatal(err)
					}
				}
				remove := func(path string) {
					if err := os.RemoveAll(path); err != nil {
						t.Fatal(err)
					}
				}
				link := func(target, path string) {
					if err := os.Symlink(target, path); err != nil {
						t.Fatal(err)
					}
				}
				chmod := func(path string, mode fs.FileMode) {
					if err := os.Chmod(path, mode); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(path, 0700) })
				}
				switch variant {
				case "missing grants":
					remove(filepath.Join(root, ScriptGrantsFile))
				case "broken grants":
					write(filepath.Join(root, ScriptGrantsFile), "synthetic-broken")
				case "unknown grants":
					write(filepath.Join(root, ScriptGrantsFile), `{"format_version":2}`)
				case "broken settings":
					write(filepath.Join(root, ScriptSettingsFile), "synthetic-broken")
				case "unknown settings":
					write(filepath.Join(root, ScriptSettingsFile), `{"format_version":2}`)
				case "missing root":
					root = filepath.Join(root, "missing")
				case "root file":
					root = leaf
				case "root link":
					path := filepath.Join(t.TempDir(), "link")
					link(root, path)
					root = path
				case "missing parent":
					root += "/missing/.."
				case "linked parent":
					link(t.TempDir(), filepath.Join(root, "linked"))
					root += "/linked/.."
				case "root search":
					chmod(root, 0111)
				case "root read only":
					chmod(root, 0500)
				case "data read only":
					chmod(dataDir, 0500)
				case "data search":
					chmod(dataDir, 0111)
				case "missing data":
					remove(dataDir)
				case "missing leaf":
					remove(leaf)
				case "data file":
					remove(dataDir)
					write(dataDir, "synthetic-stray")
				case "data link":
					remove(dataDir)
					link(t.TempDir(), dataDir)
				case "leaf directory":
					remove(leaf)
					if err := os.Mkdir(leaf, 0700); err != nil {
						t.Fatal(err)
					}
				case "leaf link":
					remove(leaf)
					outside := filepath.Join(t.TempDir(), "outside.bin")
					write(outside, "synthetic-outside")
					link(outside, leaf)
				case "leaf hardlink":
					if err := os.Link(leaf, filepath.Join(t.TempDir(), "outside.bin")); err != nil {
						t.Fatal(err)
					}
				case "leaf unreadable":
					chmod(leaf, 0000)
				case "leaf oversized":
					write(leaf, string(bytes.Repeat([]byte{0xab}, MaxScriptStorageBytes+1)))
				case "lock directory":
					remove(filepath.Join(root, PacksLockFile))
					if err := os.Mkdir(filepath.Join(root, PacksLockFile), 0700); err != nil {
						t.Fatal(err)
					}
				case "lock link":
					remove(filepath.Join(root, PacksLockFile))
					outside := filepath.Join(t.TempDir(), "lock")
					write(outside, "")
					link(outside, filepath.Join(root, PacksLockFile))
				case "lock unreadable":
					chmod(filepath.Join(root, PacksLockFile), 0000)
				}
				pair = append(pair, root)
			}
			store, err := NewScriptStorage(pair[0])
			if err != nil {
				t.Fatal(err)
			}
			before, beforeEpoch, _ := store.Read("synthetic")
			data := bytes.Repeat([]byte{0xcd}, size)
			saved, err := store.Write("synthetic", 7, data)
			status := "refused"
			if saved {
				status = "saved"
			}
			if err != nil {
				status = "error"
			}
			after, afterEpoch, _ := store.Read("synthetic")
			actual = append(actual, storageOracleResponse{status, storageIntegers(before), beforeEpoch, storageIntegers(after), afterEpoch})
			requests = append(requests, storageOracleRequest{pair[1], "synthetic", 7, storageIntegers(data)})
			cases = append(cases, comparison{fmt.Sprintf("%s/%d", variant, size), stateRoots[1], snapshot(stateRoots[0]), variant == "missing data" && size > 0 && size <= MaxScriptStorageBytes})
		}
	}
	input, output := filepath.Join(t.TempDir(), "requests.json"), filepath.Join(t.TempDir(), "responses.json")
	encoded, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "--ignored", "--exact", "compare_storage", "--nocapture")
	command.Env = append(os.Environ(), "MSIME_SCRIPT_STORAGE_REQUESTS="+input, "MSIME_SCRIPT_STORAGE_RESPONSES="+output)
	if log, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Rust storage oracle: %v %s", err, log)
	}
	encoded, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var expected []storageOracleResponse
	if err := json.Unmarshal(encoded, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(actual) {
		t.Fatal("oracle result count changed")
	}
	probe := filepath.Join(t.TempDir(), "ordinary-directory")
	if err := os.Mkdir(probe, 0777); err != nil {
		t.Fatal(err)
	}
	probeInfo, err := os.Stat(probe)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range actual {
		if !reflect.DeepEqual(got, expected[i]) {
			t.Errorf("%s response differs: Go status=%s before=%d epoch=%d after=%d epoch=%d; Rust status=%s before=%d epoch=%d after=%d epoch=%d", cases[i].name, got.Status, len(got.Before), got.BeforeEpoch, len(got.After), got.AfterEpoch, expected[i].Status, len(expected[i].Before), expected[i].BeforeEpoch, len(expected[i].After), expected[i].AfterEpoch)
		}
		nativeState := snapshot(cases[i].root)
		if cases[i].newDirectory {
			goDir, rustDir := cases[i].state[ScriptDataDirectory], nativeState[ScriptDataDirectory]
			if !goDir.Type.IsDir() || !rustDir.Type.IsDir() || goDir.Mode != 0700 || rustDir.Mode != probeInfo.Mode().Perm() {
				t.Errorf("%s new directory: Go=%o Rust=%o umask=%o", cases[i].name, goDir.Mode, rustDir.Mode, probeInfo.Mode().Perm())
			}
			rustDir.Mode = goDir.Mode
			nativeState[ScriptDataDirectory] = rustDir
		}
		if !reflect.DeepEqual(cases[i].state, nativeState) {
			t.Errorf("%s disk state differs", cases[i].name)
		}
	}
	t.Log("新建数据目录分别断言 Go 0700 与 Rust 的 umask 结果；已有目录和文件权限继续严格比较")
	t.Logf("%d 个存储读写结果、前后字节和代次、授权与设置文件及磁盘状态与 Rust 对照", len(cases))
}
