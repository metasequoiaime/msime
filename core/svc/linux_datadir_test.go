//go:build linux && !android

package svc

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/wire"
)

func linuxDataDirTestEnvelope(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	value, err := serde.ParseValue(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)
}

// 对应 settings-host 的 linux_data_directory_moves_only_as_a_job_and_only_to_an_absolute_target，保留直接 handler 调用的原始前置条件。
func TestLinuxDataDirectoryMovesOnlyAsAJobAndOnlyToAnAbsoluteTarget(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	deps := &Deps{}
	deps.fill()
	linuxDataDirRegister(core, deps)
	answer, err := core.Call(context.Background(), "linux.data_directory_move", []byte(`{"target":"/tmp/nowhere"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := linuxDataDirTestEnvelope(t, answer)["error"]; got != "dispatch_requires_job" {
		t.Fatal(got)
	}
	area := &linuxDataDirArea{d: deps, restart: func() bool { t.Fatal("unexpected restart"); return false }}
	for _, test := range []struct{ params, code string }{{`{"target":"relative"}`, "data_directory_invalid"}, {`{"path":"/x"}`, "dispatch_invalid_params"}} {
		request := &Request{Ctx: context.Background(), Method: "linux.data_directory_move", Params: []byte(test.params)}
		if got := linuxDataDirTestEnvelope(t, area.move(request))["error"]; got != test.code {
			t.Fatalf("%s: %v", test.params, got)
		}
	}
}

func TestLinuxDataDirectoryServiceUsesExplicitLeaseAndRestartDependencies(t *testing.T) {
	root := t.TempDir()
	source, target := filepath.Join(root, "config/msime-client"), filepath.Join(root, "target")
	user := filepath.Join(source, "user")
	for _, path := range []string{user, target} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	options := filepath.Join(source, "runtime-options.json")
	raw, err := sjson.MarshalPretty(map[string]any{"preferences_directory": source, "user_data": user})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(options, raw, 0600); err != nil {
		t.Fatal(err)
	}
	deps := &Deps{Getenv: func(key string) string {
		switch key {
		case "HOME":
			return root
		case "XDG_CONFIG_HOME":
			return filepath.Join(root, "config")
		}
		return ""
	}, HostParams: func() (HostParams, bool) { return HostParams{HostOptionsPath: options}, true }}
	deps.fill()
	held, restarted := false, false
	deps.AcquireMaintenanceLease = func(gotUser, dictionaries string, budget time.Duration) (io.Closer, error) {
		if gotUser != user || dictionaries != user || budget != 0 {
			t.Fatalf("lease arguments %q %q %v", gotUser, dictionaries, budget)
		}
		held = true
		return linuxDataDirTestCloser(func() error {
			if !restarted {
				t.Error("lease released before restart")
			}
			return nil
		}), nil
	}
	area := &linuxDataDirArea{d: deps, restart: func() bool {
		if !held {
			t.Fatal("restart without lease")
		}
		restarted = true
		return false
	}}
	status := linuxDataDirTestEnvelope(t, area.status(&Request{Method: "linux.data_directory_status", Params: []byte(`null`)}))
	if status["ok"] != true {
		t.Fatal(status)
	}
	params, err := sjson.Marshal(map[string]any{"target": target})
	if err != nil {
		t.Fatal(err)
	}
	answer := linuxDataDirTestEnvelope(t, area.move(&Request{Method: "linux.data_directory_move", Params: params}))
	if answer["ok"] != true || !restarted {
		t.Fatal(answer)
	}
	value := answer["value"].(map[string]any)
	if value["path"] != target || value["inputMethodRestarted"] != false || value["retainedOldData"] != false {
		t.Fatal(value)
	}
}

type linuxDataDirTestCloser func() error

func (close linuxDataDirTestCloser) Close() error { return close() }

func TestLinuxDataDirectoryMissingEngineAndParameterBoundaries(t *testing.T) {
	root := t.TempDir()
	source, target := filepath.Join(root, "source"), filepath.Join(root, "target")
	user := filepath.Join(source, "user")
	for _, path := range []string{user, target} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	options := filepath.Join(source, "runtime-options.json")
	raw, err := sjson.MarshalPretty(map[string]any{"preferences_directory": source, "user_data": user})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(options, raw, 0600); err != nil {
		t.Fatal(err)
	}
	deps := &Deps{Getenv: func(key string) string {
		if key == "XDG_CONFIG_HOME" {
			return source
		}
		return ""
	}, HostParams: func() (HostParams, bool) { return HostParams{HostOptionsPath: options}, true }}
	deps.fill()
	area := &linuxDataDirArea{d: deps, restart: func() bool { t.Fatal("unexpected restart"); return false }}
	// 默认根需真实存在；未配置 native lease 时只读状态仍可用，真正的迁移明确失败。
	if err := os.Mkdir(filepath.Join(source, "msime-client"), 0700); err != nil {
		t.Fatal(err)
	}
	params, err := sjson.Marshal(map[string]any{"target": target})
	if err != nil {
		t.Fatal(err)
	}
	answer := linuxDataDirTestEnvelope(t, area.move(&Request{Method: "linux.data_directory_move", Params: params}))
	if answer["error"] != "data_directory_unavailable" {
		t.Fatal(answer)
	}
	for _, params := range []string{`null`, `{}`, `{"target":null}`, `{"target":7}`, `{"target":"/x","extra":1}`, `{"target":"/x","target":"/y"}`} {
		answer := linuxDataDirTestEnvelope(t, area.move(&Request{Method: "linux.data_directory_move", Params: []byte(params)}))
		if answer["error"] != "dispatch_invalid_params" {
			t.Fatal(params, answer)
		}
	}
	for _, params := range []string{`null`, `{}`} {
		answer := linuxDataDirTestEnvelope(t, area.status(&Request{Method: "linux.data_directory_status", Params: []byte(params)}))
		if answer["ok"] != true {
			t.Fatal(params, answer)
		}
	}
	for _, params := range []string{`[]`, `{"x":1}`} {
		answer := linuxDataDirTestEnvelope(t, area.status(&Request{Method: "linux.data_directory_status", Params: []byte(params)}))
		if answer["error"] != "dispatch_invalid_params" {
			t.Fatal(params, answer)
		}
	}
}
