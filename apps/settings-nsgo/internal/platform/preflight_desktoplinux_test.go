//go:build linux && !android

package platform

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCheckGTKVersionNeedsGTK414(t *testing.T) {
	for _, v := range [][2]uint32{{4, 14}, {4, 15}, {4, 20}} {
		if err := checkGTKVersion(v[0], v[1]); err != nil {
			t.Errorf("GTK %d.%d refused: %v", v[0], v[1], err)
		}
	}
	// Debian bookworm's 4.8, Ubuntu 22.04's 4.6, 4.12, GTK 3 and a future GTK 5 all go to the Tauri shell.
	for _, v := range [][2]uint32{{4, 8}, {4, 6}, {4, 12}, {4, 13}, {3, 24}, {5, 0}} {
		if err := checkGTKVersion(v[0], v[1]); err == nil {
			t.Errorf("GTK %d.%d accepted", v[0], v[1])
		}
	}
}

func TestProbeGTKLoadsEveryLibraryOfNSGosBackend(t *testing.T) {
	var opened []string
	missing := "libpangocairo-1.0.so.0"
	dlopen := func(name string, _ int) (uintptr, error) {
		opened = append(opened, name)
		if strings.HasPrefix(name, "libpangocairo") {
			return 0, errors.New(name + ": cannot open shared object file")
		}
		return 1, nil
	}
	dlsym := func(uintptr, string) (uintptr, error) { return 0, errors.New("unreachable") }
	err := probeGTK(dlopen, dlsym)
	if err == nil || !strings.Contains(err.Error(), "PangoCairo is missing") {
		t.Fatalf("probeGTK without PangoCairo = %v", err)
	}
	// Each library's candidates are the ones NSGo's gtk.go tries, in its order, and the probe stops at the first library that is missing.
	want := []string{
		"libgtk-4.so.1", "libglib-2.0.so.0", "libgobject-2.0.so.0", "libgio-2.0.so.0", "libpango-1.0.so.0",
		missing, "libpangocairo-1.0.so",
	}
	if !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
}

func TestProbeGTKNeedsTheVersionFunctions(t *testing.T) {
	dlopen := func(string, int) (uintptr, error) { return 1, nil }
	dlsym := func(_ uintptr, name string) (uintptr, error) { return 0, errors.New(name + ": undefined symbol") }
	if err := probeGTK(dlopen, dlsym); err == nil || !strings.Contains(err.Error(), "gtk_get_major_version") {
		t.Errorf("probeGTK without the version functions = %v", err)
	}
}
