//go:build bridge

package difftest

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// GoRouteRustVsGo is the body of a TestRustVsGo<Area>: it requires sessions for methods on this platform, then replays them with crates/host-bridge (MSIME_HOST_BRIDGE) on one side and cmd/msime-core-bridge in front of it, built as shipped with every core/svc area and the methods forced to go, on the other, and fails on any difference.
func GoRouteRustVsGo(t *testing.T, methods ...string) {
	t.Helper()
	sessions := RequireSessions(t, methods...)
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), methods...), sessions)
}

// goRouteTestMethod is the method core/svc's test-only area (svc_testarea.go, build tag msime_svc_testarea) serves by handing it to the Rust core through the Go core; goRouteMarkEnv makes it answer testarea_marked instead.
const (
	goRouteTestMethod = "parse_surface_route"
	goRouteTestTag    = "msime_svc_testarea"
	goRouteMarkEnv    = "MSIME_SVC_TESTAREA_MARK"
)

// goRouteBuildCoreBridge builds cmd/msime-core-bridge with build tags into a temporary directory and returns it as a backend in front of rust.
func goRouteBuildCoreBridge(t *testing.T, rust Backend, tags ...string) Backend {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "msime-core-bridge")
	cmd := exec.Command("go", "build", "-tags", strings.Join(tags, ","), "-o", bin, "msime/cmd/msime-core-bridge")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out.Bytes())
	}
	return Backend{Path: bin, Env: []string{"MSIME_CORE_BRIDGE_RUST=" + rust.Path}}
}

// goRouteWithEnv returns b with more environment.
func goRouteWithEnv(b Backend, env ...string) Backend {
	return Backend{Path: b.Path, Env: append(slices.Clone(b.Env), env...)}
}

// TestRustVsGoRouteHelper 在完整语料中验证纯方法的正式默认：强制和默认 Go 均由带标记处理器回答，只有显式 method=rust 回滚才恢复 Rust；描述去重与其它步骤仍完全一致。
func TestRustVsGoRouteHelper(t *testing.T) {
	sessions := RequireSessions(t, goRouteTestMethod)
	rust := rustBridge(t)
	core := goRouteBuildCoreBridge(t, rust, goRouteTestTag)
	t.Run("forced", func(t *testing.T) {
		GoRouteReplay(t, rust, GoRouted(core, goRouteTestMethod), sessions)
	})
	repo := repoRoot(t)
	replay := func(t *testing.T, b Backend) Result {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		res, err := Replay(ctx, sessions[0], Options{A: rust, B: b, Repo: repo})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	checkMarked := func(t *testing.T, backend Backend) {
		t.Helper()
		res := replay(t, backend)
		calls := 0
		for _, st := range sessions[0].Steps {
			if st.Method == goRouteTestMethod {
				calls++
			}
		}
		marked := 0
		for _, d := range res.Diffs {
			if d.Where == "envelope" && d.Method == goRouteTestMethod && strings.Contains(d.Detail, "testarea_marked") {
				marked++
				continue
			}
			t.Errorf("a difference besides the marked method: %v", d)
		}
		if calls == 0 || marked != calls {
			t.Errorf("%s calls %s %d times and %d answers were the Go marker", sessions[0].Name, goRouteTestMethod, calls, marked)
		}
	}
	t.Run("marked", func(t *testing.T) {
		checkMarked(t, goRouteWithEnv(GoRouted(core, goRouteTestMethod), goRouteMarkEnv+"=1"))
	})
	t.Run("default-go", func(t *testing.T) {
		checkMarked(t, goRouteWithEnv(core, goRouteMarkEnv+"=1"))
	})
	t.Run("explicit-rust-rollback", func(t *testing.T) {
		res := replay(t, goRouteWithEnv(core, goRouteMarkEnv+"=1", goRouteEnvKey+"="+goRouteTestMethod+"=rust"))
		for _, d := range res.Diffs {
			t.Errorf("routed rust, the marked area still answered: %v", d)
		}
	})
}

// goRouteFatalTB records the t.Fatal a helper calls and ends the goroutine that runs it, as testing.T does.
type goRouteFatalTB struct {
	testing.TB
	msg string
}

func (f *goRouteFatalTB) Helper() {}

func (f *goRouteFatalTB) Fatal(args ...any) {
	f.msg = fmt.Sprint(args...)
	runtime.Goexit()
}

func (f *goRouteFatalTB) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// goRouteRequire runs RequireSessions on a recording TB and returns the sessions, or the message it failed with.
func goRouteRequire(t *testing.T, methods ...string) ([]*Session, string, bool) {
	tb := &goRouteFatalTB{TB: t}
	var sessions []*Session
	returned := false
	done := make(chan struct{})
	go func() {
		defer close(done)
		sessions = RequireSessions(tb, methods...)
		returned = true
	}()
	<-done
	return sessions, tb.msg, returned
}

// TestRustVsGoRequireSessions shows RequireSessions returns the sessions that call a method this platform's corpus has, as steps or job.start targets, and fails with t.Fatal, naming every method missing and the platform, for a method no session calls and for one only another platform's corpus calls.
func TestRustVsGoRequireSessions(t *testing.T) {
	sessions, msg, ok := goRouteRequire(t, goRouteTestMethod)
	if !ok || len(sessions) == 0 {
		t.Fatalf("%s: %d sessions, failed %q", goRouteTestMethod, len(sessions), msg)
	}
	for _, s := range sessions {
		if !slices.Contains(SessionMethods(s), goRouteTestMethod) {
			t.Errorf("%s does not call %s", s.Name, goRouteTestMethod)
		}
	}
	missing := "goroute.never_recorded"
	if _, msg, ok := goRouteRequire(t, goRouteTestMethod, missing); ok || !strings.Contains(msg, missing) || strings.Contains(msg, goRouteTestMethod) || !strings.Contains(msg, runtime.GOOS) {
		t.Errorf("a method without a session: returned %v, message %q", ok, msg)
	}
	if _, msg, ok := goRouteRequire(t); ok || msg == "" {
		t.Errorf("no method at all: returned %v, message %q", ok, msg)
	}
	// A method only another platform's corpus calls has no session here.
	repo := repoRoot(t)
	here, err := LoadCorpus(repo, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, s := range here {
		for _, m := range SessionMethods(s) {
			have[m] = true
		}
	}
	var elsewhere string
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if goos == runtime.GOOS || elsewhere != "" {
			continue
		}
		other, err := LoadCorpus(repo, goos)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range other {
			for _, m := range SessionMethods(s) {
				if !have[m] && elsewhere == "" {
					elsewhere = m
				}
			}
		}
	}
	if elsewhere == "" {
		t.Fatalf("no other platform's corpus calls a method %s's does not", runtime.GOOS)
	}
	if _, msg, ok := goRouteRequire(t, elsewhere); ok || !strings.Contains(msg, elsewhere) {
		t.Errorf("%s, recorded only on another platform: returned %v, message %q", elsewhere, ok, msg)
	}
}
