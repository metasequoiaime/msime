package difftest

import (
	"context"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The Rust-versus-Go convention every package that moves methods to Go follows: a bridge-tagged TestRustVsGo<Area> in this package first calls RequireSessions with the area's methods, then replays those sessions with crates/host-bridge on one side and cmd/msime-core-bridge in front of it on the other, the methods forced to go there through MSIME_CORE_ROUTE (GoRouted), and expects no difference (GoRouteReplay). goroute_test.go's GoRouteRustVsGo does all three.

// goRouteEnvKey is the router's emergency switch, which also forces a method to go (core/router.EnvRoute).
const goRouteEnvKey = "MSIME_CORE_ROUTE"

// RequireSessions returns the sessions recorded on runtime.GOOS that call any of methods (as a step or as the method a job.start runs), in corpus order, and fails t with t.Fatal when one of the methods has none: a method the corpus never calls on this platform cannot be shown to answer as the Rust one does. The corpus is the union of testdata/difftest/recorded and testdata/difftest/p2/<runtime.GOOS> (LoadCorpus); the GOOS directory's <family>.methods.json manifests (P2-12) are read too and named in the failure, since a listed method has a session wherever the corpus is complete.
func RequireSessions(t testing.TB, methods ...string) []*Session {
	t.Helper()
	if len(methods) == 0 {
		t.Fatal("RequireSessions needs the methods the test forces to go")
	}
	repo, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := LoadCorpus(repo, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	manifests, err := LoadManifests(filepath.Join(repo, P2CorpusDir, runtime.GOOS))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for _, m := range manifests {
		for _, method := range m.Methods {
			listed[method] = m.Family
		}
	}
	wanted := map[string]bool{}
	for _, m := range methods {
		wanted[m] = true
	}
	covered := map[string]bool{}
	var out []*Session
	for _, s := range sessions {
		calls := false
		for _, m := range SessionMethods(s) {
			if wanted[m] {
				covered[m] = true
				calls = true
			}
		}
		if calls {
			out = append(out, s)
		}
	}
	var missing []string
	for _, m := range methods {
		if covered[m] {
			continue
		}
		if family, ok := listed[m]; ok {
			missing = append(missing, m+" (listed by "+family+ManifestSuffix+")")
		} else {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("no session recorded on %s calls %s: record them with go run ./core/internal/difftest/p2corpus -goos %s (or ./core/internal/difftest/record) on %s first", runtime.GOOS, strings.Join(missing, ", "), runtime.GOOS, runtime.GOOS)
	}
	return out
}

// GoRouted returns b with methods forced to go: MSIME_CORE_ROUTE=<method>=go,... added to its environment, which the router in cmd/msime-core-bridge reads at start. A method no Go area registers makes that router refuse to start.
func GoRouted(b Backend, methods ...string) Backend {
	routes := make([]string, 0, len(methods))
	for _, m := range methods {
		if m == "" || strings.ContainsAny(m, ",=") {
			panic("difftest: " + m + " is not a method name")
		}
		routes = append(routes, m+"=go")
	}
	out := Backend{Path: b.Path, Env: slices.Clone(b.Env)}
	out.Env = append(out.Env, goRouteEnvKey+"="+strings.Join(routes, ","))
	return out
}

// goRouteLimit bounds the sessions GoRouteReplay replays at once; each runs two backends, and the B side a third process (its Rust child).
var goRouteLimit = make(chan struct{}, 4)

// GoRouteReplay replays sessions on a and b, each in a parallel subtest, and fails on any difference between them and on any step a answers otherwise than the recording did, as the Rust-versus-Rust replay does.
func GoRouteReplay(t *testing.T, a, b Backend, sessions []*Session) {
	t.Helper()
	repo, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	steps, files := 0, 0
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		t.Logf("%d sessions, %d steps, %d files and directories compared", len(sessions), steps, files)
	})
	t.Run("sessions", func(t *testing.T) {
		for _, s := range sessions {
			t.Run(s.Name, func(t *testing.T) {
				t.Parallel()
				goRouteLimit <- struct{}{}
				defer func() { <-goRouteLimit }()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				res, err := Replay(ctx, s, Options{A: a, B: b, Repo: repo})
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range res.Diffs {
					t.Error(d)
				}
				for _, n := range res.Notes {
					t.Log(n)
				}
				if len(res.NotAsRecorded) > 0 {
					t.Errorf("steps answered on A otherwise than recorded: %v", res.NotAsRecorded)
				}
				mu.Lock()
				steps += res.Steps
				files += res.Files
				mu.Unlock()
			})
		}
	})
}
