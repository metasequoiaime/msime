// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestHostSupportShuangpinTables(t *testing.T) {
	lib := testLibrary(t)
	for _, name := range []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc"} {
		t.Run(name, func(t *testing.T) {
			raw, err := lib.BuiltinShuangpinTable(name)
			if err != nil {
				t.Fatal(err)
			}
			var table ShuangpinCustom
			if err := json.Unmarshal(raw, &table); err != nil {
				t.Fatal(err)
			}
			if len(table.Initials) != 3 || len(table.Finals) != 33 || len(table.ZeroInitials) != 12 {
				t.Fatalf("unexpected table: %s", raw)
			}
			if name == "xiaohe" && table.Finals["ing"] != "k" {
				t.Fatalf("xiaohe ing: %q", table.Finals["ing"])
			}
			if name == "microsoft" && table.Finals["ing"] != ";" {
				t.Fatalf("microsoft ing: %q", table.Finals["ing"])
			}
			problem, err := lib.CheckShuangpinCustomProfile(table)
			if err != nil || string(problem) != "null" {
				t.Fatalf("valid table: %s, %v", problem, err)
			}
		})
	}
	custom, err := lib.BuiltinShuangpinTable("custom")
	if err != nil || string(custom) != "null" {
		t.Fatalf("custom: %s, %v", custom, err)
	}
	if _, err := lib.BuiltinShuangpinTable("unknown"); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("unknown profile: %v", err)
	}
}

func TestHostSupportCustomProblems(t *testing.T) {
	lib := testLibrary(t)
	cases := []struct {
		name     string
		edit     func(*ShuangpinCustom)
		expected string
	}{
		{"unknown", func(p *ShuangpinCustom) { p.Initials["b"] = "b" }, `{"kind":"unknown_unit","part":"initials","unit":"b"}`},
		{"missing", func(p *ShuangpinCustom) {
			if _, ok := p.Finals["iong"]; !ok {
				t.Fatal("missing fixture iong")
			}
			delete(p.Finals, "iong")
		}, `{"kind":"missing_unit","part":"finals","unit":"iong"}`},
		{"invalid", func(p *ShuangpinCustom) { p.ZeroInitials["a"] = ";A" }, `{"key":";a","kind":"invalid_key","part":"zero_initials","unit":"a"}`},
		{"taken", func(p *ShuangpinCustom) { p.Initials["sh"] = "s" }, `{"key":"s","kind":"initial_key_taken","part":"initials","unit":"sh"}`},
		{"ambiguous", func(p *ShuangpinCustom) { p.ZeroInitials["a"] = "ua" }, `{"code":"ua","first":"sha","kind":"ambiguous_code","second":"a"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := lib.BuiltinShuangpinTable("xiaohe")
			if err != nil {
				t.Fatal(err)
			}
			var profile ShuangpinCustom
			if err := json.Unmarshal(raw, &profile); err != nil {
				t.Fatal(err)
			}
			tc.edit(&profile)
			got, err := lib.CheckShuangpinCustomProfile(profile)
			if err != nil || string(got) != tc.expected {
				t.Fatalf("problem: %s, %v; want %s", got, err, tc.expected)
			}
		})
	}
	var empty ShuangpinCustom
	got, err := lib.CheckShuangpinCustomProfile(empty)
	if err != nil || string(got) != `{"kind":"missing_unit","part":"initials","unit":"zh"}` {
		t.Fatalf("zero-value profile: %s, %v", got, err)
	}
	if empty.Initials != nil || empty.Finals != nil || empty.ZeroInitials != nil {
		t.Fatal("check mutated caller's nil maps")
	}
}

func hostSupportPaths(t *testing.T) Paths {
	t.Helper()
	root := t.TempDir()
	paths := Paths{UserData: filepath.Join(root, "user"), Dictionaries: filepath.Join(root, "dictionaries")}
	for _, directory := range []string{paths.UserData, paths.Dictionaries} {
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestHostSupportLeaseExclusionAndRelease(t *testing.T) {
	lib := testLibrary(t)
	paths := hostSupportPaths(t)
	maintenance, err := lib.AcquireLease(paths, LeaseMaintenance, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := maintenance.Release(); err != nil {
			t.Error(err)
		}
	})
	if _, err := lib.AcquireLease(paths, LeaseSession, 0); !errors.Is(err, StatusBusy) {
		t.Fatalf("session during maintenance: %v", err)
	}
	if err := maintenance.Release(); err != nil {
		t.Fatal(err)
	}
	session, err := lib.AcquireLease(paths, LeaseSession, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Release(); err != nil {
			t.Error(err)
		}
	})
	shared, err := lib.AcquireLease(paths, LeaseSessionReadOnly, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := shared.Release(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := lib.AcquireLease(paths, LeaseMaintenance, 25*time.Millisecond); !errors.Is(err, StatusBusy) {
		t.Fatalf("maintenance during session: %v", err)
	}
	if time.Since(start) < 25*time.Millisecond {
		t.Fatal("busy acquisition did not wait for timeout")
	}
	// 多个 goroutine 归还同一个 Go 对象，真正的 C 句柄只释放一次。
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := session.Release(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	nextMaintenance, err := lib.AcquireLease(paths, LeaseMaintenance, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := nextMaintenance.Release(); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{paths.UserData, paths.Dictionaries} {
		if _, err := os.Stat(filepath.Join(directory, ".msime-dictionary-access.lock")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHostSupportLeaseWaitAndInputValidation(t *testing.T) {
	lib := testLibrary(t)
	paths := hostSupportPaths(t)
	if _, err := lib.AcquireLease(paths, LeaseSessionReadOnly, 0); !errors.Is(err, StatusStorage) {
		t.Fatalf("missing read-only lock: %v", err)
	}
	for _, directory := range []string{paths.UserData, paths.Dictionaries} {
		entries, err := os.ReadDir(directory)
		if err != nil || len(entries) != 0 {
			t.Fatalf("read-only mode created entries: %v, %v", entries, err)
		}
	}
	for _, timeout := range []time.Duration{-1, (time.Duration(1) << 32) * time.Millisecond} {
		if _, err := lib.AcquireLease(paths, LeaseSession, timeout); !errors.Is(err, StatusInvalidArgument) {
			t.Fatalf("timeout %v: %v", timeout, err)
		}
	}
	if _, err := lib.AcquireLease(paths, LeaseMode(99), 0); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("mode: %v", err)
	}
	if _, err := lib.AcquireLease(Paths{UserData: "relative", Dictionaries: paths.Dictionaries}, LeaseSession, 0); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("relative path: %v", err)
	}
	held, err := lib.AcquireLease(paths, LeaseMaintenance, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := held.Release(); err != nil {
			t.Error(err)
		}
	})
	done := make(chan error, 1)
	go func() { time.Sleep(30 * time.Millisecond); done <- held.Release() }()
	session, acquireErr := lib.AcquireLease(paths, LeaseSession, 2*time.Second)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if acquireErr != nil {
		t.Fatal(acquireErr)
	}
	if err := session.Release(); err != nil {
		t.Fatal(err)
	}
}
