package account

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func legacyAccountFileOracle(t *testing.T) string {
	t.Helper()
	oracle := os.Getenv("MSIME_ACCOUNT_FILE_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original Rust file store required")
	}
	return oracle
}

func legacyFileOperation(t *testing.T, oracle, directory, op, layout string, saved *SavedSession, key string) any {
	t.Helper()
	value := legacyFileOutcome(t, oracle, directory, op, layout, saved, key)
	if code, failed := value["error"]; failed {
		t.Fatalf("original file store rejected synthetic operation %s: %s", op, code)
	}
	return value["value"]
}

func legacyFileOutcome(t *testing.T, oracle, directory, op, layout string, saved *SavedSession, key string) map[string]any {
	t.Helper()
	input := map[string]any{"directory": directory, "op": op, "layout": layout, "session": saved, "key": key}
	data, err := sjson.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(append(data, '\n'))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("original file store: %v: %s", err, stderr.Bytes())
	}
	return goldenJSONValue(t, output).(map[string]any)
}

func TestFileSessionStoreLegacyEmptyUserOptions(t *testing.T) {
	oracle := legacyAccountFileOracle(t)
	for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
		name := "native"
		if layout == AppleLayout {
			name = "apple"
		}
		directory := t.TempDir()
		saved := syntheticSavedSession(t)
		empty := ""
		saved.Tokens.User.Email, saved.Tokens.User.AvatarURL = &empty, &empty
		// 原输入用独立的标准 JSON 编码器保留 Some("")，不能先经过待验证的 sjson 写入逻辑。
		input, err := json.Marshal(map[string]any{"directory": directory, "op": "save", "layout": name, "session": saved})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		command := exec.CommandContext(ctx, oracle)
		command.Stdin = bytes.NewReader(input)
		output, err := command.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("original optional-string writer: %v: %s", err, output)
		}
		original, err := os.ReadFile(filepath.Join(directory, AccountSessionFile))
		if err != nil {
			t.Fatal(err)
		}
		goBytes, err := encodeSession(layout, saved)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(goBytes, original) {
			t.Fatalf("empty optional user strings differ in %s\nGo: %s\nRust: %s", name, goBytes, original)
		}
	}
}

func TestFileSessionStoreLegacyInteroperation(t *testing.T) {
	oracle := legacyAccountFileOracle(t)
	for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
		name := "native"
		if layout == AppleLayout {
			name = "apple"
		}
		t.Run(name, func(t *testing.T) {
			store := NewFileSessionStorage(filepath.Join(t.TempDir(), "account"), layout)
			for _, expiry := range []uint64{0, 1, 978307200000, 1779541767891, math.MaxUint64} {
				saved := syntheticSavedSession(t)
				saved.ExpiresAtUnixMS = expiry
				if err := store.Save(saved); err != nil {
					t.Fatal(err)
				}
				goRead, err := store.Load()
				if err != nil || goRead == nil {
					t.Fatalf("Go reload: %v", err)
				}
				native, err := encodeSession(NativeLayout, *goRead)
				if err != nil {
					t.Fatal(err)
				}
				if original := legacyFileOperation(t, oracle, store.Directory(), "load", name, nil, ""); !reflect.DeepEqual(original, goldenJSONValue(t, native)) {
					t.Fatalf("original Rust did not read Go bytes at expiry %d", expiry)
				}
				legacyFileOperation(t, oracle, store.Directory(), "save", name, &saved, "")
				actual, err := os.ReadFile(filepath.Join(store.Directory(), AccountSessionFile))
				if err != nil {
					t.Fatal(err)
				}
				want, err := encodeSession(layout, saved)
				if err != nil || !bytes.Equal(actual, want) {
					t.Fatalf("original Rust/Go writer bytes differ at expiry %d: %v\nGo: %s\nRust: %s", expiry, err, want, actual)
				}
				if rustRead, err := store.Load(); err != nil || !reflect.DeepEqual(rustRead, goRead) {
					t.Fatalf("Go did not read original Rust bytes at expiry %d: %v", expiry, err)
				}
			}
			if err := store.SaveClipboardKeystore("v1.synthetic-go"); err != nil {
				t.Fatal(err)
			}
			if value := legacyFileOperation(t, oracle, store.Directory(), "load_key", name, nil, ""); value != "v1.synthetic-go" {
				t.Fatalf("original Rust did not read Go keystore: %v", value)
			}
			legacyFileOperation(t, oracle, store.Directory(), "save_key", name, nil, "v1.synthetic-rust")
			if value, err := store.LoadClipboardKeystore(); err != nil || value == nil || *value != "v1.synthetic-rust" {
				t.Fatalf("Go did not read original Rust keystore: %v", err)
			}
			legacyFileOperation(t, oracle, store.Directory(), "clear", name, nil, "")
			if value, err := store.Load(); err != nil || value != nil {
				t.Fatalf("original Rust clear did not remove Go session: %v", err)
			}
			if value, err := store.LoadClipboardKeystore(); err != nil || value != nil {
				t.Fatalf("original Rust clear did not remove Go key: %v", err)
			}
		})
	}
}

func TestFileSessionStoreLegacyRefreshLock(t *testing.T) {
	oracle := legacyAccountFileOracle(t)
	directory := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, oracle)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = stdin.Close()
		if command.ProcessState == nil {
			_ = command.Wait()
		}
	})
	data, err := sjson.Marshal(map[string]any{"directory": directory, "op": "lock"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "locked\n" {
		t.Fatalf("original Rust lock: %q, %v", line, err)
	}
	wait, stop := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer stop()
	if err := NewFileSessionStorage(directory, NativeLayout).WithRefreshLock(wait, func() error { t.Error("Go entered the original Rust refresh lock"); return nil }); err != Cancelled {
		t.Fatalf("Go/Rust refresh exclusion: %v", err)
	}
	if _, err := stdin.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	_ = stdin.Close()
	if err := command.Wait(); err != nil {
		t.Fatalf("original Rust lock release: %v: %s", err, stderr.Bytes())
	}
	if err := NewFileSessionStorage(directory, NativeLayout).WithRefreshLock(context.Background(), func() error { return nil }); err != nil {
		t.Fatalf("original Rust did not release refresh lock: %v", err)
	}
}
