//go:build unix

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func datadirCopyOpen(t *testing.T, path string) *Directory {
	t.Helper()
	directory, err := OpenPrivateDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := directory.Close(); err != nil {
			t.Error(err)
		}
	})
	return directory
}

func TestDataDirStorageCopyPreservesBytesModesAndHardlinks(t *testing.T) {
	root := t.TempDir()
	source, destination := filepath.Join(root, "source"), filepath.Join(root, "destination")
	for _, path := range []string{source, destination} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []os.FileMode{0640, 0750, 0700 | os.ModeSetuid | os.ModeSetgid | os.ModeSticky} {
		name := mode.String()
		path := filepath.Join(source, name)
		if err := os.WriteFile(path, []byte("synthetic\x00binary\xff"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if err := CopyRegularFileAt(datadirCopyOpen(t, source), name, datadirCopyOpen(t, destination), name); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(destination, name))
		if err != nil || string(data) != "synthetic\x00binary\xff" {
			t.Fatalf("bytes: %q, %v", data, err)
		}
		original, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := os.Stat(filepath.Join(destination, name))
		if err != nil {
			t.Fatal(err)
		}
		if copied.Mode() != original.Mode() {
			t.Fatalf("mode %v; want %v", copied.Mode(), original.Mode())
		}
	}
	if err := os.WriteFile(filepath.Join(source, "hardlink-source"), []byte("linked"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(source, "hardlink-source"), filepath.Join(source, "hardlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source, 0777); err != nil {
		t.Fatal(err)
	}
	if err := CopyRegularFileAt(datadirCopyOpen(t, source), "hardlink", datadirCopyOpen(t, destination), "hardlink"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "hardlink"))
	if err != nil || string(data) != "linked" {
		t.Fatalf("hardlink: %q, %v", data, err)
	}
}

func TestDataDirStorageCopyRefusesLinksFifoDevicesAndExistingTargets(t *testing.T) {
	root := t.TempDir()
	source, destination := datadirCopyOpen(t, root), datadirCopyOpen(t, root)
	if err := os.WriteFile(filepath.Join(root, "regular"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "existing"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CopyRegularFileAt(source, "regular", destination, "existing"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing target: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "existing"))
	if err != nil || string(data) != "keep" {
		t.Fatalf("existing bytes: %q, %v", data, err)
	}
	if err := os.Symlink(filepath.Join(root, "regular"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "fifo"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "fifo"} {
		start := time.Now()
		if err := CopyRegularFileAt(source, name, destination, "out-"+name); err == nil {
			t.Fatalf("copied %s", name)
		}
		if time.Since(start) > time.Second {
			t.Fatalf("copy of %s blocked", name)
		}
		if _, err := os.Lstat(filepath.Join(root, "out-"+name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created failed output %s: %v", name, err)
		}
	}
	if err := CopyRegularFileAt(datadirCopyOpen(t, filepath.Dir(os.DevNull)), filepath.Base(os.DevNull), destination, "device"); err == nil {
		t.Fatal("copied device")
	}
}

func TestDataDirStorageCopyStaysOnOpenedDirectoryInodes(t *testing.T) {
	root := t.TempDir()
	source, destination, outside := filepath.Join(root, "source"), filepath.Join(root, "destination"), filepath.Join(root, "outside")
	for _, path := range []string{source, destination, outside} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "file"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	openedSource, openedDestination := datadirCopyOpen(t, source), datadirCopyOpen(t, destination)
	for _, path := range []string{source, destination} {
		if err := os.Rename(path, path+"-moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
	}
	if err := CopyRegularFileAt(openedSource, "file", openedDestination, "file"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination+"-moved", "file"))
	if err != nil || string(data) != "original" {
		t.Fatalf("copy: %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(outside, "file")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside modified: %v", err)
	}
}
