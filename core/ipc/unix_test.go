//go:build (darwin && !ios) || (linux && !android)

package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/wire"
)

func socketDirectory(t testing.TB) string {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "cipc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return root
}

func serveTest(t testing.TB, caller Caller) (string, context.CancelFunc) {
	t.Helper()
	path := filepath.Join(socketDirectory(t), "core.sock")
	listener, err := ListenUnix(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, listener, caller) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("server failed to stop")
		}
	})
	return path, cancel
}

func clientTest(t testing.TB, path string) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := DialUnix(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func BenchmarkUnix4096RoundTrip(b *testing.B) {
	core := wire.New(wire.Options{})
	defer core.Close()
	core.Handle(wire.Method{Name: "echo"}, func(_ context.Context, raw json.RawMessage) (any, error) { return raw, nil })
	path, _ := serveTest(b, core)
	client := clientTest(b, path)
	data := []byte(`"` + strings.Repeat("s", 4094) + `"`)
	samples := make([]time.Duration, b.N)
	b.ResetTimer()
	for i := range b.N {
		start := time.Now()
		if _, err := client.Call(context.Background(), "echo", data); err != nil {
			b.Fatal(err)
		}
		samples[i] = time.Since(start)
	}
	b.StopTimer()
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	b.ReportMetric(float64(samples[(len(samples)-1)*99/100].Nanoseconds())/1000, "p99-us")
}

func TestUnixMultiplexesCallsPollsPushAndContainsLateReplies(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	core.Handle(wire.Method{Name: "echo"}, func(_ context.Context, params json.RawMessage) (any, error) { return params, nil })
	entered := make(chan struct{})
	release := make(chan struct{})
	var slowOnce sync.Once
	core.Handle(wire.Method{Name: "slow"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		slowOnce.Do(func() { close(entered) })
		select {
		case <-release:
			return "late", nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	core.Handle(wire.Method{Name: "push"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		return true, Push(ctx, "config.changed", map[string]int{"generation": 7})
	})
	path, _ := serveTest(t, core)
	client := clientTest(t, path)
	pollDone := make(chan error, 1)
	go func() {
		_, err := client.Call(context.Background(), "events.poll", []byte(`{"after":0,"max":1,"wait_ms":100}`))
		pollDone <- err
	}()
	var group sync.WaitGroup
	for i := range 12 {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			params := []byte(fmtInt(i))
			raw, err := client.Call(context.Background(), "echo", params)
			env, parse := wire.ParseEnvelope(raw)
			if err != nil || parse != nil || !env.OK || !bytes.Equal(env.Value, params) {
				t.Errorf("call %d: %s %v %v", i, raw, err, parse)
			}
		}(i)
	}
	group.Wait()
	if err := <-pollDone; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	slowDone := make(chan error, 1)
	go func() { _, err := client.Call(ctx, "slow", nil); slowDone <- err }()
	<-entered
	cancel()
	if err := <-slowDone; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(release)
	if _, err := client.Call(context.Background(), "push", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-client.Events():
		if event.Event != "config.changed" || !bytes.Contains(event.Data, []byte(`"generation":7`)) {
			t.Fatal(event)
		}
	case <-time.After(time.Second):
		t.Fatal("push lost")
	}
	if _, err := client.Call(context.Background(), "echo", []byte(`"after"`)); err != nil {
		t.Fatal(err)
	}
}

func fmtInt(value int) string { raw, _ := json.Marshal(value); return string(raw) }

func TestUnixCloseCancelsInFlightAndRejectsBadHandshake(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	core.Handle(wire.Method{Name: "wait"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	})
	path, _ := serveTest(t, core)
	client := clientTest(t, path)
	done := make(chan error, 1)
	go func() { _, err := client.Call(context.Background(), "wait", nil); done <- err }()
	<-entered
	_ = client.Close()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("handler context survived disconnect")
	}
	if err := <-done; err == nil {
		t.Fatal("closed client succeeded")
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	raw, _ := encodeRequest(1, "echo", nil)
	_ = writeFrame(conn, raw)
	if _, err := readFrame(conn); err == nil {
		t.Fatal("RPC was accepted before describe")
	}
}

func TestUnixOwnsOnlyItsEndpointAndPrivatePermissions(t *testing.T) {
	root := socketDirectory(t)
	path := filepath.Join(root, "core.sock")
	listener, err := ListenUnix(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if second, err := ListenUnix(path); !errors.Is(err, ErrInUse) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("synthetic replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "synthetic replacement" {
		t.Fatal("removed replacement", err)
	}
	if _, err := ListenUnix(path); !errors.Is(err, ErrInUse) {
		t.Fatal("overwrote a regular file", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	_ = stale.Close()
	recovered, err := ListenUnix(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = recovered.Close()
	if _, err := os.Stat(filepath.Join(root, "core.lock")); err != nil {
		t.Fatal("removed instance lock", err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(path); !errors.Is(err, ErrInUse) {
		t.Fatal("followed final link", err)
	}
	if err := os.Chmod(root, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(filepath.Join(root, "other.sock")); !errors.Is(err, ErrPeer) {
		t.Fatal("accepted shared directory", err)
	}
}

func TestUnixBusyAndOversizedResponsesAreExplicit(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	var count atomic.Int32
	core.Handle(wire.Method{Name: "large"}, func(context.Context, json.RawMessage) (any, error) {
		count.Add(1)
		return strings.Repeat("s", MaxFrame), nil
	})
	path, _ := serveTest(t, core)
	client := clientTest(t, path)
	raw, err := client.Call(context.Background(), "large", nil)
	env, parse := wire.ParseEnvelope(raw)
	if err != nil || parse != nil || env.OK || env.Err.Code != "core_response_too_large" {
		t.Fatal(string(raw), err, parse)
	}
	if _, err := client.Call(context.Background(), "large", []byte(`"`+strings.Repeat("s", MaxFrame)+`"`)); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatal(err)
	}
	if count.Load() != 1 {
		t.Fatal("oversized request reached handler")
	}
}

func TestUnixConnectionLimitAndDuplicateIDs(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	entered := make(chan struct{}, 16)
	release := make(chan struct{})
	defer close(release)
	core.Handle(wire.Method{Name: "hold"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return true, nil
	})
	path, _ := serveTest(t, core)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	request, _ := encodeRequest(1, "dispatch.describe", nil)
	if err := writeFrame(conn, request); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(conn); err != nil {
		t.Fatal(err)
	}
	for id := uint64(2); id <= 17; id++ {
		request, _ = encodeRequest(id, "hold", nil)
		if err := writeFrame(conn, request); err != nil {
			t.Fatal(err)
		}
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("handler did not enter")
		}
	}
	request, _ = encodeRequest(18, "hold", nil)
	if err := writeFrame(conn, request); err != nil {
		t.Fatal(err)
	}
	raw, err := readFrame(conn)
	if err != nil || !bytes.Contains(raw, []byte(`"error":"core_busy"`)) {
		t.Fatal(string(raw), err)
	}
	// 相同 id 不得重试执行，即使第一次请求因限额被拒绝。
	if err := writeFrame(conn, request); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(conn); err == nil {
		t.Fatal("duplicate request accepted")
	}
}

func TestUnixServerShutdownCancelsCallsAndRemovesEndpoint(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	entered := make(chan struct{})
	core.Handle(wire.Method{Name: "wait"}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	path, stop := serveTest(t, core)
	client := clientTest(t, path)
	done := make(chan error, 1)
	go func() { _, err := client.Call(context.Background(), "wait", nil); done <- err }()
	<-entered
	stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("shutdown call succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown blocked")
	}
	deadline := time.Now().Add(time.Second)
	for {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("endpoint survived shutdown")
		}
		time.Sleep(time.Millisecond)
	}
}
