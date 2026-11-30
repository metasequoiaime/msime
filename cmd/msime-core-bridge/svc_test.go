package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

// initHost hands svc the request crates/host-bridge hands msime_settings_host_init: the build platform, and MSIME_CLIENT_HOST_OPTIONS when it is set, even empty, so a relative or empty path fails the init as it fails the Rust one.
func TestBridgeInitializesSvcAsTheRustBridgeInitializesTheSettingsHost(t *testing.T) {
	platform, desktop := hostPlatform()
	if !desktop {
		t.Fatal("the bridge tests run on a desktop GOOS")
	}
	abs := filepath.Join(t.TempDir(), "host-options.json")
	for _, c := range []struct {
		env  map[string]string
		fail string
	}{
		{map[string]string{}, ""},
		{map[string]string{EnvHostOptions: abs}, ""},
		{map[string]string{EnvHostOptions: "relative.json"}, "host_options_path must be absolute"},
		{map[string]string{EnvHostOptions: ""}, "host_options_path must be absolute"},
	} {
		err := initHost(func(k string) (string, bool) {
			v, ok := c.env[k]
			return v, ok
		})
		switch {
		case c.fail == "" && err != nil:
			t.Errorf("%v: %v", c.env, err)
		case c.fail != "" && (err == nil || !strings.Contains(err.Error(), c.fail)):
			t.Errorf("%v: %v, want %q", c.env, err, c.fail)
		case c.fail == "":
			p, ok := svc.Params()
			if !ok || p.Platform.AsStr() != platform || p.HostOptionsPath != c.env[EnvHostOptions] {
				t.Errorf("%v: params %+v", c.env, p)
			}
		}
	}
}

// svcTestFallback answers every call with the params it was given.
type svcTestFallback struct{}

func (svcTestFallback) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"rust":` + string(params) + `}}`), nil
}

func (svcTestFallback) Close() error { return nil }

func TestBridgeRewritesTheParamsOfGoMethodsOnly(t *testing.T) {
	// 此合成 fixture 只注册两个 svctest 方法，显式保留其它方法的 Rust 路由；生产默认由真实 svc 注册测试独立验证。
	routes := make(map[string]router.State)
	for name := range router.Generated() {
		routes[name] = router.Rust
	}
	routes["svctest.go"], routes["svctest.job"] = router.Go, router.Go
	r, err := router.New(svcTestFallback{}, router.Options{
		Register: func(c *wire.Core) {
			echo := func(_ context.Context, params json.RawMessage) (any, error) {
				return map[string]json.RawMessage{"go": params}, nil
			}
			c.Handle(wire.Method{Name: "svctest.go"}, echo)
			c.Handle(wire.Method{Name: "svctest.job", Job: wire.JobAllowed}, echo)
		},
		Routes: routes,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	g := goParams{r}
	ctx := context.Background()
	for _, c := range []struct{ method, params, want string }{
		{"svctest.go", `{"b":1.0e2,"a":[ 1 ],"a":2}`, `{"ok":true,"value":{"go":{"a":2,"b":100.0}}}`},
		{"svctest.rust", `{"b":1,"a":2}`, `{"ok":true,"value":{"rust":{"b":1,"a":2}}}`},
	} {
		env, err := g.Call(ctx, c.method, []byte(c.params))
		if err != nil {
			t.Fatal(err)
		}
		if string(env) != c.want {
			t.Errorf("%s %s: %s, want %s", c.method, c.params, env, c.want)
		}
	}
	if !g.reachesGo("job.start", []byte(`{"method":"svctest.job","params":{}}`)) || g.reachesGo("job.start", []byte(`{"method":"svctest.rust"}`)) || g.reachesGo("svctest.rust", nil) {
		t.Error("reachesGo does not follow the routes")
	}
}
