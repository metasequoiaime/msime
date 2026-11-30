// Command p2corpus records the P2 differential corpus (testdata/difftest/p2/<goos>): scripted sessions per method family, driven through cmd/msime-core-bridge in recorder mode in front of msime-host-bridge, so the methods that move from crates/settings-host and the preference exports to Go have recorded Rust answers on every platform they run on, valid params and every invalid-params path of their registration, from fixed seeds. From the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go run ./core/internal/difftest/p2corpus -goos darwin -out testdata/difftest/p2/darwin
//	rbuild --pull testdata/difftest/p2/linux -- sh scripts/go-core-linux-docker.sh --oracle host-bridge -- go run ./core/internal/difftest/p2corpus -goos linux -out testdata/difftest/p2/linux
//
// A family is one file family_<name>.go of this package that registers itself in init (register), so a package adds a family without editing another's. It names the platforms it records on, the methods it covers on each (its manifest, <family>.methods.json) and its sessions, each a setup that writes the files of a fresh HOME and a script of calls; the sessions are written as <family>.<n>.jsonl in the order the family lists them. Every session runs with HOME and TMPDIR in fresh directories of its own, the MSIME_ variables cleared and the proxies pointed at a closed local port, so nothing reaches the user's files or the network; methods with system side effects are only called with params their registration refuses.
//
// Every session is recorded twice and the command fails without writing anything when the two recordings differ, or when a family's sessions do not call every method its manifest lists. Recording the same tree again writes the same files. Only the files of the families recorded are replaced: <family>.<n>.jsonl and <family>.methods.json in -out.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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

// family is a set of scripted sessions over the methods it covers.
type family struct {
	name string
	// goos lists the platforms the family records on.
	goos []string
	// methods are the methods the family's sessions cover on goos: its manifest there.
	methods func(goos string) []string
	// sessions are the family's sessions on goos, in fixture order.
	sessions func(goos string) []spec
}

// spec is one session: the environment and files it starts with and its calls.
type spec struct {
	// env is added to the bridge's environment. Values may name {{home}}, the session's HOME. A variable the recorder does not record (it records HOME, the XDG_ directories, APPDATA, LOCALAPPDATA and the MSIME_ variables), such as PATH, is written into the fixture's environment as given here, so the replay runs with it too.
	env map[string]string
	// setup writes the session's files below HOME before the bridge starts; the recorder seeds the fixture from them.
	setup func(sb *sandbox) error
	// run makes the calls.
	run func(s *session)
	// coreWrites are paths below HOME, slash-separated, that only the core writes while the session runs, through jobs that go on between calls. The recorder takes what changed in its roots between two calls for the caller's doing (cmd/msime-core-bridge record.go delta), so a job's writes would become deltas the replay applies beside the job; the driver drops the deltas at and below these paths.
	coreWrites []string
}

var families = map[string]family{}

// register adds a family; each family_<name>.go calls it from init.
func register(f family) {
	if _, dup := families[f.name]; dup {
		panic("p2corpus: family " + f.name + " is registered twice")
	}
	if !familyNameRe.MatchString(f.name) {
		panic("p2corpus: family name " + f.name + " is not lower_snake_case")
	}
	families[f.name] = f
}

var familyNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// recordings is how many times each session is recorded; every recording must give the same fixture.
const recordings = 2

func main() {
	rust := flag.String("rust", os.Getenv("MSIME_HOST_BRIDGE"), "absolute path of msime-host-bridge built with --features dispatch-test")
	goos := flag.String("goos", "", "the platform recorded, which must be the one this runs on (darwin, linux, windows)")
	out := flag.String("out", "", "corpus directory (default testdata/difftest/p2/<goos> below the repository root)")
	only := flag.String("family", "", "record only these families, comma-separated, and keep the other families' files")
	parallel := flag.Int("parallel", 4, "recordings made at the same time")
	keep := flag.Bool("keep", false, "keep the work directory with the raw sessions")
	flag.Parse()
	if err := run(*rust, *goos, *out, *only, *parallel, *keep); err != nil {
		fmt.Fprintln(os.Stderr, "p2corpus:", err)
		os.Exit(1)
	}
}

func run(rust, goos, out, only string, parallel int, keep bool) error {
	if rust == "" || !filepath.IsAbs(rust) {
		return errors.New("-rust (or MSIME_HOST_BRIDGE) must be the absolute path of msime-host-bridge")
	}
	if goos != runtime.GOOS {
		return fmt.Errorf("-goos %q: sessions are recorded on the platform they are for, and this is %s", goos, runtime.GOOS)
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
		out = filepath.Join(repo, difftest.P2CorpusDir, goos)
	} else if !filepath.IsAbs(out) {
		out = filepath.Join(wd, out)
	}
	chosen, err := chooseFamilies(goos, only)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "difftest-p2corpus")
	if err != nil {
		return err
	}
	if keep {
		fmt.Println("work directory:", work)
	} else {
		defer removeAll(work)
	}
	bridge := filepath.Join(work, "msime-core-bridge")
	cmd := exec.Command("go", "build", "-o", bridge, "./cmd/msime-core-bridge")
	cmd.Dir = repo
	if outb, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build ./cmd/msime-core-bridge: %w\n%s", err, outb)
	}
	describe, err := fetchDescribe(work, rust)
	if err != nil {
		return fmt.Errorf("dispatch.describe: %w", err)
	}
	var forbidden []string
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		forbidden = append(forbidden, home)
	}
	opts := difftest.ConvertOptions{Repo: repo, Forbidden: forbidden, Platform: goos}

	type job struct {
		fam  family
		n    int
		sp   spec
		got  [recordings][]byte
		errs [recordings]error
	}
	var jobs []*job
	for _, f := range chosen {
		for i, sp := range f.sessions(goos) {
			jobs = append(jobs, &job{fam: f, n: i + 1, sp: sp})
		}
	}
	sem := make(chan struct{}, max(parallel, 1))
	var wg sync.WaitGroup
	for _, j := range jobs {
		for r := range recordings {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				name := fmt.Sprintf("%s.%d", j.fam.name, j.n)
				j.got[r], j.errs[r] = recordSession(work, bridge, rust, name, r, j.sp, goos, describe, opts)
			}()
		}
	}
	wg.Wait()

	var errs []error
	fixtures := map[string]map[string][]byte{} // family -> session name -> fixture
	for _, j := range jobs {
		name := fmt.Sprintf("%s.%d", j.fam.name, j.n)
		failed := false
		for r, err := range j.errs {
			if err != nil {
				errs = append(errs, fmt.Errorf("%s, recording %d: %w", name, r+1, err))
				failed = true
			}
		}
		if failed {
			continue
		}
		if err := sameFixture(j.got); err != nil {
			errs = append(errs, fmt.Errorf("%s does not repeat: %w", name, err))
			continue
		}
		if fixtures[j.fam.name] == nil {
			fixtures[j.fam.name] = map[string][]byte{}
		}
		fixtures[j.fam.name][name] = j.got[0]
	}
	manifests := map[string][]byte{}
	for _, f := range chosen {
		methods := slices.Sorted(slices.Values(f.methods(goos)))
		methods = slices.Compact(methods)
		called := map[string]bool{}
		for name, data := range fixtures[f.name] {
			s, err := difftest.Unmarshal(data)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				continue
			}
			for _, m := range difftest.SessionMethods(s) {
				called[m] = true
			}
		}
		for _, m := range methods {
			if _, ok := describe[m]; !ok && m != "dispatch.describe" {
				errs = append(errs, fmt.Errorf("family %s lists %s, which dispatch.describe does not describe on %s", f.name, m, goos))
			}
			if !called[m] {
				errs = append(errs, fmt.Errorf("family %s lists %s, which none of its sessions calls", f.name, m))
			}
		}
		data, err := json.MarshalIndent(difftest.Manifest{Family: f.name, GOOS: goos, Methods: methods}, "", "  ")
		if err != nil {
			return err
		}
		manifests[f.name] = append(data, '\n')
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	sessions, steps := 0, 0
	for _, f := range chosen {
		if err := removeFamilyFiles(out, f.name); err != nil {
			return err
		}
		names := slices.Sorted(func(yield func(string) bool) {
			for n := range fixtures[f.name] {
				if !yield(n) {
					return
				}
			}
		})
		for _, n := range names {
			data := fixtures[f.name][n]
			if err := os.WriteFile(filepath.Join(out, n+".jsonl"), data, 0o644); err != nil {
				return err
			}
			sessions++
			steps += bytes.Count(data, []byte(`{"step":`))
		}
		if err := os.WriteFile(filepath.Join(out, f.name+difftest.ManifestSuffix), manifests[f.name], 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("recorded %d families into %d sessions, %d steps, in %s\n", len(chosen), sessions, steps, out)
	return nil
}

// chooseFamilies returns the families to record on goos, by name: those -family names, else every family that records there.
func chooseFamilies(goos, only string) ([]family, error) {
	var out []family
	if only == "" {
		for _, f := range families {
			if slices.Contains(f.goos, goos) {
				out = append(out, f)
			}
		}
	} else {
		for name := range strings.SplitSeq(only, ",") {
			f, ok := families[strings.TrimSpace(name)]
			if !ok {
				return nil, fmt.Errorf("no family %q", name)
			}
			if !slices.Contains(f.goos, goos) {
				return nil, fmt.Errorf("family %s does not record on %s", f.name, goos)
			}
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no family records on %s", goos)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return slices.CompactFunc(out, func(a, b family) bool { return a.name == b.name }), nil
}

// removeFamilyFiles removes a family's session files <family>.<n>.jsonl and its manifest from dir, and nothing else.
func removeFamilyFiles(dir, name string) error {
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(name) + `\.[0-9]+\.jsonl$`)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if re.MatchString(e.Name()) || e.Name() == name+difftest.ManifestSuffix {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// sameFixture reports where the recordings of one session first differ.
func sameFixture(got [recordings][]byte) error {
	for r := 1; r < recordings; r++ {
		if bytes.Equal(got[0], got[r]) {
			continue
		}
		a, b := bytes.Split(got[0], []byte("\n")), bytes.Split(got[r], []byte("\n"))
		i := 0
		for i < len(a) && i < len(b) && bytes.Equal(a[i], b[i]) {
			i++
		}
		// The lines from a little before the first byte where they part.
		at := 0
		if i < len(a) && i < len(b) {
			for at < len(a[i]) && at < len(b[i]) && a[i][at] == b[i][at] {
				at++
			}
		}
		line := func(ls [][]byte) string {
			if i >= len(ls) {
				return "(end)"
			}
			from := max(at-120, 0)
			return "..." + clip(ls[i][from:])
		}
		return fmt.Errorf("line %d from byte %d is %s in recording 1 and %s in recording %d", i+1, at, line(a), line(b), r+1)
	}
	return nil
}

func clip(b []byte) string {
	const limit = 400
	if len(b) > limit {
		return string(b[:limit]) + "..."
	}
	return string(b)
}

// recordedEnvKey reports whether the recorder writes variable k into a session (cmd/msime-core-bridge record.go recordedEnv and the MSIME_ variables).
func recordedEnvKey(k string) bool {
	switch k {
	case "HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA":
		return true
	}
	return strings.HasPrefix(k, "MSIME_")
}

// recordSession runs one session as recording r and returns its fixture.
func recordSession(work, bridge, rust, name string, r int, sp spec, goos string, describe map[string]describeMethod, opts difftest.ConvertOptions) ([]byte, error) {
	dir := filepath.Join(work, "runs", name, strconv.Itoa(r+1))
	// Each recording's HOME and TMPDIR have a length of their own, so an answer that depends on where they are (an error column after a path, a size limit a path pushes over) does not repeat and is refused here, rather than failing a replay whose directories are elsewhere.
	pad := strings.Repeat("x", 7*r)
	home, tmp, raw := filepath.Join(dir, "home"+pad), filepath.Join(dir, "tmp"+pad), filepath.Join(dir, "raw")
	for _, d := range []string{home, tmp, raw} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	sb := &sandbox{home: home}
	if sp.setup != nil {
		if err := sp.setup(sb); err != nil {
			return nil, fmt.Errorf("setup: %w", err)
		}
	}
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range sp.env {
			if !yield(k) {
				return
			}
		}
	})
	set := []string{"HOME=" + home, "TMPDIR=" + tmp, "MSIME_CORE_BRIDGE_RUST=" + rust, "MSIME_CORE_BRIDGE_RECORD=" + raw}
	for _, k := range keys {
		set = append(set, k+"="+strings.ReplaceAll(sp.env[k], "{{home}}", home))
	}
	env := difftest.IsolatedEnv(os.Environ(), set...)
	c, err := difftest.StartClient(difftest.Backend{Path: bridge}, env, dir)
	if err != nil {
		return nil, err
	}
	s := &session{home: home, state: filepath.Join(home, "state"), goos: goos, describe: describe, c: c}
	sp.run(s)
	cerr := c.Close()
	if s.err != nil {
		return nil, fmt.Errorf("%w; stderr %q", s.err, c.Stderr())
	}
	if cerr != nil {
		return nil, fmt.Errorf("bridge exit: %w; stderr %q", cerr, c.Stderr())
	}
	rawSessions, err := readRaw(raw)
	if err != nil {
		return nil, err
	}
	if len(rawSessions) != 1 {
		return nil, fmt.Errorf("%d raw sessions, want 1", len(rawSessions))
	}
	fx, err := difftest.Convert(name, rawSessions[0], opts)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if !recordedEnvKey(k) {
			fx.Env[k] = sp.env[k]
		}
	}
	if len(sp.coreWrites) > 0 {
		kept := fx.Deltas[:0]
		for _, d := range fx.Deltas {
			ours := false
			for _, rel := range sp.coreWrites {
				p := "{{home}}/" + rel
				if d.Path == p || strings.HasPrefix(d.Path, p+"/") {
					ours = true
				}
			}
			if !ours {
				kept = append(kept, d)
			}
		}
		fx.Deltas = kept
	}
	if err := clockRevisions(fx); err != nil {
		return nil, err
	}
	if err := clockRevisionLeft(home); err != nil {
		return nil, err
	}
	if err := removeAll(dir); err != nil {
		return nil, err
	}
	return fx.Marshal()
}

// clockRevisions refuses a session that sends a revision taken from the clock: the preferences store restarts its count from the clock after a damaged document, so such a revision differs from run to run, and a replay that sent the recorded one would only get a conflict.
func clockRevisions(s *difftest.Session) error {
	for _, st := range s.Steps {
		var params any
		dec := json.NewDecoder(bytes.NewReader(st.Params))
		dec.UseNumber()
		if dec.Decode(&params) != nil {
			continue
		}
		var walk func(v any) error
		walk = func(v any) error {
			switch x := v.(type) {
			case map[string]any:
				for k, e := range x {
					if n, ok := e.(json.Number); ok && strings.HasSuffix(k, "revision") {
						// Out of the U53 range the value is one the dispatcher refuses, sent on purpose.
						if i, err := n.Int64(); err == nil && i >= 1_000_000_000 && i < 1<<53 {
							return fmt.Errorf("step %d %s sends %s %s, a revision from the clock", st.Step, st.Method, k, n)
						}
					}
					if err := walk(e); err != nil {
						return err
					}
				}
			case []any:
				for _, e := range x {
					if err := walk(e); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if err := walk(params); err != nil {
			return err
		}
	}
	return nil
}

// clockRevisionLeft refuses a session that leaves a preferences.json whose revision was taken from the clock: the replay compares that file byte for byte, so two backends that wrote it in different seconds would differ (prefsDropClockRevision removes it before the last call).
func clockRevisionLeft(home string) error {
	return filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "preferences.json" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var doc struct {
			Revision json.Number `json:"revision"`
		}
		if json.Unmarshal(data, &doc) != nil {
			return nil
		}
		if i, err := doc.Revision.Int64(); err == nil && i >= 1_000_000_000 {
			rel, _ := filepath.Rel(home, p)
			return fmt.Errorf("the session leaves %s with revision %d, taken from the clock", rel, i)
		}
		return nil
	})
}

func readRaw(dir string) ([]*difftest.RawSession, error) {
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
	return out, nil
}

// removeAll removes a work directory, first giving back the write permission the read-only state directories of some sessions took away.
func removeAll(dir string) error {
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// fetchDescribe asks msime-host-bridge itself, outside any recording, for dispatch.describe, which the invalid-params generator reads.
func fetchDescribe(work, rust string) (map[string]describeMethod, error) {
	dir := filepath.Join(work, "describe")
	for _, d := range []string{filepath.Join(dir, "home"), filepath.Join(dir, "tmp")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	env := difftest.IsolatedEnv(os.Environ(), "HOME="+filepath.Join(dir, "home"), "TMPDIR="+filepath.Join(dir, "tmp"))
	c, err := difftest.StartClient(difftest.Backend{Path: rust}, env, dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := c.Call(ctx, "dispatch.describe", nil)
	if cerr := c.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	var answer struct {
		OK    bool `json:"ok"`
		Value struct {
			Methods []describeMethod `json:"methods"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || !answer.OK {
		return nil, fmt.Errorf("not a describe envelope: %v %s", err, clip(raw))
	}
	out := map[string]describeMethod{}
	for _, m := range answer.Value.Methods {
		out[m.Name] = m
	}
	return out, nil
}
