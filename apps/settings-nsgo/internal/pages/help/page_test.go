package help_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/pages/help"
	"msime/settings-nsgo/internal/platform"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestMacOSShowsItsCardsAndTheSite(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformMacOS, Can: []platform.Capability{platform.CanOpenURL}}, nil, help.New)
	for _, text := range []string{"开始输入", "候选词释义", "遇到问题", "Option+Shift+H", "输入菜单里没有"} {
		f.App.Find("text:" + text)
	}
	if f.App.Exists("text:联网与凭据") || f.App.Exists("text:Ctrl+Shift+F") {
		t.Error("Linux rows show on macOS")
	}
	f.App.Press("documentation-button")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 1 })
	if got := f.Shell.URLs()[0]; got != appinfo.DocumentationURL {
		t.Errorf("opened %s", got)
	}
}

func TestLinuxNamesThisEditionAndItsCommand(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux,
		Host: map[string]any{"edition": map[string]any{"id": "wubi", "display_name": "水杉五笔", "input_schemes": []string{"wubi"}}}}, nil, help.New)
	f.App.Find("text:联网与凭据")
	f.App.Find("text:Ctrl+Shift+F")
	found := false
	for _, text := range f.App.Texts() {
		if strings.Contains(text, "msime-linux-wubi-setup --update --download") {
			found = true
		}
	}
	if !found {
		t.Errorf("the update answer does not name the edition's command: %v", f.App.Texts())
	}
	if f.App.Exists("documentation") {
		t.Error("the site row shows where URLs cannot open")
	}
}

func TestAnEditionWithoutChineseHasNoChineseChords(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux,
		Host: map[string]any{"edition": map[string]any{"id": "japanese", "display_name": "水杉日语", "input_schemes": []string{"japanese"}}}}, nil, help.New)
	f.App.Find("card-a")
	if f.App.Exists("text:Ctrl+Shift+F") || f.App.Exists("text:Ctrl+.") {
		t.Error("the Chinese chords show for an edition without Chinese")
	}
}

func TestPhonesOpenTheSystemKeyboardSettings(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformIOS, Can: []platform.Capability{platform.CanCallNative, platform.CanOpenURL}}, nil, help.New)
	f.App.Find("full-access")
	f.App.Press("system-keyboard-button")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.Native()) == 1 })
	if got := f.Shell.Native()[0]; got != platform.NativeOpenIMESettings {
		t.Errorf("native call %s", got)
	}
	if f.App.Exists("text:Option+Shift+H") {
		t.Error("macOS cards show on a phone")
	}
}

func TestWindowsShowsTheGeneralGuide(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformWindows}, nil, help.New)
	f.App.Find("text:快速上手")
	f.App.Find("text:基本功能")
	if f.App.Exists("system-keyboard") || f.App.Exists("text:输入权限") {
		t.Error("phone rows show on Windows")
	}
}
