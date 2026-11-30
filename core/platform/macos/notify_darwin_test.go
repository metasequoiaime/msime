//go:build darwin

package macos_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"msime/core/edition"
	"msime/core/platform/macos"
)

// TestMacosNotifyATestProcessNeverReachesTheInstalledInputMethod is a_test_process_never_reaches_the_installed_input_method (crates/settings-host/src/macos_typing_statistics.rs:122-137): this test binary is not a bundle executable, an application bundle's main executable is, and a tool or another kind of bundle is not.
func TestMacosNotifyATestProcessNeverReachesTheInstalledInputMethod(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if macos.IsBundleExecutable(executable) {
		t.Errorf("%s is a bundle executable", executable)
	}
	if macos.RunningFromAppBundle() {
		t.Error("a test binary runs from an application bundle")
	}
	if !macos.IsBundleExecutable("/Applications/MSIME Settings.app/Contents/MacOS/MSIME Settings") {
		t.Error("the settings app's executable is not a bundle executable")
	}
	for _, path := range []string{
		"/work/target/debug/msime-host-bridge",
		"/work/Tool.bundle/Contents/MacOS/tool",
		// Rust's Path has no extension for a name that starts with its only dot.
		"/work/.app/Contents/MacOS/tool",
		"/work/App.app/Contents/Resources/tool",
		"/work/App.app/Other/MacOS/tool",
		"Contents/MacOS/tool",
		"/MacOS/tool",
		"tool",
		"",
	} {
		if macos.IsBundleExecutable(path) {
			t.Errorf("%q is a bundle executable", path)
		}
	}
}

// TestMacosNotifyNamesFollowTheEdition is edition_notification_name (crates/host-macos/src/lib.rs:74-84): full keeps the base name, every other edition appends its id.
func TestMacosNotifyNamesFollowTheEdition(t *testing.T) {
	if got := macos.EditionNotificationName(macos.TypingStatisticsNotification, edition.Full()); got != "MetasequoiaTypingStatisticsEnabledChangedNotification" {
		t.Errorf("full: %q", got)
	}
	wubi := edition.ByID("wubi")
	if wubi == nil {
		t.Fatal("no wubi edition")
	}
	if got := macos.EditionNotificationName(macos.DictionaryMaintenanceNotification, wubi); got != "MSIMEDictionaryMaintenanceWillBeginNotification.wubi" {
		t.Errorf("wubi: %q", got)
	}
}

// TestMacosNotifyPostingReachesFoundation posts both notifications under a name no process listens for, so the purego calls are exercised without reaching any input method; empty names and names with a NUL post nothing.
func TestMacosNotifyPostingReachesFoundation(t *testing.T) {
	name := fmt.Sprintf("app.msime.macosnotifytest.%d.%d", os.Getpid(), time.Now().UnixNano())
	macos.PostTypingStatisticsEnabled(name, true)
	macos.PostTypingStatisticsEnabled(name, false)
	macos.PostDictionaryMaintenance(name)
	macos.PostDictionaryMaintenance("")
	macos.PostTypingStatisticsEnabled(name+"\x00", true)
}
