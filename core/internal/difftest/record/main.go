// Command record rebuilds the difftest corpus (testdata/difftest/recorded): it runs every test of the settings app's bridge-tagged test files with MSIME_HOST_BRIDGE pointing at cmd/msime-core-bridge in recorder mode, which forwards each call to the real msime-host-bridge and writes the exchange down, turns each recorded bridge process into a fixture, and adds a session of calls generated from dispatch.describe (difftest.FuzzCalls). From the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go run ./core/internal/difftest/record
//
// Each test runs alone, from a test binary built once per package, with HOME and TMPDIR in fresh directories of its own, the MSIME_ variables cleared and the proxies pointed at a closed local port, so nothing it does reaches the user's files or the network. A fixture is named <package>.<Test>.<n>, n counting the bridges the test opened in the order they started. Every test, and the generated session, is recorded twice, and the command fails without writing anything when the two recordings give different fixtures: a fixture that does not repeat would make the replay compare whatever one run happened to do. Recording the same tree twice writes the same files.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"msime/core/internal/difftest"
)

// settingsApp is the module whose bridge-tagged tests make the corpus.
const settingsApp = "apps/settings-nsgo"

type test struct {
	pkg  string // directory relative to settingsApp
	id   string // the package part of fixture names
	name string
}

func main() {
	rust := flag.String("rust", os.Getenv("MSIME_HOST_BRIDGE"), "absolute path of msime-host-bridge built with --features dispatch-test")
	out := flag.String("out", "", "corpus directory (default testdata/difftest/recorded below the repository root)")
	parallel := flag.Int("parallel", 4, "tests recorded at the same time")
	only := flag.String("run", "", "record only the tests whose <package>.<Test> matches this regular expression, and keep the other fixtures")
	seed := flag.Uint64("seed", 1, "seed of the generated session")
	keep := flag.Bool("keep", false, "keep the work directory with the raw sessions")
	flag.Parse()
	if err := run(*rust, *out, *parallel, *only, *seed, *keep); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}

func run(rust, out string, parallel int, only string, seed uint64, keep bool) error {
	if rust == "" || !filepath.IsAbs(rust) {
		return errors.New("-rust (or MSIME_HOST_BRIDGE) must be the absolute path of msime-host-bridge")
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	repo, err := difftest.RepoRoot(wd)
	if err != nil {
		return err
	}
	if out == "" {
		out = filepath.Join(repo, difftest.CorpusDir)
	}
	var filter *regexp.Regexp
	if only != "" {
		if filter, err = regexp.Compile(only); err != nil {
			return err
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "difftest-record")
	if err != nil {
		return err
	}
	if keep {
		fmt.Println("work directory:", work)
	} else {
		defer os.RemoveAll(work)
	}

	bridge := filepath.Join(work, "msime-core-bridge")
	if err := goCmd(repo, "build", "-o", bridge, "./cmd/msime-core-bridge"); err != nil {
		return err
	}
	tests, err := bridgeTests(filepath.Join(repo, settingsApp))
	if err != nil {
		return err
	}
	var chosen []test
	for _, t := range tests {
		if filter == nil || filter.MatchString(t.id+"."+t.name) {
			chosen = append(chosen, t)
		}
	}
	if len(chosen) == 0 {
		return errors.New("no bridge-tagged test matched")
	}
	bins := map[string]string{}
	for _, t := range chosen {
		if _, ok := bins[t.pkg]; ok {
			continue
		}
		bin := filepath.Join(work, "bin", t.id+".test")
		if err := goCmd(filepath.Join(repo, settingsApp), "test", "-c", "-tags", "bridge", "-o", bin, "./"+t.pkg); err != nil {
			return err
		}
		bins[t.pkg] = bin
	}

	// Record every test twice.
	opts := difftest.ConvertOptions{Repo: repo, Forbidden: []string{home}, Platform: runtime.GOOS}
	type result struct {
		t        test
		fixtures [recordings]map[string][]byte
		errs     [recordings]error
	}
	results := make([]result, len(chosen))
	sem := make(chan struct{}, max(parallel, 1))
	var wg sync.WaitGroup
	for i, t := range chosen {
		results[i].t = t
		for n := range recordings {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				raw, err := recordTest(work, bins[t.pkg], filepath.Join(repo, settingsApp, t.pkg), bridge, rust, t, n)
				if err == nil {
					results[i].fixtures[n], err = convertTest(raw, t, opts)
				}
				results[i].errs[n] = err
			}()
		}
	}
	wg.Wait()
	var errs []error
	fixtures := map[string][]byte{}
	for _, r := range results {
		failed := false
		for n, err := range r.errs {
			if err != nil {
				errs = append(errs, fmt.Errorf("%s.%s, recording %d: %w", r.t.id, r.t.name, n+1, err))
				failed = true
			}
		}
		if failed {
			continue
		}
		if err := sameFixtures(r.fixtures); err != nil {
			errs = append(errs, fmt.Errorf("%s.%s: %w", r.t.id, r.t.name, err))
			continue
		}
		maps.Copy(fixtures, r.fixtures[0])
	}

	if filter == nil || filter.MatchString("fuzz.describe") {
		var got [recordings]map[string][]byte
		calls := 0
		for n := range recordings {
			var err error
			if got[n], calls, err = recordFuzz(work, bridge, rust, seed, n, opts); err != nil {
				return fmt.Errorf("fuzz.describe, recording %d: %w", n+1, err)
			}
		}
		if err := sameFixtures(got); err != nil {
			errs = append(errs, fmt.Errorf("fuzz.describe: %w", err))
		} else {
			maps.Copy(fixtures, got[0])
			fmt.Printf("fuzz.describe.1: %d generated calls\n", calls)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if filter == nil {
		old, err := filepath.Glob(filepath.Join(out, "*.jsonl"))
		if err != nil {
			return err
		}
		for _, f := range old {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	names := make([]string, 0, len(fixtures))
	for n := range fixtures {
		names = append(names, n)
	}
	sort.Strings(names)
	steps := 0
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(out, n+".jsonl"), fixtures[n], 0o644); err != nil {
			return err
		}
		steps += bytes.Count(fixtures[n], []byte(`{"step":`))
	}
	fmt.Printf("recorded %d tests into %d sessions, %d steps, in %s\n", len(chosen), len(names), steps, out)
	return nil
}

// goCmd runs the go command in dir with the caller's environment.
func goCmd(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if outb, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, outb)
	}
	return nil
}

// bridgeTests lists the top-level tests of the test files under root whose build constraint holds with the bridge tag, by package directory and name.
func bridgeTests(root string) ([]test, error) {
	var out []test
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		if !bridgeOnly(f) {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		id := strings.ReplaceAll(strings.TrimPrefix(rel, "internal/"), "/", ".")
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || len(fn.Type.Params.List) != 1 {
				continue
			}
			out = append(out, test{pkg: rel, id: id, name: fn.Name.Name})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].id != out[j].id {
			return out[i].id < out[j].id
		}
		return out[i].name < out[j].name
	})
	return out, err
}

// bridgeOnly reports whether the file's //go:build line holds with the bridge tag and fails without it.
func bridgeOnly(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			expr, err := constraint.Parse(c.Text)
			if err != nil {
				return false
			}
			with := expr.Eval(func(tag string) bool { return tag == "bridge" })
			without := expr.Eval(func(string) bool { return false })
			return with && !without
		}
	}
	return false
}

// recordings is how many times each test is recorded; the fixtures of every recording must be the same.
const recordings = 2

// convertTest turns the raw sessions of one recording of t into fixtures by name.
func convertTest(rawDir string, t test, opts difftest.ConvertOptions) (map[string][]byte, error) {
	sessions, err := readRawDir(rawDir)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for n, raw := range sessions {
		name := fmt.Sprintf("%s.%s.%d", t.id, t.name, n+1)
		s, err := difftest.Convert(name, raw, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if out[name], err = s.Marshal(); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return out, nil
}

// sameFixtures reports how the recordings' fixtures differ: a session only one recording has, or the first line where a session's fixtures part.
func sameFixtures(got [recordings]map[string][]byte) error {
	names := map[string]bool{}
	for _, fs := range got {
		for name := range fs {
			names[name] = true
		}
	}
	sorted := slices.Sorted(maps.Keys(names))
	var errs []error
	for _, name := range sorted {
		first, ok := got[0][name]
		for n := 1; n < recordings; n++ {
			other, ok2 := got[n][name]
			switch {
			case !ok || !ok2:
				errs = append(errs, fmt.Errorf("%s: recorded by recording 1 %v, by recording %d %v", name, ok, n+1, ok2))
			case !bytes.Equal(first, other):
				a, b := bytes.Split(first, []byte("\n")), bytes.Split(other, []byte("\n"))
				i := 0
				for i < len(a) && i < len(b) && bytes.Equal(a[i], b[i]) {
					i++
				}
				line := func(ls [][]byte) string {
					if i >= len(ls) {
						return "(end)"
					}
					return clip(ls[i])
				}
				errs = append(errs, fmt.Errorf("%s does not repeat: line %d is %s in recording 1 and %s in recording %d", name, i+1, line(a), line(b), n+1))
			}
		}
	}
	return errors.Join(errs...)
}

func clip(b []byte) string {
	const max = 300
	if len(b) > max {
		return string(b[:max]) + "..."
	}
	return string(b)
}

// recordFuzz records the generated session once, as recording n, and returns its fixture and the number of generated calls.
func recordFuzz(work, bridge, rust string, seed uint64, n int, opts difftest.ConvertOptions) (map[string][]byte, int, error) {
	const name = "fuzz.describe.1"
	dir := filepath.Join(work, "runs", "fuzz", strconv.Itoa(n+1))
	raw := filepath.Join(dir, "raw")
	for _, d := range []string{filepath.Join(dir, "home"), filepath.Join(dir, "tmp"), raw} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, 0, err
		}
	}
	env := difftest.IsolatedEnv(os.Environ(), "HOME="+filepath.Join(dir, "home"), "TMPDIR="+filepath.Join(dir, "tmp"), "MSIME_CORE_BRIDGE_RUST="+rust, "MSIME_CORE_BRIDGE_RECORD="+raw)
	calls, err := difftest.RunCalls(difftest.Backend{Path: bridge}, env, dir, func(describe []byte) ([]difftest.Call, error) {
		return difftest.FuzzCalls(describe, seed)
	})
	if err != nil {
		return nil, 0, err
	}
	sessions, err := readRawDir(raw)
	if err != nil || len(sessions) != 1 {
		return nil, 0, fmt.Errorf("%d raw sessions: %v", len(sessions), err)
	}
	s, err := difftest.Convert(name, sessions[0], opts)
	if err != nil {
		return nil, 0, err
	}
	data, err := s.Marshal()
	if err != nil {
		return nil, 0, err
	}
	return map[string][]byte{name: data}, calls, nil
}

// recordTest runs one test from its package's test binary in pkgDir, with its own HOME and TMPDIR, through the recording bridge, as recording n, and returns the directory of its raw sessions.
func recordTest(work, bin, pkgDir, bridge, rust string, t test, n int) (string, error) {
	dir := filepath.Join(work, "runs", t.id+"."+t.name, strconv.Itoa(n+1))
	home, tmp, raw := filepath.Join(dir, "home"), filepath.Join(dir, "tmp"), filepath.Join(dir, "raw")
	for _, d := range []string{home, tmp, raw} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-test.run", "^"+regexp.QuoteMeta(t.name)+"$", "-test.count", "1")
	cmd.Dir = pkgDir
	cmd.Env = difftest.IsolatedEnv(os.Environ(), "HOME="+home, "TMPDIR="+tmp, "MSIME_HOST_BRIDGE="+bridge, "MSIME_CORE_BRIDGE_RUST="+rust, "MSIME_CORE_BRIDGE_RECORD="+raw)
	outb, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, outb)
	}
	if !bytes.Contains(outb, []byte("PASS")) {
		return "", fmt.Errorf("no PASS in the output\n%s", outb)
	}
	return raw, nil
}

// readRawDir reads the raw sessions in dir, in the order their bridges started.
func readRawDir(dir string) ([]*difftest.RawSession, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.raw.jsonl"))
	if err != nil {
		return nil, err
	}
	var out []*difftest.RawSession
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		r, err := difftest.ReadRaw(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(n), err)
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, nil
}
