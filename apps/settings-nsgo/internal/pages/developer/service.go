package developer

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/developer/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// Restart methods the settings host serves: Linux's restarts IBus or reloads the Fcitx5 addon (settings-host linux_setup.rs); a Windows shell module may serve windows.restart_input_method, which writes RestartServer to the Server's pipe.
const (
	MethodLinuxRestart   = "linux.restart_input_method"
	MethodWindowsRestart = "windows.restart_input_method"
)

// serviceGroup is 输入法服务 where the host restarts its input method (HostCapabilities.restart_input_method): a restart on Linux and Windows, the input source repair on macOS, which installs into a system directory with an administrator prompt on the AppKit main thread and so runs in the legacy settings.
func serviceGroup(cx *core.Scope, c caps.Caps) core.Node {
	if !c.Bool("restart_input_method", false) {
		return nil
	}
	client := rust.Use(cx)
	status := core.NewSignal(cx, "")
	problem := core.NewSignal(cx, "")
	busy := core.NewSignal(cx, false)
	switch c.Platform {
	case hostenv.PlatformMacOS:
		if !c.Can(platform.CanOpenLegacy) {
			return nil
		}
		return row.Group{Title: locales.ServiceGroup(cx), Help: []string{locales.ServiceHelpMacOS(cx)}, TestID: "service", Rows: []core.Node{
			row.Row{Title: locales.Repair(cx), Problem: problem.Get, TestID: "repair",
				Control: ui.Button{Text: locales.RepairButton(cx), Variant: ui.ButtonSecondary, TestID: "repair-button", OnPress: func() {
					problem.Set("")
					legacy.Open(cx, legacy.Route(ID), func(err error) {
						if err != nil {
							problem.Set(locales.LegacyFailed(cx, err.Error()))
						}
					})
				}}},
		}}
	case hostenv.PlatformLinux, hostenv.PlatformWindows:
	default:
		return nil
	}
	method, help, done := MethodLinuxRestart, locales.ServiceHelpLinux(cx), locales.RestartRequestedLinux(cx)
	if c.Platform == hostenv.PlatformWindows {
		method, help, done = MethodWindowsRestart, locales.ServiceHelpWindows(cx), locales.RestartRequested(cx)
	}
	if client == nil || !client.Has(method) {
		return nil
	}
	return row.Group{Title: locales.ServiceGroup(cx), Help: []string{help}, TestID: "service", Rows: []core.Node{
		row.Row{Title: locales.Restart(cx), Status: status.Get, Problem: problem.Get, TestID: "restart",
			Control: appinfo.Button{Text: func() string { return locales.RestartButton(cx) }, Variant: ui.ButtonSecondary, Disabled: busy.Get,
				TestID: "restart-button", OnPress: func() {
					busy.Set(true)
					status.Set("")
					problem.Set("")
					rust.Do(cx, func(ctx context.Context) error {
						job, err := client.Start(ctx, method, nil)
						if err != nil {
							return err
						}
						return job.Wait(ctx, nil)
					}, func(err error) {
						busy.Set(false)
						if err != nil {
							problem.Set(locales.RestartFailed(cx))
							return
						}
						status.Set(done)
					})
				}}},
	}}
}
