//go:build hostlib && ((darwin && !ios) || (linux && !android) || windows)

package rust_test

// 验证发布设置应用使用的桌面 transport：通过 purego 绑定 libmsime_host_api，并按 main 的路径调用 rust.Open。
//
//	rbuild --pull target/debug/libmsime_host_api.dylib -- cargo build -p msime-host-api --features dispatch-test
//	MSIME_HOST_LIBRARY=$PWD/../../target/debug/libmsime_host_api.dylib GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags hostlib ./internal/rust/
//
// TestHostLibrary 只需要普通库，因此也可对 release 构建运行；任务、取消和 host call 测试需要 dispatch-test 特性提供 debug.*。

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

// openHostLibrary opens a client on the library named by MSIME_HOST_LIBRARY, initializing it for this platform.
func openHostLibrary(t *testing.T) (*rust.Client, *serial, *core.Scope) {
	t.Helper()
	p := os.Getenv(hostenv.EnvHostLibrary)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of libmsime_host_api", hostenv.EnvHostLibrary)
	}
	g := newSerial(t)
	root := core2Root(t, g)
	c, err := rust.Open(openCtx(t), root, hostenv.Env{Library: p, Platform: hostenv.CurrentPlatform()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, g, root
}

// requireDebug fails a test that needs the dispatch-test feature on a library built without it.
func requireDebug(t *testing.T, c *rust.Client) {
	t.Helper()
	if !c.Has("debug.progress") {
		t.Fatal("the library has no debug.* methods: build it with --features dispatch-test")
	}
}

func TestHostLibrary(t *testing.T) {
	c, _, _ := openHostLibrary(t)
	d := c.Describe()
	if d.ABI != rust.WantABI || d.Dispatch != rust.WantDispatch {
		t.Fatalf("abi %d dispatch %d", d.ABI, d.Dispatch)
	}
	if d.SettingsHost == nil || *d.SettingsHost != 1 || d.Platform != hostenv.CurrentPlatform() {
		t.Fatalf("settings_host %v platform %q after init for %s", d.SettingsHost, d.Platform, hostenv.CurrentPlatform())
	}
	for _, m := range []string{"events.poll", "events.watch", "events.unwatch", "job.start", "job.result", "job.cancel", "host.serve", "host.reply", "settings.save_preferences", "settings.host_capabilities", "settings.oobe_status"} {
		if !c.Has(m) {
			t.Errorf("%s is not described", m)
		}
	}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "load_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		rust.Spec{Name: "save_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "snapshot", Enc: rust.EncJSON}}},
	); err != nil {
		t.Error(err)
	}
	if err := c.Call(ctx(t), "string_free", nil, nil); !rust.IsCode(err, rust.CodeExcluded) {
		t.Errorf("an excluded export = %v, want dispatch_excluded", err)
	}
	if err := c.Call(ctx(t), "no_such_export", nil, nil); !rust.IsCode(err, rust.CodeUnknownMethod) {
		t.Errorf("an unknown method = %v, want dispatch_unknown_method", err)
	}
	var traditional string
	if err := c.Call(ctx(t), "simplified_to_traditional", "汉字", &traditional); err != nil || traditional != "漢字" {
		t.Errorf("simplified_to_traditional = %q, %v", traditional, err)
	}
	var caps map[string]any
	if err := c.Call(ctx(t), "settings.host_capabilities", map[string]string{"platform": hostenv.CurrentPlatform()}, &caps); err != nil {
		t.Errorf("settings.host_capabilities: %v", err)
	} else if _, ok := caps["arch"]; !ok {
		t.Errorf("settings.host_capabilities has no arch: %v", caps)
	}
	checkPhoneFallbacks(t, c)
	var table json.RawMessage
	if err := c.Call(ctx(t), "settings.builtin_shuangpin_table", map[string]string{"name": "xiaohe"}, &table); err != nil || len(table) == 0 {
		t.Errorf("settings.builtin_shuangpin_table through host-api Engine = %s, %v", table, err)
	}
	checkPreferencesRoundTrip(t, c)
	checkPoll(t, c)
}

func TestHostLibraryJobs(t *testing.T) {
	c, g, root := openHostLibrary(t)
	requireDebug(t, c)
	checkJobProgress(t, c, g, root)
	checkCancel(t, c, g, root)
}

func TestHostLibraryHostCall(t *testing.T) {
	c, _, _ := openHostLibrary(t)
	requireDebug(t, c)
	checkHostCall(t, c)
}

// The library stays loaded after a client closes, as the core does on phones after the settings window closes: the next client's core must not still believe the closed one serves open_url, or a host_call would wait out its timeout instead of falling back.
func TestHostLibraryClosedClientsOpsAreWithdrawn(t *testing.T) {
	first, _, _ := openHostLibrary(t)
	requireDebug(t, first)
	first.ServeHost("open_url", func(context.Context, json.RawMessage) (any, error) { return nil, nil })
	eventually(t, "open_url to be served", func() bool {
		return first.Call(ctx(t), "debug.host_call", map[string]any{"op": "open_url"}, nil) == nil
	})
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, _, _ := openHostLibrary(t)
	start := time.Now()
	err := second.Call(ctx(t), "debug.host_call", map[string]any{"op": "open_url", "timeout_ms": 3000}, nil)
	if !rust.IsCode(err, rust.CodeHostUnavailable) {
		t.Errorf("open_url after its server closed = %v, want host_unavailable", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("host_unavailable took %v, want it at once", took)
	}
}
