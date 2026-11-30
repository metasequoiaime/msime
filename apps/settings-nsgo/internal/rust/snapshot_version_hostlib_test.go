//go:build hostlib && ((darwin && !ios) || (linux && !android) || windows)

package rust

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ebitengine/purego"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/settings-nsgo/internal/hostenv"
)

func TestHostLibraryBindsSnapshotPublisher(t *testing.T) {
	transport, err := openPurego(os.Getenv(hostenv.EnvHostLibrary))
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	host, ok := transport.(*hostAPITransport)
	if !ok || uint16(host.engine.ABIVersion()) < 22 || host.snapshotPrepare != nil || host.snapshotActivate != nil {
		t.Fatal("the desktop transport did not select Go staging and publication")
	}
}

func TestHostLibrarySnapshotVersionMatchesRust(t *testing.T) {
	transport, err := openPurego(os.Getenv(hostenv.EnvHostLibrary))
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	host, ok := transport.(*hostAPITransport)
	if !ok || uint16(host.engine.ABIVersion()) < 4 || host.snapshotVersion != nil {
		t.Fatal("expected a host with Engine 1.4 or later and the Go snapshot version path")
	}
	symbol, err := host.lib.lookup("msime_client_snapshot_version")
	if err != nil {
		t.Fatal(err)
	}
	var rustVersion func(*byte, uintptr) *byte
	purego.RegisterFunc(&rustVersion, symbol)

	root := t.TempDir()
	options := map[string]any{"api_version": 1, "preferences": prefs.DefaultPreferences()}
	for _, key := range []string{"resources", "user_data", "cache", "dictionaries"} {
		path := filepath.Join(root, key+"-词库")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		options[key] = path
	}
	processor := host.SnapshotProcessor()
	check := func() string {
		t.Helper()
		raw, err := sjson.Marshal(options)
		if err != nil {
			t.Fatal(err)
		}
		data, length := bytesArgForSnapshot(raw)
		response, err := takeCString(rustVersion(data, length), host.free)
		runtime.KeepAlive(raw)
		if err != nil {
			t.Fatal(err)
		}
		want, err := decodeSnapshotVersion(response)
		if err != nil {
			t.Fatalf("Rust version: %v (%s)", err, response)
		}
		if got, err := processor.PreviewLocalVersion(raw); err != nil || got != want {
			t.Fatalf("Go preview = %q, err = %v, Rust = %q", got, err, want)
		}
		if got, err := processor.DurableLocalVersion(raw); err != nil || got != want {
			t.Fatalf("Go durable version = %q, err = %v, Rust = %q", got, err, want)
		}
		return want
	}
	legacy := check()
	receipt := filepath.Join(options["user_data"].(string), ".msime-snapshot-activation")
	if err := os.WriteFile(receipt, []byte("12345678-1234-4234-8234-123456789abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	activated := check()
	if activated == legacy {
		t.Fatal("activation did not change the queue version")
	}
	alias := filepath.Join(root, "RESOURCES-词库")
	if _, err := os.Stat(alias); err == nil {
		options["resources"] = alias
		if got := check(); got != activated {
			t.Fatalf("canonical path alias version = %q, want %q", got, activated)
		}
	}
}
