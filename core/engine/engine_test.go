//go:build engine

package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/sjson"
	msimeengine "msime/engine-go"
)

// 每种加载场景使用新进程，测试从不重置进程全局选择，也不在同一进程加载另一份 Rust。
func TestEngineNative(t *testing.T) {
	library := os.Getenv("MSIME_ENGINE_LIB")
	if library == "" {
		t.Fatal("MSIME_ENGINE_LIB must name the real engine library")
	}
	if scenario := os.Getenv("MSIME_ENGINE_TEST_SCENARIO"); scenario != "" {
		switch scenario {
		case "identity":
			engineTestIdentity(t, library)
		case "failed-load":
			engineTestFailedLoad(t, library)
		case "tables":
			engineTestTables(t, library)
		case "lease":
			engineTestLease(t, library)
		case "lease-peer":
			engineTestLeasePeer(t, library)
		default:
			t.Fatalf("unknown scenario %q", scenario)
		}
		return
	}
	for _, scenario := range []string{"identity", "failed-load", "tables", "lease"} {
		t.Run(scenario, func(t *testing.T) { engineTestChild(t, scenario, nil) })
	}
}

func engineTestChild(t *testing.T, scenario string, extra []string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestEngineNative$", "-test.v")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "MSIME_ENGINE_TEST_") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "MSIME_ENGINE_TEST_SCENARIO="+scenario)
	command.Env = append(command.Env, extra...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("scenario %s: %v\n%s", scenario, err, output)
	}
	t.Logf("scenario %s: %s", scenario, output)
}

func engineTestOpen(t *testing.T, library string) *Engine {
	t.Helper()
	engine, err := Open(library)
	if err != nil {
		t.Fatal(err)
	}
	if engine == nil || engine.Version() == "" || engine.ABIVersion()>>16 != msimeengine.ABIMajor {
		t.Fatal("missing engine or incompatible ABI/version")
	}
	return engine
}

func engineTestIdentity(t *testing.T, library string) {
	root := t.TempDir()
	for _, invalid := range []string{"relative", filepath.Join(root, "missing"), root} {
		if got, err := Open(invalid); got != nil || err == nil {
			t.Fatalf("preflight %q: %v, %v", invalid, got, err)
		}
	}
	canonical, err := filepath.EvalSymlinks(library)
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan *Engine, 16)
	var starters sync.WaitGroup
	for range 16 {
		starters.Add(1)
		go func() {
			defer starters.Done()
			got, err := Open(library)
			if err != nil {
				t.Error(err)
			}
			opened <- got
		}()
	}
	starters.Wait()
	close(opened)
	engine := engineTestOpen(t, library)
	for got := range opened {
		if got != engine {
			t.Fatal("concurrent initial Open returned different engines")
		}
	}
	if engine.Path() != canonical {
		t.Fatalf("path %q; want %q", engine.Path(), canonical)
	}
	symlink, hardlink := filepath.Join(root, "symlink"), filepath.Join(root, "hardlink")
	if err := os.Symlink(library, symlink); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(library, hardlink); err != nil {
		t.Fatal(err)
	}
	aliases := []string{library, symlink, hardlink, filepath.Join(root, "unused") + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "symlink"}
	var workers sync.WaitGroup
	for range 8 {
		for _, alias := range aliases {
			workers.Add(1)
			go func() {
				defer workers.Done()
				got, err := Open(alias)
				if err != nil || got != engine {
					t.Errorf("alias did not reuse engine: %v, %v", got, err)
				}
			}()
		}
	}
	workers.Wait()
	other := filepath.Join(root, "other-image")
	source, err := os.Open(library)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	copy, err := os.OpenFile(other, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(copy, source)
	closeErr := copy.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy image: %v, %v", copyErr, closeErr)
	}
	if got, err := Open(other); got != nil || !errors.Is(err, ErrEngineConflict) {
		t.Fatalf("different image: %v, %v", got, err)
	}
	if got, err := Open(library); got != engine || err != nil {
		t.Fatalf("conflict changed selection: %v, %v", got, err)
	}
}

func engineTestFailedLoad(t *testing.T, library string) {
	root := t.TempDir()
	bad := filepath.Join(root, "bad-image")
	if err := os.WriteFile(bad, []byte("synthetic invalid native image"), 0600); err != nil {
		t.Fatal(err)
	}
	identity, err := engineFileIdentity(bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := engineVerifyIdentity(bad, identity); err != nil {
		t.Fatalf("unchanged identity: %v", err)
	}
	got, first := Open(bad)
	if got != nil || first == nil {
		t.Fatalf("invalid native image: %v, %v", got, first)
	}
	if got, err := Open(bad); got != nil || err != first {
		t.Fatalf("failed selection not cached: %v, %v", got, err)
	}
	if got, err := Open(library); got != nil || !errors.Is(err, ErrEngineConflict) {
		t.Fatalf("second image after failure: %v, %v", got, err)
	}
	replacement := filepath.Join(root, "replacement")
	if err := os.WriteFile(replacement, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, bad); err != nil {
		t.Fatal(err)
	}
	if err := engineVerifyIdentity(bad, identity); !errors.Is(err, ErrEngineChanged) {
		t.Fatalf("post-load identity check accepted replacement: %v", err)
	}
	if got, err := Open(bad); got != nil || !errors.Is(err, ErrEngineConflict) {
		t.Fatalf("replaced inode accepted: %v, %v", got, err)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	if err := engineVerifyIdentity(bad, identity); !errors.Is(err, ErrEngineChanged) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-load identity check lost missing-path diagnosis: %v", err)
	}
}

func engineTestTables(t *testing.T, library string) {
	engine := engineTestOpen(t, library)
	for _, name := range []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc"} {
		t.Run(name, func(t *testing.T) {
			value, err := engine.BuiltinShuangpinTable(name)
			if err != nil {
				t.Fatal(err)
			}
			var profile EngineShuangpinCustom
			if err := sjson.Unmarshal(value, &profile); err != nil {
				t.Fatal(err)
			}
			if len(profile.Initials) != 3 || len(profile.Finals) != 33 || len(profile.ZeroInitials) != 12 {
				t.Fatalf("table shape: %s", value)
			}
			if name == "xiaohe" && profile.Finals["ing"] != "k" {
				t.Fatal("xiaohe ing")
			}
			if name == "microsoft" && profile.Finals["ing"] != ";" {
				t.Fatal("microsoft ing")
			}
			problem, err := engine.CheckShuangpinCustomProfile(profile)
			if err != nil || string(problem) != "null" {
				t.Fatalf("valid profile: %s, %v", problem, err)
			}
		})
	}
	if value, err := engine.BuiltinShuangpinTable("custom"); err != nil || string(value) != "null" {
		t.Fatalf("custom: %s, %v", value, err)
	}
	_, err := engine.BuiltinShuangpinTable("unknown")
	var native *msimeengine.Error
	if !errors.Is(err, msimeengine.StatusInvalidArgument) || !errors.As(err, &native) || native.Function != "msime_engine_shuangpin_tables" || native.Message == "" {
		t.Fatalf("native error lost: %v", err)
	}
	cases := []struct {
		name string
		edit func(*EngineShuangpinCustom)
		want string
	}{
		{"unknown", func(p *EngineShuangpinCustom) { p.Initials["b"] = "b" }, `{"kind":"unknown_unit","part":"initials","unit":"b"}`},
		{"missing", func(p *EngineShuangpinCustom) {
			if _, ok := p.Finals["iong"]; !ok {
				t.Fatal("missing fixture iong")
			}
			delete(p.Finals, "iong")
		}, `{"kind":"missing_unit","part":"finals","unit":"iong"}`},
		{"invalid", func(p *EngineShuangpinCustom) { p.ZeroInitials["a"] = ";A" }, `{"key":";a","kind":"invalid_key","part":"zero_initials","unit":"a"}`},
		{"taken", func(p *EngineShuangpinCustom) { p.Initials["sh"] = "s" }, `{"key":"s","kind":"initial_key_taken","part":"initials","unit":"sh"}`},
		{"ambiguous", func(p *EngineShuangpinCustom) { p.ZeroInitials["a"] = "ua" }, `{"code":"ua","first":"sha","kind":"ambiguous_code","second":"a"}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			raw, err := engine.BuiltinShuangpinTable("xiaohe")
			if err != nil {
				t.Fatal(err)
			}
			var profile EngineShuangpinCustom
			if err := sjson.Unmarshal(raw, &profile); err != nil {
				t.Fatal(err)
			}
			test.edit(&profile)
			before, err := sjson.Marshal(profile)
			if err != nil {
				t.Fatal(err)
			}
			problem, err := engine.CheckShuangpinCustomProfile(profile)
			if err != nil || string(problem) != test.want {
				t.Fatalf("problem %s, %v; want %s", problem, err, test.want)
			}
			after, err := sjson.Marshal(profile)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("caller profile mutated: %v", err)
			}
		})
	}
	var empty EngineShuangpinCustom
	problem, err := engine.CheckShuangpinCustomProfile(empty)
	if err != nil || string(problem) != `{"kind":"missing_unit","part":"initials","unit":"zh"}` {
		t.Fatalf("empty profile %s, %v", problem, err)
	}
	if empty.Initials != nil || empty.Finals != nil || empty.ZeroInitials != nil {
		t.Fatal("caller nil maps mutated")
	}
}

func engineTestLease(t *testing.T, library string) {
	engine := engineTestOpen(t, library)
	root := t.TempDir()
	user, dictionaries := filepath.Join(root, "user"), filepath.Join(root, "dictionaries")
	for _, directory := range []string{user, dictionaries} {
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, timeout := range []time.Duration{-1, (time.Duration(1) << 32) * time.Millisecond} {
		if _, err := engine.AcquireMaintenanceLease(user, dictionaries, timeout); !errors.Is(err, msimeengine.StatusInvalidArgument) {
			t.Fatalf("invalid timeout: %v", err)
		}
	}
	if _, err := engine.AcquireMaintenanceLease("relative", dictionaries, 0); !errors.Is(err, msimeengine.StatusInvalidArgument) {
		t.Fatalf("relative lease path: %v", err)
	}
	lease, err := engine.AcquireMaintenanceLease(user, dictionaries, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lease.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := engine.AcquireMaintenanceLease(user, dictionaries, 0); !errors.Is(err, msimeengine.StatusBusy) {
		t.Fatalf("maintenance overlap: %v", err)
	}
	peer := []string{"MSIME_ENGINE_TEST_USER=" + user, "MSIME_ENGINE_TEST_DICTIONARIES=" + dictionaries}
	engineTestChild(t, "lease-peer", append(peer, "MSIME_ENGINE_TEST_BUSY=1"))
	start := time.Now()
	if _, err := engine.AcquireMaintenanceLease(user, dictionaries, 25*time.Millisecond); !errors.Is(err, msimeengine.StatusBusy) {
		t.Fatalf("wait while held: %v", err)
	}
	if time.Since(start) < 25*time.Millisecond {
		t.Fatal("lease returned before timeout")
	}
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := lease.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	engineTestChild(t, "lease-peer", peer)
	next, err := engine.AcquireMaintenanceLease(user, dictionaries, 0)
	if err != nil {
		t.Fatalf("lock still held after Close: %v", err)
	}
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	waited, err := engine.AcquireMaintenanceLease(user, dictionaries, 0)
	if err != nil {
		t.Fatal(err)
	}
	released := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		released <- waited.Close()
	}()
	afterWait, acquireErr := engine.AcquireMaintenanceLease(user, dictionaries, 2*time.Second)
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if acquireErr != nil {
		t.Fatalf("lease did not become available during wait: %v", acquireErr)
	}
	if err := afterWait.Close(); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{user, dictionaries} {
		if _, err := os.Stat(filepath.Join(directory, ".msime-dictionary-access.lock")); err != nil {
			t.Fatal(err)
		}
	}
}

func engineTestLeasePeer(t *testing.T, library string) {
	engine := engineTestOpen(t, library)
	lease, err := engine.AcquireMaintenanceLease(os.Getenv("MSIME_ENGINE_TEST_USER"), os.Getenv("MSIME_ENGINE_TEST_DICTIONARIES"), 0)
	if os.Getenv("MSIME_ENGINE_TEST_BUSY") == "1" {
		if lease != nil || !errors.Is(err, msimeengine.StatusBusy) {
			t.Fatalf("peer should be busy: %v, %v", lease, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("peer lock not released: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
}
