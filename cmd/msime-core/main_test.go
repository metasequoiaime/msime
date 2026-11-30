//go:build (darwin && !ios) || (linux && !android)

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/ipc"
	"msime/core/wire"
)

func TestDaemonServesGoWithoutRustAndStopsCleanly(t *testing.T) {
	daemonTest(t, "")
}

func TestDaemonUsesSelectedEngineLibrary(t *testing.T) {
	library := os.Getenv("MSIME_ENGINE_LIB")
	if library == "" {
		t.Skip("set MSIME_ENGINE_LIB to an already built Engine ABI 1.18 library")
	}
	daemonTest(t, library)
}

func daemonTest(t *testing.T, library string) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "daemon-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	path := filepath.Join(root, "core.sock")
	ctx, stop := context.WithCancel(context.Background())
	var logs bytes.Buffer
	done := make(chan int, 1)
	go func() {
		args := []string{"--socket", path}
		if library != "" {
			args = append(args, "--engine", library)
		}
		done <- run(ctx, args, func(string) (string, bool) { return "", false }, &logs)
	}()
	defer func() {
		stop()
		if code := <-done; code != 0 {
			t.Error(code, logs.String())
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	var client *ipc.Client
	for {
		client, err = ipc.DialUnix(context.Background(), path)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon did not start", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	defer client.Close()
	raw, err := client.Call(context.Background(), "default_preferences", nil)
	env, parse := wire.ParseEnvelope(raw)
	if err != nil || parse != nil || !env.OK {
		t.Fatal(string(raw), err, parse)
	}
	if library != "" {
		raw, err = client.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"quick_phrase","key":"synthetic","value":"合成词条","weight":1}`))
		env, parse = wire.ParseEnvelope(raw)
		if err != nil || parse != nil || !env.OK || !bytes.Contains(env.Value, []byte(`"synthetic"`)) {
			t.Fatal(string(raw), err, parse)
		}
	}
}

func TestDaemonRejectsExplicitEmptyConfiguration(t *testing.T) {
	for _, args := range [][]string{nil, {"--socket", "/synthetic/core.sock", "--engine", ""}, {"--socket", "/synthetic/core.sock", "unexpected"}} {
		var logs bytes.Buffer
		if code := run(context.Background(), args, func(string) (string, bool) { return "", false }, &logs); code == 0 {
			t.Fatal(args, logs.String())
		}
	}
}
