//go:build (darwin && !ios) || (linux && !android)

package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/engine"
	"msime/core/prefs"
	"msime/core/svc"
	"msime/core/wire"
)

func nativeProbe(t *testing.T, mode, path string, input []byte) []byte {
	t.Helper()
	return nativeExecutable(t, os.Getenv("MSIME_NATIVE_CORE_PROBE"), []string{mode, path}, input, nil)
}

func nativeExecutable(t *testing.T, executable string, args []string, input []byte, environment []string) []byte {
	t.Helper()
	if executable == "" {
		t.Skip("set MSIME_NATIVE_CORE_PROBE / MSIME_NATIVE_DICTIONARY to the current native build")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, args...)
	command.Env = environment
	if command.Env == nil {
		command.Env = []string{}
	}
	command.Stdin = bytes.NewReader(input)
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native subprocess: %v %s", err, raw)
	}
	return raw
}

func TestNativeUnixClientMultiplexesRawCallsEventsAndCancellation(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	core.Handle(wire.Method{Name: "echo"}, func(_ context.Context, raw json.RawMessage) (any, error) { return raw, nil })
	core.Handle(wire.Method{Name: "raw"}, func(_ context.Context, raw json.RawMessage) (any, error) {
		return string(raw) == `{"x":1,"x":2,"n":18446744073709551615}`, nil
	})
	for _, name := range []string{"slow", "cancel_wait", "delayed_echo"} {
		core.Handle(wire.Method{Name: name}, func(ctx context.Context, raw json.RawMessage) (any, error) {
			if name == "cancel_wait" {
				if err := Push(ctx, "cancel.ready", nil); err != nil {
					return nil, err
				}
			}
			select {
			case <-time.After(100 * time.Millisecond):
				return raw, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	}
	core.Handle(wire.Method{Name: "push"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		return true, Push(ctx, "config.changed", map[string]int{"generation": 7})
	})
	path, _ := serveTest(t, core)
	nativeProbe(t, "roundtrip", path, nil)
}

func TestNativeUnixClientCloseCancelsServerCall(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	ended := make(chan struct{})
	core.Handle(wire.Method{Name: "wait"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		defer close(ended)
		if err := Push(ctx, "waiting", nil); err != nil {
			return nil, err
		}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	path, _ := serveTest(t, core)
	nativeProbe(t, "close", path, nil)
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("native close left handler alive")
	}
}

// 假服务只用于控制线上坏帧；正常行为使用真实 Go wire Core。
func nativeServer(t *testing.T, handler func(net.Conn)) string {
	t.Helper()
	path := filepath.Join(socketDirectory(t), "core.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		handler(conn)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			t.Error("native fake server did not stop")
		}
	})
	return path
}

func nativeHandshake(conn net.Conn) bool {
	if _, err := readFrame(conn); err != nil {
		return false
	}
	return writeFrame(conn, encodeResponse(1, wire.EncodeOK(map[string]int{"abi": wire.ABI, "dispatch": wire.Dispatch}))) == nil
}

func TestNativeUnixClientRejectsBadFramesVersionsAndUnissuedIDs(t *testing.T) {
	for _, description := range []string{`{"abi":2,"dispatch":1}`, `{"abi":3,"dispatch":2}`, `{"abi":"3","dispatch":1}`, `{"abi":4294967299,"dispatch":1}`, `{"abi":3.0,"dispatch":1}`} {
		t.Run(description, func(t *testing.T) {
			path := nativeServer(t, func(conn net.Conn) {
				if _, err := readFrame(conn); err == nil {
					_ = writeFrame(conn, encodeResponse(1, wire.EncodeOK(json.RawMessage(description))))
				}
			})
			nativeProbe(t, "reject", path, nil)
		})
	}
	for _, bad := range []string{
		`{"id":3,"envelope":{"ok":true,"value":null}}`,
		`{"id":2,"id":2,"envelope":{"ok":true,"value":null}}`,
		`{"id":2,"envelope":{"ok":true},"unknown":1}`,
		`{"id":2,"envelope":{"ok":null}}`,
		"huge-header", "zero-header", "invalid-utf8", "overflow",
	} {
		t.Run(bad, func(t *testing.T) {
			path := nativeServer(t, func(conn net.Conn) {
				if !nativeHandshake(conn) {
					return
				}
				if _, err := readFrame(conn); err != nil {
					return
				}
				switch bad {
				case "zero-header":
					_, _ = conn.Write([]byte{0, 0, 0, 0})
				case "huge-header":
					_, _ = conn.Write([]byte{255, 255, 255, 255})
				case "invalid-utf8":
					_, _ = conn.Write([]byte{3, 0, 0, 0, '"', 255, '"'})
				case "overflow":
					for range 65 {
						if writeFrame(conn, []byte(`{"event":"synthetic","data":null}`)) != nil {
							return
						}
					}
				default:
					_ = writeFrame(conn, []byte(bad))
				}
				_, _ = io.Copy(io.Discard, conn)
			})
			nativeProbe(t, "fault", path, nil)
		})
	}
}

func TestNativeUnixClientAcceptsExactFrameLimitAndRejectsTruncation(t *testing.T) {
	path := nativeServer(t, func(conn net.Conn) {
		if !nativeHandshake(conn) {
			return
		}
		if _, err := readFrame(conn); err != nil {
			return
		}
		prefix, suffix := `{"id":2,"envelope":{"ok":true,"value":"`, `"}}`
		_ = writeFrame(conn, []byte(prefix+strings.Repeat("s", MaxFrame-len(prefix)-len(suffix))+suffix))
		_, _ = io.Copy(io.Discard, conn)
	})
	nativeProbe(t, "boundary", path, nil)
	path = nativeServer(t, func(conn net.Conn) {
		if !nativeHandshake(conn) {
			return
		}
		if _, err := readFrame(conn); err != nil {
			return
		}
		_, _ = conn.Write([]byte{3, 0, 0, 0, '{'})
	})
	nativeProbe(t, "truncated", path, nil)
}

func TestNativeUnixClientBoundsPendingAndHandshake(t *testing.T) {
	path := nativeServer(t, func(conn net.Conn) {
		if !nativeHandshake(conn) {
			return
		}
		for range 64 {
			if _, err := readFrame(conn); err != nil {
				return
			}
		}
		_ = writeFrame(conn, []byte(`{"event":"capacity","data":null}`))
		_, _ = io.Copy(io.Discard, conn)
	})
	nativeProbe(t, "capacity", path, nil)
	path = nativeServer(t, func(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) })
	nativeProbe(t, "handshake-timeout", path, nil)
}

func TestNativeUnixClientRejectsSharedOrLinkedEndpoints(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	path, _ := serveTest(t, core)
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	nativeProbe(t, "peer", path, nil)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	nativeProbe(t, "peer", path, nil)
	if err := os.Chmod(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(socketDirectory(t), "alias.sock")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	nativeProbe(t, "peer", link, nil)
	parentLink := filepath.Join(socketDirectory(t), "parent")
	if err := os.Symlink(filepath.Dir(path), parentLink); err != nil {
		t.Fatal(err)
	}
	nativeProbe(t, "path", filepath.Join(parentLink, "core.sock"), nil)
}

func TestNativeUnixClientDictionaryEntryReachesGoWithoutRewriting(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	request := []byte(`{"options": {},"action":{},"action": {"operation":"synthetic"}}`)
	core.Handle(wire.Method{Name: "dictionary"}, func(_ context.Context, raw json.RawMessage) (any, error) {
		if !bytes.Equal(raw, request) {
			t.Error("native dictionary rewrote raw parameters")
		}
		return map[string]string{"entrypoint": "go"}, nil
	})
	path, _ := serveTest(t, core)
	raw := nativeProbe(t, "dictionary", path, request)
	if !bytes.Contains(raw, []byte(`"entrypoint":"go"`)) {
		t.Fatal(string(raw))
	}
	if binary := os.Getenv("MSIME_NATIVE_DICTIONARY"); binary != "" {
		env := []string{"MSIME_CORE_SOCKET=" + path}
		if library := os.Getenv("MSIME_NATIVE_HOST_LIBRARY_DIR"); library != "" {
			env = append(env, "LD_LIBRARY_PATH="+library)
		}
		raw = nativeExecutable(t, binary, nil, request, env)
		if !bytes.Contains(raw, []byte(`"entrypoint":"go"`)) {
			t.Fatal(string(raw))
		}
	}
}

func TestNativeUnixClientDictionaryUsesStandaloneEngine(t *testing.T) {
	image := os.Getenv("MSIME_ENGINE_LIB")
	if image == "" {
		t.Skip("requires an already built real Engine library")
	}
	selected, err := engine.Open(image)
	if err != nil {
		t.Fatal(err)
	}
	core, err := svc.NewStandalone(&svc.Deps{DictionaryRequestEngine: selected})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	options := map[string]any{"api_version": 1}
	for _, field := range []string{"resources", "user_data", "cache", "dictionaries"} {
		path := filepath.Join(t.TempDir(), field)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		options[field] = path
	}
	request, _ := json.Marshal(map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10, "kind": "quick_phrase"}})
	path, _ := serveTest(t, core)
	// 原用例缺少必需偏好，保留原请求并验证拒绝，合法个人页另外走出厂偏好。
	verifyRefusal := func(binary string, args, environment []string) {
		t.Helper()
		if binary == "" {
			t.Skip("requires the already built native Core client")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, binary, args...)
		command.Env = environment
		command.Stdin = bytes.NewReader(request)
		invalid, err := command.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || string(bytes.TrimSpace(invalid)) != `{"error":"invalid dictionary request","ok":false}` {
			t.Fatalf("invalid response=%s err=%v", invalid, err)
		}
	}
	verifyRefusal(os.Getenv("MSIME_NATIVE_CORE_PROBE"), []string{"dictionary", path}, []string{})
	if binary := os.Getenv("MSIME_NATIVE_DICTIONARY"); binary != "" {
		environment := []string{"MSIME_CORE_SOCKET=" + path}
		if library := os.Getenv("MSIME_NATIVE_HOST_LIBRARY_DIR"); library != "" {
			environment = append(environment, "LD_LIBRARY_PATH="+library)
		}
		verifyRefusal(binary, nil, environment)
	}
	options["preferences"] = prefs.DefaultPreferences()
	request, _ = json.Marshal(map[string]any{"options": options, "action": map[string]any{"operation": "list", "offset": 0, "limit": 10, "kind": "quick_phrase", "user_only": true}})
	verify := func(raw []byte) {
		t.Helper()
		envelope, err := wire.ParseEnvelope(raw)
		if err != nil || !envelope.OK {
			t.Fatal(string(raw), err)
		}
		var page struct {
			Entries []any `json:"entries"`
			HasMore bool  `json:"has_more"`
		}
		if json.Unmarshal(envelope.Value, &page) != nil || page.Entries == nil || len(page.Entries) != 0 || page.HasMore {
			t.Fatal(string(raw))
		}
	}
	verify(nativeProbe(t, "dictionary", path, request))
	if binary := os.Getenv("MSIME_NATIVE_DICTIONARY"); binary != "" {
		environment := []string{"MSIME_CORE_SOCKET=" + path}
		if library := os.Getenv("MSIME_NATIVE_HOST_LIBRARY_DIR"); library != "" {
			environment = append(environment, "LD_LIBRARY_PATH="+library)
		}
		verify(nativeExecutable(t, binary, nil, request, environment))
	}
}

func TestNativeUnixClientDictionaryFailureNeverReplaysRust(t *testing.T) {
	binary := os.Getenv("MSIME_NATIVE_DICTIONARY")
	if binary == "" {
		t.Skip("requires the current Linux dictionary executable")
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	core.Handle(wire.Method{Name: "dictionary"}, func(context.Context, json.RawMessage) (any, error) {
		return nil, wire.Fail("synthetic_go_refusal", nil)
	})
	path, _ := serveTest(t, core)
	for _, endpoint := range []string{path, filepath.Join(socketDirectory(t), "missing.sock")} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		command := exec.CommandContext(ctx, binary)
		command.Env = []string{"MSIME_CORE_SOCKET=" + endpoint}
		if library := os.Getenv("MSIME_NATIVE_HOST_LIBRARY_DIR"); library != "" {
			command.Env = append(command.Env, "LD_LIBRARY_PATH="+library)
		}
		command.Stdin = strings.NewReader(`{"synthetic":true}`)
		raw, err := command.CombinedOutput()
		cancel()
		failure, ok := err.(*exec.ExitError)
		if !ok || failure.ExitCode() != 1 {
			t.Fatal("wrong native failure status", err)
		}
		if endpoint == path {
			if !bytes.Contains(raw, []byte(`"error":"synthetic_go_refusal"`)) {
				t.Fatal(string(raw))
			}
		} else if len(raw) != 0 {
			t.Fatal("connection failure replayed a local request", string(raw))
		}
	}
}

func TestNativeUnixClientDictionaryUnselectedKeepsFactoryEntry(t *testing.T) {
	binary := os.Getenv("MSIME_NATIVE_DICTIONARY")
	if binary == "" {
		t.Skip("requires the current Linux dictionary executable")
	}
	root := t.TempDir()
	preferences := filepath.Join(root, "preferences")
	if err := os.Mkdir(preferences, 0700); err != nil {
		t.Fatal(err)
	}
	options := filepath.Join(root, "runtime-options.json")
	raw, _ := json.Marshal(map[string]string{"preferences_directory": preferences})
	if err := os.WriteFile(options, raw, 0600); err != nil {
		t.Fatal(err)
	}
	environment := []string{"HOME=" + root, "XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "XDG_STATE_HOME=" + filepath.Join(root, "state"), "MSIME_CLIENT_HOST_OPTIONS=" + options}
	if library := os.Getenv("MSIME_NATIVE_HOST_LIBRARY_DIR"); library != "" {
		environment = append(environment, "LD_LIBRARY_PATH="+library)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Env = environment
	command.Stdin = strings.NewReader(`{"synthetic":true}`)
	raw, err := command.CombinedOutput()
	failure, ok := err.(*exec.ExitError)
	if !ok || failure.ExitCode() != 1 {
		t.Fatal(err)
	}
	envelope, parse := wire.ParseEnvelope(raw)
	if parse != nil || envelope.OK || envelope.Err.Code != "invalid dictionary request" {
		t.Fatal(string(raw), parse)
	}
}

func TestNativeUnixClientMeasures4KiBRoundTrip(t *testing.T) {
	if os.Getenv("MSIME_NATIVE_CORE_BENCH") != "1" {
		t.Skip("set MSIME_NATIVE_CORE_BENCH=1 for the actual native latency measurement")
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	core.Handle(wire.Method{Name: "echo"}, func(_ context.Context, raw json.RawMessage) (any, error) { return raw, nil })
	path, _ := serveTest(t, core)
	raw := nativeProbe(t, "benchmark", path, nil)
	var measured struct {
		P99       int64 `json:"p99_ns"`
		Samples   int   `json:"samples"`
		Optimized bool  `json:"optimized"`
	}
	if err := json.Unmarshal(raw, &measured); err != nil || measured.P99 <= 0 || measured.Samples != 2000 {
		t.Fatal(string(raw), err)
	}
	t.Logf("native Unix 4 KiB: samples=%d optimized=%t p99=%.1f us, design threshold=1000 us", measured.Samples, measured.Optimized, float64(measured.P99)/1000)
}
