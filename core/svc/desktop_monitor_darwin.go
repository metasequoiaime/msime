//go:build darwin

package svc

import (
	"errors"
	"msime/core/base/pathtrust"
	"msime/core/desktopmonitor"
	"msime/core/edition"
	"msime/core/platform/macos"
	"os"
	"path/filepath"
	"time"
)

// desktopMonitorOwnedIdentity 只让以标准 locator 启动的打包设置应用配置全局语音。
func desktopMonitorOwnedIdentity(p HostParams, lookup func(string) (string, bool), executable string) *edition.MacosIdentity {
	_, ibus := lookup("MSIME_IBUS_OPTIONS")
	_, state := lookup("MSIME_CLIENT_STATE_DIR")
	if !macos.IsBundleExecutable(executable) || ibus || state {
		return nil
	}
	ed := p.Edition
	if ed == nil && p.HostOptionsPath != "" {
		if doc, ok := ReadHostOptions(p.HostOptionsPath); ok {
			ed = edition.OfHostOptions(doc)
		}
	}
	if ed == nil {
		ed = edition.Full()
	}
	identity := ed.Macos()
	if identity == nil {
		return nil
	}
	home, _ := lookup("HOME")
	if !pathtrust.IsAbs(home) {
		return nil
	}
	locator := filepath.Join(home, "Library/Application Support", identity.SettingsBundleID, "runtime-options.json")
	launched, present := lookup("MSIME_CLIENT_HOST_OPTIONS")
	if present && launched == "" {
		return nil
	}
	for _, path := range []string{p.HostOptionsPath, launched} {
		if path == "" {
			continue
		}
		a, ae := filepath.EvalSymlinks(path)
		b, be := filepath.EvalSymlinks(locator)
		if ae == nil && be == nil {
			if a != b {
				return nil
			}
		} else if !pathtrust.Same(path, locator) {
			return nil
		}
	}
	return identity
}

func desktopMonitorNativeSources(explicit bool, d *Deps) desktopMonitorSources {
	s := desktopMonitorSources{interval: desktopmonitor.PollInterval, pasteboard: macos.ClipboardSnapshot, wait: desktopMonitorTimerWait}
	if explicit {
		return s
	}
	p, ok := d.HostParams()
	if !ok {
		return s
	}
	executable, _ := os.Executable()
	identity := desktopMonitorOwnedIdentity(p, os.LookupEnv, executable)
	if identity == nil {
		return s
	}
	s.configure = func(enabled bool) error {
		bundle, err := macos.GlobalVoiceBundle(filepath.Join(d.Getenv("HOME"), "Library/Input Methods"), "/Library/Input Methods", identity)
		if err != nil {
			return errors.New("input_method_missing")
		}
		return macos.ConfigureGlobalVoiceAt(bundle, identity.InputMethodName, enabled, 25*time.Second)
	}
	return s
}
