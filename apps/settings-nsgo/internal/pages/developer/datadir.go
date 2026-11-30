package developer

import (
	"context"
	"time"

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

// Data directory methods of the Linux settings host (linux_data_directory.rs). The move is a job: it stops the input method first (the quiesce lease and the exclusive dictionary lock hold the IBus and Fcitx5 hosts off the user directory for the whole copy), moves, and restarts it while still held.
const (
	MethodDataDirectoryStatus = "linux.data_directory_status"
	MethodDataDirectoryMove   = "linux.data_directory_move"
)

// DataDirectory is where the shared state lives.
type DataDirectory struct {
	Path      string `json:"path"`
	IsDefault bool   `json:"isDefault"`
}

// MoveResult is linux.data_directory_move's value.
type MoveResult struct {
	Path                 string `json:"path"`
	IsDefault            bool   `json:"isDefault"`
	RetainedOldData      bool   `json:"retainedOldData"`
	InputMethodRestarted bool   `json:"inputMethodRestarted"`
}

// closeDelay is how long the window stays after a move, which leaves it holding the old paths: a moment, or long enough to read what to do when the input method did not restart (the Tauri shell's exit delays).
func closeDelay(restarted bool) time.Duration {
	if restarted {
		return 500 * time.Millisecond
	}
	return 5 * time.Second
}

// moveFailure is what the page says about a failed move (use-data-directory.ts).
func moveFailure(cx *core.Scope, err error) string {
	switch {
	case rust.IsCode(err, "data_directory_not_empty"):
		return locales.NotEmpty(cx)
	case rust.IsCode(err, "data_directory_invalid"):
		return locales.InvalidTarget(cx)
	case rust.IsCode(err, "data_directory_busy"):
		return locales.Busy(cx)
	}
	return locales.MoveFailed(cx)
}

// dataGroup is 数据目录 on macOS and Linux. Linux reads and moves it here; macOS moves it with its input method stopped through AppKit, which only the legacy settings can do.
func dataGroup(cx *core.Scope, c caps.Caps) core.Node {
	switch c.Platform {
	case hostenv.PlatformMacOS:
		if !c.Can(platform.CanOpenLegacy) {
			return nil
		}
		problem := core.NewSignal(cx, "")
		return row.Group{Title: locales.DataGroup(cx), Help: []string{locales.DataGroupHelp(cx)}, TestID: "data", Rows: []core.Node{
			row.Row{Title: locales.CurrentDirectory(cx), Status: func() string { return hostenv.UsePaths(cx).StateDirectory }, Problem: problem.Get, TestID: "data-directory",
				Control: ui.Button{Text: locales.ChangeInLegacy(cx), Variant: ui.ButtonSecondary, TestID: "data-directory-button", OnPress: func() {
					problem.Set("")
					legacy.Open(cx, legacy.Route(ID), func(err error) {
						if err != nil {
							problem.Set(locales.LegacyFailed(cx, err.Error()))
						}
					})
				}}},
		}}
	case hostenv.PlatformLinux:
	default:
		return nil
	}
	client := rust.Use(cx)
	if client == nil || !client.Has(MethodDataDirectoryStatus) || !client.Has(MethodDataDirectoryMove) {
		return nil
	}
	current := core.NewSignal[*DataDirectory](cx, nil)
	result := core.NewSignal(cx, "")
	problem := core.NewSignal(cx, "")
	busy := core.NewSignal(cx, true)
	rust.Do(cx, func(ctx context.Context) error {
		var d DataDirectory
		if err := client.Call(ctx, MethodDataDirectoryStatus, nil, &d); err != nil {
			return err
		}
		cx.Post(func() { current.Set(&d) })
		return nil
	}, func(err error) {
		busy.Set(false)
		if err != nil {
			problem.Set(locales.StatusFailed(cx))
		}
	})
	move := func(target string) {
		busy.Set(true)
		var moved MoveResult
		rust.Do(cx, func(ctx context.Context) error {
			job, err := client.Start(ctx, MethodDataDirectoryMove, map[string]string{"target": target})
			if err != nil {
				return err
			}
			return job.Wait(ctx, &moved)
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				problem.Set(moveFailure(cx, err))
				return
			}
			current.Set(&DataDirectory{Path: moved.Path, IsDefault: moved.IsDefault})
			note := ""
			if !moved.InputMethodRestarted {
				note = locales.RestartNote(cx)
			}
			if moved.RetainedOldData {
				result.Set(locales.MovedRetained(cx, note))
			} else {
				result.Set(locales.Moved(cx, note))
			}
			// The settings host still holds the old paths, so the window closes, as the Tauri window does.
			cx.Run(func() { cx.AfterFunc(closeDelay(moved.InputMethodRestarted), cx.Quit) })
		})
	}
	choose := func() {
		if busy.GetUntracked() {
			return
		}
		result.Set("")
		problem.Set("")
		cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
			if err != nil {
				problem.Set(locales.PickerFailed(cx, err.Error()))
				return
			}
			if len(dirs) == 0 || dirs[0].Path == "" {
				return
			}
			target := dirs[0].Path
			cx.ShowAlert(core.AlertConfig{Title: locales.MoveTitle(cx), Message: locales.MoveMessage(cx, target), Cancelable: true,
				Actions: []core.AlertAction{{Label: locales.Cancel(cx), Role: core.AlertCancel}, {Label: locales.MoveConfirm(cx)}}}, func(index int) {
				if index == 1 {
					move(target)
				}
			})
		})
	}
	help := []string{locales.DataGroupHelp(cx), locales.DataGroupHelpLinux(cx)}
	return row.Group{Title: locales.DataGroup(cx), Help: help, Note: result.Get, TestID: "data", Rows: []core.Node{
		row.Row{Title: locales.CurrentDirectory(cx), TestID: "data-directory", Problem: problem.Get,
			Status: func() string {
				d := current.Get()
				if d == nil {
					return locales.Reading(cx)
				}
				if d.IsDefault {
					return d.Path + locales.DefaultSuffix(cx)
				}
				return d.Path
			},
			Control: appinfo.Button{Text: func() string {
				if busy.Get() {
					if current.Get() == nil {
						return locales.Reading(cx)
					}
					return locales.Moving(cx)
				}
				return locales.Choose(cx)
			}, Variant: ui.ButtonSecondary, Disabled: func() bool { return busy.Get() || current.Get() == nil }, TestID: "data-directory-button", OnPress: choose}},
	}}
}

// uninstallGroup is 卸载 on macOS, which removes the input source with the AppKit main thread and an administrator prompt: the legacy settings do it.
func uninstallGroup(cx *core.Scope, c caps.Caps) core.Node {
	if c.Platform != hostenv.PlatformMacOS || !c.Can(platform.CanOpenLegacy) {
		return nil
	}
	problem := core.NewSignal(cx, "")
	return row.Group{Title: locales.UninstallGroup(cx), TestID: "uninstall", Rows: []core.Node{
		row.Row{Title: locales.Uninstall(cx), Help: []string{locales.UninstallHelp(cx)}, Problem: problem.Get, TestID: "uninstall-row",
			Control: ui.Button{Text: locales.OpenLegacy(cx), Variant: ui.ButtonSecondary, TestID: "uninstall-button", OnPress: func() {
				problem.Set("")
				legacy.Open(cx, legacy.Route(ID), func(err error) {
					if err != nil {
						problem.Set(locales.LegacyFailed(cx, err.Error()))
					}
				})
			}}},
	}}
}
