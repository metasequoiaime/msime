//go:build darwin

package macos

import (
	"msime/core/edition"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGlobalVoiceLookupRejectsAliasesAndPrefersUser(t *testing.T) {
	root := t.TempDir()
	user, system := filepath.Join(root, "user"), filepath.Join(root, "system")
	identity := edition.Full().Macos()
	for _, dir := range []string{filepath.Join(user, identity.InputMethodBundleName()), filepath.Join(system, identity.InputMethodBundleName())} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := GlobalVoiceBundle(user, system, identity); err != nil || got != filepath.Join(user, identity.InputMethodBundleName()) {
		t.Fatalf("%s %v", got, err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(user, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := GlobalVoiceBundle(alias, system, identity); err == nil {
		t.Fatal("alias accepted")
	}
}

func TestGlobalVoiceHelperReceivesNoOverridesAndHasBoundedLifetime(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "Synthetic.app")
	exe := filepath.Join(bundle, "Contents/MacOS/helper")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	agent := filepath.Join(bundle, globalvoiceAgent)
	if err := os.MkdirAll(filepath.Dir(agent), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(root, "record")
	script := "#!/bin/sh\nprintf '%s|%s|%s|%s' \"$2\" \"${MSIME_CLIENT_HOST_OPTIONS-unset}\" \"${MSIME_IBUS_OPTIONS-unset}\" \"${MSIME_CLIENT_STATE_DIR-unset}\" > '" + record + "'\n"
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"MSIME_CLIENT_HOST_OPTIONS", "MSIME_IBUS_OPTIONS", "MSIME_CLIENT_STATE_DIR"} {
		t.Setenv(key, "synthetic")
	}
	if err := ConfigureGlobalVoiceAt(bundle, "helper", true, time.Second); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(record)
	if err != nil || string(got) != "enable|unset|unset|unset" {
		t.Fatalf("%s %v", got, err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	err = ConfigureGlobalVoiceAt(bundle, "helper", false, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "background_setup_timeout") || time.Since(started) > time.Second {
		t.Fatal(err)
	}
}
