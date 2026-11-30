//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
)

func TestSnapshotActivationUsesGoPublisher(t *testing.T) {
	root := t.TempDir()
	var files []*os.File
	setup := func(name string) publicationRoots {
		t.Helper()
		base := filepath.Join(root, name)
		resources := filepath.Join(base, "resources")
		if err := os.MkdirAll(resources, 0o700); err != nil {
			t.Fatal(err)
		}
		request := publicationRoots{Resources: resources}
		for _, directory := range []string{"user", "cache", "dictionaries"} {
			path := filepath.Join(base, directory)
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "marker"), []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
			entry := publicationRoot{Path: path}
			if runtime.GOOS != "windows" {
				file, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = file.Close() })
				files = append(files, file)
				fd := int(file.Fd())
				entry.FD = &fd
			}
			request.Roots = append(request.Roots, entry)
		}
		return request
	}
	active, staged := setup("old"), setup("new")
	raw, err := json.Marshal([2]publicationRoots{active, staged})
	if err != nil {
		t.Fatal(err)
	}
	success := []byte("{\"ok\":true,\"value\":{\"activated\":true}}\x00")
	p := hostSnapshotProcessor{host: &hostAPITransport{
		free: func(*byte) {},
		snapshotPublish: func(handle uint64, _ *byte, length uintptr, callback uintptr) *byte {
			if handle != 42 || length != 64 {
				t.Fatalf("native activation inputs = %d, %d", handle, length)
			}
			var publish func(*byte, uintptr) int32
			purego.RegisterFunc(&publish, callback)
			if status := publish(&raw[0], uintptr(len(raw))); status != 1 {
				t.Fatalf("native publisher status = %d", status)
			}
			return &success[0]
		},
	}}
	if err := p.activate(42, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	for _, directory := range active.Roots {
		marker, err := os.ReadFile(filepath.Join(directory.Path, "marker"))
		if err != nil || string(marker) != "new" {
			t.Fatalf("published marker = %q, err = %v", marker, err)
		}
	}
	for _, file := range files {
		if _, err := file.Stat(); err != nil {
			t.Fatalf("publisher closed a borrowed descriptor: %v", err)
		}
	}
}
