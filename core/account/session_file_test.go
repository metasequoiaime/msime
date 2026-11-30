package account

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var _ SessionStorage = (*FileSessionStorage)(nil)

func syntheticSavedSession(t *testing.T) SavedSession {
	t.Helper()
	saved, err := decodeSessionAt([]byte(`{"tokens":`+syntheticTokensJSON()+`,"expires_at_unix_ms":1780000000000,"session_id":"0f8fad5b-d9cb-469f-a165-70867728950e"}`), 0)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestFileSessionStoreMissingAndAtomicRoundTrip(t *testing.T) {
	root := t.TempDir()
	for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
		directory := filepath.Join(root, fmt.Sprint(layout), "new-account")
		store := NewFileSessionStorage(directory, layout)
		if saved, err := store.Load(); err != nil || saved != nil {
			t.Fatalf("missing: %v", err)
		}
		if _, err := os.Lstat(directory); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("read created the account directory: %v", err)
		}
		saved := syntheticSavedSession(t)
		if err := store.Save(saved); err != nil {
			t.Fatal(err)
		}
		loaded, err := store.Load()
		if err != nil || !reflect.DeepEqual(loaded, &saved) {
			t.Fatalf("round trip: %v", err)
		}
		saved.Tokens.User.DisplayName = "第二个合成昵称"
		if err := store.Save(saved); err != nil {
			t.Fatal(err)
		}
		actual, err := os.ReadFile(filepath.Join(directory, AccountSessionFile))
		if err != nil {
			t.Fatal(err)
		}
		want, err := encodeSession(layout, saved)
		if err != nil || !bytes.Equal(actual, want) {
			t.Fatalf("published bytes differ: %v", err)
		}
		names, err := os.ReadDir(directory)
		if err != nil || len(names) != 1 || names[0].Name() != AccountSessionFile {
			t.Fatalf("temporary files remain: %v", err)
		}
		if !store.SharedAcrossProcesses() || store.Directory() != directory {
			t.Fatal("file ownership contract changed")
		}
	}
}

func TestFileSessionStoreReadsSharedPlatformDocuments(t *testing.T) {
	data, err := os.ReadFile("../../shared/contracts/account-session-layouts/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Cases []struct {
			Name, Layout, Document, Error string
			Session                       json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	for _, c := range contract.Cases {
		t.Run(c.Name, func(t *testing.T) {
			store := NewFileSessionStorage(t.TempDir(), NativeLayout)
			if err := store.writePrivate(AccountSessionFile, []byte(c.Document)); err != nil {
				t.Fatal(err)
			}
			saved, err := store.Load()
			if c.Error != "" {
				if err != Storage {
					t.Fatalf("expected storage failure: %v", err)
				}
				return
			}
			if err != nil || saved == nil {
				t.Fatalf("platform document: %v", err)
			}
			actual, err := encodeSession(NativeLayout, *saved)
			if err != nil {
				t.Fatal(err)
			}
			got := goldenJSONValue(t, actual).(map[string]any)
			want := goldenJSONValue(t, c.Session).(map[string]any)
			if want["session_id"] == nil {
				delete(want, "session_id")
			}
			if c.Layout == "harmony_flat" {
				if saved.Tokens.ExpiresIn < 1 {
					t.Fatal("expired flat session lost refresh eligibility")
				}
				delete(got["tokens"].(map[string]any), "expires_in")
				delete(want["tokens"].(map[string]any), "expires_in")
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("platform document changed: %s", c.Name)
			}
			published, err := ReadPublishedSession(filepath.Join(store.Directory(), AccountSessionFile))
			if err != nil || published == nil || published.Tokens.User.ID != saved.Tokens.User.ID {
				t.Fatalf("published document: %v", err)
			}
		})
	}
}

func TestFileSessionStoreBoundsKeystoreAndClear(t *testing.T) {
	store := NewFileSessionStorage(filepath.Join(t.TempDir(), "account"), NativeLayout)
	if err := store.SaveClipboardKeystore(""); err != Storage {
		t.Fatalf("empty keystore: %v", err)
	}
	if err := store.SaveClipboardKeystore(strings.Repeat("x", maxKeystoreBytes+1)); err != Storage {
		t.Fatalf("large keystore: %v", err)
	}
	if _, err := os.Stat(store.Directory()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("invalid write created directory: %v", err)
	}
	if value, err := store.LoadClipboardKeystore(); err != nil || value != nil {
		t.Fatalf("missing keystore: %v", err)
	}
	for _, value := range []string{"v1.synthetic-first", "v1.synthetic-second"} {
		if err := store.SaveClipboardKeystore(value); err != nil {
			t.Fatal(err)
		}
		if got, err := store.LoadClipboardKeystore(); err != nil || got == nil || *got != value {
			t.Fatalf("keystore replacement: %v", err)
		}
	}
	if err := store.writePrivate(CloudClipboardKeystoreFile, []byte("v1.synthetic-swift\r\n")); err != nil {
		t.Fatal(err)
	}
	if got, err := store.LoadClipboardKeystore(); err != nil || got == nil || *got != "v1.synthetic-swift" {
		t.Fatalf("keystore newline: %v", err)
	}
	if err := store.writePrivate(CloudClipboardKeystoreFile, []byte{255}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadClipboardKeystore(); err != Storage {
		t.Fatalf("invalid UTF-8 keystore: %v", err)
	}
	for _, data := range [][]byte{{}, []byte("not JSON"), bytes.Repeat([]byte{'x'}, maxSessionBytes+1)} {
		if err := store.writePrivate(AccountSessionFile, data); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err != Storage {
			t.Fatalf("invalid session accepted (length %d): %v", len(data), err)
		}
	}
	saved := syntheticSavedSession(t)
	saved.Tokens.User.DisplayName = strings.Repeat("x", maxSessionBytes)
	if err := store.Save(saved); err != Storage {
		t.Fatalf("oversized encoded session: %v", err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.Load(); err != nil || saved != nil {
		t.Fatalf("clear session: %v", err)
	}
	if value, err := store.LoadClipboardKeystore(); err != nil || value != nil {
		t.Fatalf("clear keystore: %v", err)
	}
	if err := os.Mkdir(filepath.Join(store.Directory(), AccountSessionFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveClipboardKeystore("v1.synthetic"); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != Storage {
		t.Fatalf("non-file session clear: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Directory(), CloudClipboardKeystoreFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("first clear failure kept the clipboard key")
	}
}

func TestFileSessionStoreLockChild(t *testing.T) {
	directory := os.Getenv("MSIME_ACCOUNT_LOCK_HELPER")
	if directory == "" {
		return
	}
	err := NewFileSessionStorage(directory, NativeLayout).WithRefreshLock(context.Background(), func() error {
		if _, err := fmt.Fprintln(os.Stdout, "locked"); err != nil {
			return err
		}
		_, err := io.ReadFull(os.Stdin, make([]byte, 1))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFileSessionStoreRefreshLockCrossProcess(t *testing.T) {
	directory := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, executable, "-test.run=^TestFileSessionStoreLockChild$")
	command.Env = append(os.Environ(), "MSIME_ACCOUNT_LOCK_HELPER="+directory)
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
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = stdin.Close()
		if command.ProcessState == nil {
			_ = command.Wait()
		}
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "locked\n" {
		t.Fatalf("child lock: %q, %v", line, err)
	}
	store := NewFileSessionStorage(directory, NativeLayout)
	wait, stop := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer stop()
	called := false
	err = store.WithRefreshLock(wait, func() error { called = true; return nil })
	if err != Cancelled || called {
		t.Fatalf("held lock did not exclude another process: %v, called=%v", err, called)
	}
	if _, err := stdin.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	_ = stdin.Close()
	if err := command.Wait(); err != nil {
		t.Fatalf("child: %v: %s", err, stderr.Bytes())
	}
	if err := store.WithRefreshLock(context.Background(), func() error { return Conflict }); err != Conflict {
		t.Fatalf("body failure changed: %v", err)
	}
	if err := store.WithRefreshLock(context.Background(), func() error { return nil }); err != nil {
		t.Fatalf("body failure leaked the lock: %v", err)
	}
	names, err := os.ReadDir(directory)
	if err != nil || len(names) != 1 || names[0].Name() != AccountRefreshLockFile {
		t.Fatalf("refresh lock filename changed: %v", err)
	}
}
