//go:build darwin

package macos_test

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/platform/macos"
)

// TestMacosAppsTheBundleLookupsAnswerAsFilePickerDoes is host-macos's file_picker_test.mm checks of the lookups (crates/host-macos/native/file_picker_test.mm:76-91), over purego: Calculator's identifier and name, nothing for a folder, a missing path or a NUL, and an application looked up by identifier.
func TestMacosAppsTheBundleLookupsAnswerAsFilePickerDoes(t *testing.T) {
	calculator := "/System/Applications/Calculator.app"
	if id, ok := macos.BundleIdentifierAt(calculator); !ok || id != "com.apple.calculator" {
		t.Errorf("Calculator's identifier %q %v", id, ok)
	}
	if name, ok := macos.DisplayNameAt(calculator); !ok || name == "" {
		t.Errorf("Calculator's name %q %v", name, ok)
	}
	if name, ok := macos.ApplicationName("com.apple.calculator"); !ok || name == "" {
		t.Errorf("Calculator by identifier %q %v", name, ok)
	}
	folder := t.TempDir()
	bundle := filepath.Join(folder, "Fake.app", "Contents")
	if err := os.MkdirAll(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>app.msime.macostest.fake</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(bundle, "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, ok := macos.BundleIdentifierAt(filepath.Join(folder, "Fake.app")); !ok || id != "app.msime.macostest.fake" {
		t.Errorf("a fabricated bundle %q %v", id, ok)
	}
	for _, path := range []string{"/System", filepath.Join(folder, "Missing.app"), "", "/System\x00/Applications/Calculator.app"} {
		if id, ok := macos.BundleIdentifierAt(path); ok {
			t.Errorf("%q has the identifier %q", path, id)
		}
	}
	for _, path := range []string{filepath.Join(folder, "Missing.app"), "", calculator + "\x00"} {
		if name, ok := macos.DisplayNameAt(path); ok {
			t.Errorf("%q has the name %q", path, name)
		}
	}
	for _, id := range []string{"app.msime.macostest.not-installed", "", "com.apple.calculator\x00"} {
		if name, ok := macos.ApplicationName(id); ok {
			t.Errorf("%q is installed as %q", id, name)
		}
	}
}
