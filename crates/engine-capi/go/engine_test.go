// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// These tests drive the real C library named by MSIME_ENGINE_LIB on the fixture dictionary of ../tests/fixture, built the way tests/c-example.sh builds it. Every expectation follows what crates/engine-capi/src does (and src/tests.rs checks).

var (
	libraryOnce  sync.Once
	sharedLib    *Library
	sharedLibErr error
)

func library(t *testing.T) *Library {
	t.Helper()
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Skip("MSIME_ENGINE_LIB is not set: build the library unstripped (CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi; a stripped dev build is rejected by dyld on macOS) and set MSIME_ENGINE_LIB to the absolute path of target/debug/libmsime_engine_capi.dylib (.so on Linux, msime_engine_capi.dll on Windows)")
	}
	// One library per process, as the README requires.
	libraryOnce.Do(func() { sharedLib, sharedLibErr = Open(path) })
	if sharedLibErr != nil {
		t.Fatal(sharedLibErr)
	}
	return sharedLib
}

type fixture struct {
	lib   *Library
	paths Paths
}

// newFixture builds the fixture dictionary into a fresh temporary directory and prepares the generation "fixture"; the directory is removed after the test, once pending learning is written and cached connections are closed.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureWith(t, "")
}

// newFixtureWith is newFixture with extra SQL run on msime-pinyin.db before the generation is prepared.
func newFixtureWith(t *testing.T, pinyinSQL string) *fixture {
	t.Helper()
	lib := library(t)
	root := t.TempDir()
	// Cleanups run last-registered first, so this runs before TempDir removes the directory and after the test's own session cleanups.
	t.Cleanup(func() {
		if err := lib.FlushLearning(0); err != nil {
			t.Error(err)
		}
		if err := lib.CloseDatabases(); err != nil {
			t.Error(err)
		}
	})
	resources := filepath.Join(root, "resources")
	makeFixture(t, resources)
	if pinyinSQL != "" {
		runPython(t, "-c", "import sqlite3, sys\nconnection = sqlite3.connect(sys.argv[1])\nconnection.executescript(sys.argv[2])\nconnection.commit()\nconnection.close()", filepath.Join(resources, "msime-pinyin.db"), pinyinSQL)
	}
	f := &fixture{lib: lib, paths: Paths{
		Resources: resources,
		UserData:  filepath.Join(root, "user"),
		Cache:     filepath.Join(root, "cache"),
	}}
	dictionaries, err := lib.PrepareRuntime(f.paths, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	f.paths.Dictionaries = dictionaries
	return f
}

func makeFixture(t *testing.T, resources string) {
	t.Helper()
	runPython(t, filepath.Join("..", "tests", "fixture", "make_fixture.py"), resources)
}

// runPython runs python3 with args and fails the test when it fails or takes over a minute.
func runPython(t *testing.T, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "python3", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("python3 %s: %v\n%s", args[0], err, output)
	}
}

func (f *fixture) options() Options {
	return Options{Paths: f.paths, Scheme: "quanpin"}
}

func (f *fixture) session(t *testing.T) *Session {
	t.Helper()
	return openSession(t, f.lib, f.options())
}

func openSession(t *testing.T, lib *Library, options Options) *Session {
	t.Helper()
	s, err := lib.NewSession(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func typeKeys(t *testing.T, s *Session, keys string) {
	t.Helper()
	for i := 0; i < len(keys); i++ {
		result, err := s.KeyChar(keys[i], 0)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Handled {
			t.Fatalf("%q was not handled", keys[i])
		}
	}
}

func state(t *testing.T, s *Session) State {
	t.Helper()
	st, err := s.State()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func words(t *testing.T, s *Session) []string {
	t.Helper()
	st := state(t, s)
	rows, err := s.Candidates(st.Revision, 0, st.CandidateCount)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, row := range rows {
		out = append(out, row.Word)
	}
	return out
}

func indexOf(t *testing.T, s *Session, word string) uint32 {
	t.Helper()
	rows := words(t, s)
	index := slices.Index(rows, word)
	if index < 0 {
		t.Fatalf("%s is not a candidate: %v", word, rows)
	}
	return uint32(index)
}

// wantStatus checks that err is an *Error from function with status and, when needle is not empty, a last_error text containing it.
func wantStatus(t *testing.T, err error, function string, status Status, needle string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("want %s from %s, got %v", status, function, err)
	}
	if e.Function != function || e.Status != status || !errors.Is(err, status) {
		t.Fatalf("want %s from %s, got %v", status, function, err)
	}
	if !strings.Contains(e.Message, needle) {
		t.Fatalf("%s: message %q does not contain %q", function, e.Message, needle)
	}
}

func crateVersion(t *testing.T) string {
	t.Helper()
	file, err := os.Open(filepath.Join("..", "Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(scanner.Text(), `version = "`); ok {
			return strings.TrimSuffix(rest, `"`)
		}
	}
	t.Fatal("Cargo.toml has no package version")
	return ""
}

func TestVersionAndABI(t *testing.T) {
	lib := library(t)
	abi := lib.ABIVersion()
	if abi>>16 != ABIMajor || abi&0xffff < ABIMinor {
		t.Fatalf("ABI %d.%d", abi>>16, abi&0xffff)
	}
	if got, want := lib.Version(), crateVersion(t); got != want {
		t.Errorf("version %q, Cargo.toml says %q", got, want)
	}
	if _, err := Open("libmsime_engine.dylib"); err == nil || !strings.Contains(err.Error(), "not absolute") {
		t.Errorf("a relative path was accepted: %v", err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing.dylib")); err == nil {
		t.Error("a missing library was loaded")
	}
}

// The library writes back struct_size as min(caller size, its own size): handing it a larger buffer proves its sizeof equals the Go mirror's, and the fields read back at the expected offsets.
func TestStructSizeRoundTripsThroughTheLibrary(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "ni")

	type largerState struct {
		cState
		tail [24]byte
	}
	type largerResult struct {
		cResult
		tail [24]byte
	}
	type largerCandidate struct {
		cCandidate
		tail [24]byte
	}
	var bigState largerState
	var bigResult largerResult
	var bigCandidate largerCandidate
	for i := range 24 {
		bigState.tail[i], bigResult.tail[i], bigCandidate.tail[i] = 0xAA, 0xAA, 0xAA
	}
	bigState.structSize = uint32(unsafe.Sizeof(bigState))
	bigResult.structSize = uint32(unsafe.Sizeof(bigResult))
	bigCandidate.structSize = uint32(unsafe.Sizeof(bigCandidate))
	var st State
	var commit Result
	var row Candidate
	err := s.do("round trip", func(handle uintptr) int32 {
		if status := s.lib.stateGet(handle, &bigState.cState); status != 0 {
			return status
		}
		st = bigState.cState.goValue()
		if status := s.lib.candidateGet(handle, st.Revision, 0, &bigCandidate.cCandidate); status != 0 {
			return status
		}
		row = bigCandidate.cCandidate.goValue()
		if status := s.lib.keyChar(handle, 'h', 0, &bigResult.cResult); status != 0 {
			return status
		}
		commit = bigResult.cResult.goValue()
		return 0
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string][2]uintptr{
		"msime_engine_state":     {uintptr(bigState.structSize), unsafe.Sizeof(cState{})},
		"msime_engine_candidate": {uintptr(bigCandidate.structSize), unsafe.Sizeof(cCandidate{})},
		"msime_engine_result":    {uintptr(bigResult.structSize), unsafe.Sizeof(cResult{})},
	} {
		if got[0] != got[1] {
			t.Errorf("the library wrote %d bytes of %s, the Go mirror is %d", got[0], name, got[1])
		}
	}
	if bigState.tail != [24]byte{} || bigResult.tail != [24]byte{} || bigCandidate.tail != [24]byte{} {
		t.Error("the library did not zero the bytes past its own struct")
	}
	if st.EditingText != "ni" || st.CaretByte != 2 || st.Scheme != SchemeQuanpin || st.CandidateCount == 0 {
		t.Errorf("state %+v", st)
	}
	if row.Word != "你" || row.Index != 0 || row.Code != "ni" {
		t.Errorf("first candidate of ni: %+v", row)
	}
	if !commit.Handled || commit.HasCommit || commit.Revision == st.Revision {
		t.Errorf("result of h: %+v", commit)
	}

	// A struct smaller than the ABI 1.0 layout is refused and left alone.
	small := newState()
	small.structSize = 8
	small.revision = 77
	err = s.do("msime_engine_state_get", func(handle uintptr) int32 { return s.lib.stateGet(handle, &small) })
	wantStatus(t, err, "msime_engine_state_get", StatusInvalidArgument, "struct_size")
	if small.revision != 77 {
		t.Error("the library wrote into a too-small state")
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	paths := f.paths.c(&pinner)
	paths.structSize = 4
	err = f.lib.call("msime_engine_reset_learning", func() int32 { return f.lib.resetLearning(&paths) })
	wantStatus(t, err, "msime_engine_reset_learning", StatusInvalidArgument, "struct_size")
}

func TestPrepareRuntime(t *testing.T) {
	f := newFixture(t)
	if want := filepath.Join(f.paths.UserData, "dictionaries", "fixture"); f.paths.Dictionaries != want {
		t.Errorf("generation %q, want %q", f.paths.Dictionaries, want)
	}
	// The same id again only replays the journal; Dictionaries is not read.
	paths := f.paths
	paths.Dictionaries = "not read"
	again, err := f.lib.PrepareRuntime(paths, "fixture")
	if err != nil || again != f.paths.Dictionaries {
		t.Errorf("second prepare: %q, %v", again, err)
	}
	_, err = f.lib.PrepareRuntime(paths, "dict-v2.0.39")
	wantStatus(t, err, "msime_engine_prepare_runtime", StatusInvalidArgument, "")
}

// Korean needs no data: PrepareRuntimeFor on an empty resources directory, a Korean-only session, and ResetLearningFor that only clears the journal.
func TestPrepareRuntimeForOnlyTheSchemesData(t *testing.T) {
	lib := library(t)
	root := t.TempDir()
	t.Cleanup(func() {
		if err := lib.CloseDatabases(); err != nil {
			t.Error(err)
		}
	})
	paths := Paths{Resources: filepath.Join(root, "resources"), UserData: filepath.Join(root, "user"), Cache: filepath.Join(root, "cache")}
	if err := os.Mkdir(paths.Resources, 0o755); err != nil {
		t.Fatal(err)
	}
	korean := Schemes(SchemeKorean)
	dictionaries, err := lib.PrepareRuntimeFor(paths, "korean", korean)
	if err != nil {
		t.Fatal(err)
	}
	paths.Dictionaries = dictionaries
	for _, name := range []string{"msime-pinyin.db", "msime-english.db"} {
		if _, err := os.Stat(filepath.Join(dictionaries, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is in a Korean-only generation: %v", name, err)
		}
	}
	s, err := lib.NewSession(Options{Paths: paths, Scheme: "korean", EnabledSchemes: []string{"korean"}})
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(t, s, "dkssud")
	result, err := s.Command(CommandCommitRaw)
	if err != nil || result.Commit != "녕" {
		t.Errorf("commit %+v, %v", result, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lib.ResetLearningFor(paths, korean); err != nil {
		t.Error(err)
	}
	wantStatus(t, lib.ResetLearningFor(paths, 0), "msime_engine_reset_learning_for", StatusInvalidArgument, "")
	_, err = lib.PrepareRuntimeFor(paths, "other", 1<<15)
	wantStatus(t, err, "msime_engine_prepare_runtime_for", StatusInvalidArgument, "bit 15")
	_, err = lib.PrepareRuntimeFor(paths, "other", korean|Schemes(SchemeQuanpin))
	wantStatus(t, err, "msime_engine_prepare_runtime_for", StatusFailed, "")
}

func TestTypingPinyinSelectsAndCommits(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "nihao")
	st := state(t, s)
	if st.EditingText != "nihao" || st.Preedit != "ni'hao" || st.CaretByte != 5 || st.LocalMode != LocalModeNone || st.Scheme != SchemeQuanpin {
		t.Fatalf("state %+v", st)
	}
	rows := words(t, s)
	if len(rows) < 2 || rows[0] != "你好" || !slices.Contains(rows, "拟好") {
		t.Fatalf("candidates of nihao: %v", rows)
	}
	first, err := s.Candidate(st.Revision, 0)
	if err != nil {
		t.Fatal(err)
	}
	if first.Code != "ni'hao" || first.Source != SourceDatabase || first.Flags&CandidateAnswersKey == 0 {
		t.Errorf("first candidate %+v", first)
	}
	_, err = s.Candidate(st.Revision, st.CandidateCount)
	wantStatus(t, err, "msime_engine_candidate_get", StatusInvalidArgument, "out of range")
	_, err = s.Candidate(st.Revision+1, 0)
	wantStatus(t, err, "msime_engine_candidate_get", StatusStale, "stale")
	// A stale revision is StatusStale whatever range is asked for, including one past the end or of no rows.
	for _, page := range [][2]uint32{{0, st.CandidateCount}, {st.CandidateCount, 5}, {0, 0}} {
		_, err = s.Candidates(st.Revision+1, page[0], page[1])
		wantStatus(t, err, "msime_engine_candidate_get", StatusStale, "stale")
	}
	_, err = s.Select(st.Revision+1, 0)
	wantStatus(t, err, "msime_engine_select", StatusStale, "stale")
	if state(t, s).Revision != st.Revision {
		t.Fatal("a refused select changed the revision")
	}

	result, err := s.Select(st.Revision, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Handled || !result.HasCommit || result.Commit != "你好" || result.DiagnosticCode != 0 || result.Revision == st.Revision {
		t.Fatalf("select %+v", result)
	}
	after := state(t, s)
	if after.EditingText != "" || after.Revision != result.Revision {
		t.Errorf("after select %+v", after)
	}
}

// The C example: a sentence the fixture does not have, selected and learned into the personal dictionary.
func TestASelectedSentenceIsLearned(t *testing.T) {
	f := newFixture(t)
	s, err := f.lib.NewSession(f.options())
	if err != nil {
		t.Fatal(err)
	}
	typeKeys(t, s, "nihaoshijie")
	st := state(t, s)
	if st.Preedit != "ni'hao'shi'jie" {
		t.Fatalf("preedit %q", st.Preedit)
	}
	first, err := s.Candidate(st.Revision, 0)
	if err != nil || first.Word != "你好世界" {
		t.Fatalf("first %+v, %v", first, err)
	}
	result, err := s.Select(st.Revision, 0)
	if err != nil || result.Commit != "你好世界" {
		t.Fatalf("select %+v, %v", result, err)
	}
	if err := f.lib.FlushLearning(0); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	page, err := f.lib.UserDictList(f.paths, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(page.Entries, func(e Entry) bool { return e.Value == "你好世界" }) {
		t.Errorf("the sentence was not learned: %+v", page)
	}
}

func TestPunctuation(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "nihao")
	result, err := s.KeyPunct(',')
	if err != nil || !result.Handled || result.Commit != "你好，" {
		t.Fatalf("punctuation %+v, %v", result, err)
	}
	_, err = s.KeyPunct('a')
	wantStatus(t, err, "msime_engine_key_punct", StatusInvalidArgument, "punctuation")
	// With Chinese punctuation off the key is the host's.
	if err := s.SetInt(OptionChinesePunct, 0); err != nil {
		t.Fatal(err)
	}
	result, err = s.KeyPunct(',')
	if err != nil || result.Handled || result.HasCommit {
		t.Errorf("punctuation off %+v, %v", result, err)
	}
}

func TestCommands(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "ni")
	if _, err := s.Command(CommandBackspace); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s).EditingText; got != "n" {
		t.Fatalf("after backspace %q", got)
	}
	result, err := s.Command(CommandCommitRaw)
	if err != nil || result.Commit != "n" {
		t.Fatalf("commit raw %+v, %v", result, err)
	}
	typeKeys(t, s, "qwz")
	result, err = s.Command(CommandCommitRawWithoutLearning)
	if err != nil || result.Commit != "qwz" {
		t.Fatalf("commit raw without learning %+v, %v", result, err)
	}
	typeKeys(t, s, "nihao")
	result, err = s.Command(CommandCommitCandidate)
	if err != nil || result.Commit != "你好" {
		t.Fatalf("commit candidate %+v, %v", result, err)
	}
	typeKeys(t, s, "ni")
	if _, err := s.Command(CommandCancel); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s); got.EditingText != "" || got.CandidateCount != 0 {
		t.Errorf("after cancel %+v", got)
	}
	_, err = s.Command(99)
	wantStatus(t, err, "msime_engine_command", StatusUnsupported, "unknown command 99")
	// A Shift letter opens a local mode (U is Unicode, on by default).
	result, err = s.KeyChar('U', KeyShiftOnly)
	if err != nil || !result.Handled {
		t.Fatalf("shift U %+v, %v", result, err)
	}
	if got := state(t, s).LocalMode; got != LocalModeUnicode {
		t.Errorf("local mode %d after Shift+U", got)
	}
}

func TestSelectionVariants(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	commitWith := func(do func(revision uint64) (Result, error)) Result {
		t.Helper()
		typeKeys(t, s, "nihao")
		result, err := do(state(t, s).Revision)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := commitWith(func(r uint64) (Result, error) { return s.SelectEdge(r, 0, EdgeLastHan) }); got.Commit != "好" {
		t.Errorf("last Han %+v", got)
	}
	if got := commitWith(func(r uint64) (Result, error) { return s.SelectEdge(r, 0, EdgeFirstHan) }); got.Commit != "你" {
		t.Errorf("first Han %+v", got)
	}
	if got := commitWith(func(r uint64) (Result, error) { return s.Finish(r, 0) }); got.Commit != "你好" {
		t.Errorf("finish %+v", got)
	}
	_, err := s.SelectEdge(state(t, s).Revision, 0, 7)
	wantStatus(t, err, "msime_engine_select_edge", StatusInvalidArgument, "unknown edge 7")

	typeKeys(t, s, "nihao")
	rows := words(t, s)
	result, err := s.CandidateKey('2')
	if err != nil || !result.Handled || result.Commit != rows[1] || result.Revision != state(t, s).Revision {
		t.Errorf("candidate key 2 %+v, %v (rows %v)", result, err, rows)
	}
	result, err = s.CandidateKey('1')
	if err != nil || result.Handled || result.HasCommit {
		t.Errorf("candidate key without composition %+v, %v", result, err)
	}
	_, err = s.CandidateKey('a')
	wantStatus(t, err, "msime_engine_candidate_key", StatusInvalidArgument, "digit")
}

func TestPerCandidateLearning(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "nihao")
	index := indexOf(t, s, "拟好")
	revision := state(t, s).Revision
	result, err := s.FixPosition(revision, index, 9)
	if err != nil || result.Handled {
		t.Fatalf("slot 9 %+v, %v", result, err)
	}
	result, err = s.FixPosition(result.Revision, index, 1)
	if err != nil || !result.Handled || result.HasCommit {
		t.Fatalf("fix %+v, %v", result, err)
	}
	fixed := indexOf(t, s, "拟好")
	row, err := s.Candidate(state(t, s).Revision, fixed)
	if err != nil || row.FixedPosition != 1 {
		t.Fatalf("fixed row %+v, %v", row, err)
	}
	result, err = s.ClearPosition(state(t, s).Revision, fixed)
	if err != nil || !result.Handled {
		t.Fatalf("clear %+v, %v", result, err)
	}
	row, err = s.Candidate(state(t, s).Revision, indexOf(t, s, "拟好"))
	if err != nil || row.FixedPosition != 0 {
		t.Fatalf("cleared row %+v, %v", row, err)
	}
	result, err = s.Pin(state(t, s).Revision, indexOf(t, s, "拟好"))
	if err != nil || !result.Handled || result.HasCommit {
		t.Fatalf("pin %+v, %v", result, err)
	}
	result, err = s.Remove(state(t, s).Revision, indexOf(t, s, "拟好"))
	if err != nil || !result.Handled || result.HasCommit {
		t.Fatalf("remove %+v, %v", result, err)
	}
	if rows := words(t, s); slices.Contains(rows, "拟好") {
		t.Errorf("a removed row is still offered: %v", rows)
	}
}

func TestExpandCandidates(t *testing.T) {
	// The fixture's n has five single-syllable rows, fewer than the 24 a single letter shows at first (INITIAL_CANDIDATE_LIMIT in crates/engine/src/quanpin/dictionary.rs), so it holds nothing back.
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "n")
	before := state(t, s)
	grew, err := s.ExpandCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if after := state(t, s); grew || after.Revision != before.Revision || after.CandidateCount != before.CandidateCount {
		t.Errorf("nothing to expand, but grew %v and %+v -> %+v", grew, before, after)
	}

	// Thirty more rows under ni make n hold rows back until it is expanded.
	var rows []string
	for i := range 30 {
		rows = append(rows, fmt.Sprintf("('ni', 'n', '%c', %d)", rune(0x4E00+i), 100-i))
	}
	f = newFixtureWith(t, "INSERT INTO tbl_1_n VALUES"+strings.Join(rows, ", ")+";")
	s = f.session(t)
	typeKeys(t, s, "n")
	before = state(t, s)
	grew, err = s.ExpandCandidates()
	if err != nil {
		t.Fatal(err)
	}
	after := state(t, s)
	if !grew || after.Revision == before.Revision || after.CandidateCount <= before.CandidateCount {
		t.Errorf("rows held back, but grew %v and %+v -> %+v", grew, before, after)
	}
	if !slices.Contains(words(t, s), string(rune(0x4E00+29))) {
		t.Errorf("the lightest row is not offered after expanding: %v", words(t, s))
	}
	grew, err = s.ExpandCandidates()
	if err != nil || grew {
		t.Errorf("a second expand grew %v, %v", grew, err)
	}
}

func TestStateJSON(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "nihao")
	raw, err := s.StateJSON()
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Revision    uint64 `json:"revision"`
		EditingText string `json:"editing_text"`
		Candidates  []struct {
			Word string `json:"word"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.EditingText != "nihao" || len(snapshot.Candidates) == 0 || snapshot.Candidates[0].Word != "你好" || snapshot.Revision != state(t, s).Revision {
		t.Errorf("state JSON %s", raw)
	}
}

func TestSessionOptions(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	for _, step := range []struct {
		name string
		err  error
	}{
		{"first page rows", s.SetInt(OptionFirstPageRows, 9)},
		{"frequency mode", s.SetInt(OptionFrequencyMode, int64(FrequencyPin))},
		{"trigger count", s.SetInt(OptionFrequencyTriggerCount, 10)},
		{"wubi mixed pinyin", s.SetInt(OptionWubiMixedPinyin, 1)},
		{"rescoring context", s.SetString(OptionRescoringContext, "你好")},
		{"reset context", s.ResetContext()},
	} {
		if step.err != nil {
			t.Errorf("%s: %v", step.name, step.err)
		}
	}
	wantStatus(t, s.SetInt(999, 1), "msime_engine_set_int", StatusUnsupported, "unknown option 999")
	wantStatus(t, s.SetInt(OptionHelpcodeSchema, 1), "msime_engine_set_int", StatusInvalidArgument, "takes a string")
	wantStatus(t, s.SetInt(OptionChinesePunct, 2), "msime_engine_set_int", StatusInvalidArgument, "0 or 1")
	wantStatus(t, s.SetString(OptionDedicatedEnglish, "x"), "msime_engine_set_string", StatusInvalidArgument, "takes an integer")
	wantStatus(t, s.SetString(999, "x"), "msime_engine_set_string", StatusUnsupported, "unknown option 999")
	wantStatus(t, s.SwitchScheme(42), "msime_engine_switch_scheme", StatusInvalidArgument, "unknown scheme 42")

	if err := s.SwitchScheme(SchemeShuangpin); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s).Scheme; got != SchemeShuangpin {
		t.Errorf("scheme %d after switching to shuangpin", got)
	}
	if err := s.SwitchScheme(SchemeQuanpin); err != nil {
		t.Fatal(err)
	}
	typeKeys(t, s, "nihao")
	if err := s.SetCaret(2); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s).CaretByte; got != 2 {
		t.Errorf("caret %d after SetCaret(2)", got)
	}
	if err := s.SetCaret(CaretEnd); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s).CaretByte; got != 5 {
		t.Errorf("caret %d after SetCaret(CaretEnd)", got)
	}
	if err := s.SetInt(OptionDedicatedEnglish, 1); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s); got.Flags&StateDedicatedEnglish == 0 || got.EditingText != "" {
		t.Errorf("dedicated English state %+v", got)
	}

	for _, bad := range []struct {
		options []byte
		needle  string
	}{
		{[]byte("{"), "options:"},
		{[]byte(`{"version":2,"paths":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/d"}}`), "version 2"},
	} {
		_, err := f.lib.NewSessionJSON(bad.options)
		wantStatus(t, err, "msime_engine_session_new", StatusInvalidArgument, bad.needle)
	}
	options := f.options()
	options.LocalModes = &LocalModesOptions{Unicode: new(false), Expression: new(true)}
	options.Frequency = &FrequencyOptions{Mode: "linear", TriggerCount: new(uint32(2)), LinearStep: new(uint32(3))}
	typed := openSession(t, f.lib, options)
	if _, err := typed.KeyChar('V', KeyShiftOnly); err != nil {
		t.Fatal(err)
	}
	if got := state(t, typed).LocalMode; got != LocalModeExpression {
		t.Errorf("local mode %d after Shift+V with expression on", got)
	}
	options = f.options()
	options.EnabledSchemes = []string{}
	_, err := f.lib.NewSession(options)
	wantStatus(t, err, "msime_engine_session_new", StatusInvalidArgument, "not enabled")
	options = f.options()
	options.FirstPageRows = new(uint32(0))
	_, err = f.lib.NewSession(options)
	wantStatus(t, err, "msime_engine_session_new", StatusInvalidArgument, "first_page_rows")
	options = f.options()
	options.Paths.Cache = "relative/cache"
	_, err = f.lib.NewSession(options)
	wantStatus(t, err, "msime_engine_session_new", StatusInvalidArgument, "")
}

func TestUserDictionary(t *testing.T) {
	f := newFixture(t)
	lib := f.lib
	normalized, err := lib.UserDictValidate(Entry{Kind: "pinyin", Key: "NI HAO", Value: "你好"})
	if err != nil || normalized != (Entry{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 100000}) {
		t.Errorf("validate %+v, %v", normalized, err)
	}
	normalized, err = lib.UserDictValidate(Entry{Kind: "english", Key: "Dont", Value: "don't", Weight: 7})
	if err != nil || normalized != (Entry{Kind: "english", Key: "dont", Value: "don't", Weight: 7}) {
		t.Errorf("validate %+v, %v", normalized, err)
	}
	_, err = lib.UserDictValidate(Entry{Kind: "pinyin", Key: "nh", Value: "你好"})
	wantStatus(t, err, "msime_engine_user_dict_validate", StatusInvalidArgument, "complete pinyin syllables")
	_, err = lib.UserDictValidate(Entry{Kind: "emoji", Key: "ni", Value: "你"})
	wantStatus(t, err, "msime_engine_user_dict_validate", StatusInvalidArgument, "entry:")

	add := UserDictEdit{Replacement: &Entry{Kind: "pinyin", Key: "ni'hao", Value: "妮好"}, RequestID: "add-1"}
	s, err := lib.NewSession(f.options())
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, lib.UserDictEdit(f.paths, add), "msime_engine_user_dict_edit", StatusBusy, "")
	wantStatus(t, lib.ResetLearning(f.paths), "msime_engine_reset_learning", StatusBusy, "")
	// Listing is read-only and works with a session open.
	if _, err := lib.UserDictList(f.paths, 0, 0, UserDictIncludeLearned); err != nil {
		t.Error(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	if err := lib.UserDictEdit(f.paths, add); err != nil {
		t.Fatal(err)
	}
	page, err := lib.UserDictList(f.paths, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 1 || page.HasMore || page.Entries[0].Value != "妮好" || page.Entries[0].Kind != "pinyin" || page.Entries[0].Key != "ni'hao" {
		t.Fatalf("after add %+v", page)
	}
	_, err = lib.UserDictList(f.paths, 0, 0, 0x80)
	wantStatus(t, err, "msime_engine_user_dict_list", StatusUnsupported, "unknown list flags")

	listed := page.Entries[0]
	if err := lib.UserDictEdit(f.paths, UserDictEdit{Previous: &listed, RequestID: "delete-1"}); err != nil {
		t.Fatal(err)
	}
	if page, err := lib.UserDictList(f.paths, 0, 0, 0); err != nil || len(page.Entries) != 0 {
		t.Fatalf("after delete %+v, %v", page, err)
	}

	if err := lib.UserDictEdit(f.paths, UserDictEdit{Replacement: &Entry{Kind: "pinyin", Key: "ni'hao", Value: "妮好"}, RequestID: "add-2"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.ResetLearning(f.paths); err != nil {
		t.Fatal(err)
	}
	if page, err := lib.UserDictList(f.paths, 0, 0, 0); err != nil || len(page.Entries) != 0 {
		t.Errorf("after reset %+v, %v", page, err)
	}
}

func TestProcessLevelCalls(t *testing.T) {
	lib := library(t)
	if err := lib.FlushLearning(0); err != nil {
		t.Error(err)
	}
	if err := lib.ReleaseCaches(); err != nil {
		t.Error(err)
	}
	if err := lib.CloseDatabases(); err != nil {
		t.Error(err)
	}
	wantStatus(t, lib.FlushLearning(0x80), "msime_engine_flush_learning", StatusUnsupported, "unknown flush flags 0x80")
	wantStatus(t, lib.PreloadModel(9, "", nil), "msime_engine_preload_model", StatusUnsupported, "unknown model kind 9")
	path := filepath.Join(t.TempDir(), "msime-japanese.dat")
	wantStatus(t, lib.PreloadModel(ModelJapanese, path, make([]byte, 16)), "msime_engine_preload_model", StatusInvalidArgument, "not a valid model")
	wantStatus(t, lib.PreloadModel(ModelJapanese, "relative.dat", nil), "msime_engine_preload_model", StatusInvalidArgument, "absolute")
	if err := lib.PreloadModel(ModelJapanese, path, nil); err != nil {
		t.Errorf("withdrawing a model: %v", err)
	}
	// Stopping the writer thread leaves the library usable; the next learning starts it again.
	if err := lib.FlushLearning(FlushStopThread); err != nil {
		t.Error(err)
	}
}

// msime_engine_last_error is thread-local: each goroutine must read the message of its own failing call even while goroutines move between OS threads.
func TestLastErrorBelongsToTheFailingCall(t *testing.T) {
	lib := library(t)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for worker := range 16 {
		wg.Go(func() {
			flags := FlushFlags(0x100 << worker)
			want := fmt.Sprintf("unknown flush flags %#x", uint32(flags))
			for range 200 {
				err := lib.FlushLearning(flags)
				var e *Error
				if !errors.As(err, &e) || e.Message != want {
					errs <- fmt.Errorf("worker %d: want %q, got %v", worker, want, err)
					return
				}
				if err := lib.ReleaseCaches(); err != nil {
					errs <- err
					return
				}
				runtime.Gosched()
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestBadArgumentsCarryTheLastError(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	_, err := s.KeyChar(0xE4, 0)
	wantStatus(t, err, "msime_engine_key_char", StatusInvalidArgument, "key_char takes one printable ASCII character or Tab")
	if got := err.Error(); got != "msime_engine_key_char: invalid argument (1): key_char takes one printable ASCII character or Tab" {
		t.Errorf("error text %q", got)
	}
	_, err = s.KeyChar('a', 0x80)
	wantStatus(t, err, "msime_engine_key_char", StatusUnsupported, "unknown key flags 0x80")
	// The session is untouched by refused calls.
	if got := state(t, s); got.EditingText != "" {
		t.Errorf("state after refused keys %+v", got)
	}
}

func TestSessionIsSafeAcrossGoroutines(t *testing.T) {
	f := newFixture(t)
	s := f.session(t)
	typeKeys(t, s, "ni")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for worker := range 8 {
		wg.Go(func() {
			for range 50 {
				var err error
				switch worker % 4 {
				case 0:
					_, err = s.State()
				case 1:
					_, err = s.StateJSON()
				case 2:
					var st State
					if st, err = s.State(); err == nil {
						_, err = s.Candidates(st.Revision, 0, 5)
						if errors.Is(err, StatusStale) {
							err = nil
						}
					}
				case 3:
					if _, err = s.KeyChar('n', 0); err == nil {
						_, err = s.Command(CommandBackspace)
					}
				}
				if err != nil {
					errs <- fmt.Errorf("worker %d: %w", worker, err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := state(t, s).EditingText; got != "ni" {
		t.Errorf("editing text %q after balanced keys and backspaces", got)
	}
}

func TestCloseIsFinal(t *testing.T) {
	f := newFixture(t)
	s, err := f.lib.NewSession(f.options())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second close: %v", err)
	}
	if _, err := s.KeyChar('n', 0); !errors.Is(err, ErrClosed) {
		t.Errorf("key after close: %v", err)
	}
}

// Engine warnings reach the Go handler without the "msime: " prefix until the handler is removed. The log is process-wide, so only this test's own line is counted.
func TestLogCallback(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	var lines []string
	handler := func(message string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, message)
	}
	ours := func() int {
		mu.Lock()
		defer mu.Unlock()
		count := 0
		for _, line := range lines {
			if strings.HasPrefix(line, "user dictionary journal is not a database") {
				count++
			}
		}
		return count
	}
	corruptJournalAndPrepare := func() {
		t.Helper()
		if err := os.WriteFile(filepath.Join(f.paths.UserData, "msime_user.db"), []byte("not a database"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := f.lib.PrepareRuntime(f.paths, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.lib.SetLogCallback(handler); err != nil {
		t.Fatal(err)
	}
	// Replacing the handler with another registration keeps delivering to the latest one.
	if err := f.lib.SetLogCallback(handler); err != nil {
		t.Fatal(err)
	}
	corruptJournalAndPrepare()
	if err := f.lib.SetLogCallback(nil); err != nil {
		t.Fatal(err)
	}
	if got := ours(); got != 1 {
		t.Fatalf("%d journal warnings delivered, want 1: %q", got, lines)
	}
	mu.Lock()
	for _, line := range lines {
		if strings.HasPrefix(line, "msime: ") || strings.Contains(line, "\n") {
			t.Errorf("line %q is not a bare message", line)
		}
	}
	mu.Unlock()
	corruptJournalAndPrepare()
	if got := ours(); got != 1 {
		t.Errorf("the removed handler still received warnings: %d", got)
	}
}
