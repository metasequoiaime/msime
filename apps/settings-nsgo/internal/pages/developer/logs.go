package developer

import (
	"context"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/developer/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The diagnostic_log members of the preferences. They belong to this machine: no cloud sync, no settings file.
const (
	ServerLogKey     = "diagnostic_log.server"
	TSFLogKey        = "diagnostic_log.tsf"
	CLICandidatesKey = "diagnostic_log.command_line_candidates"
)

// LogDirectory is where the host writes its diagnostic log: the state directory (diagnostic.log on macOS and Linux), its logs folder on Windows (server.log).
func LogDirectory(platformName string, paths hostenv.Paths) string {
	dir := paths.StateDirectory
	if dir == "" {
		dir = paths.PreferencesDirectory
	}
	if dir == "" {
		return ""
	}
	if platformName == hostenv.PlatformWindows {
		return filepath.Join(dir, "logs")
	}
	return dir
}

// logsGroup is 诊断日志 (diagnostic-logs-section.tsx): the host's log switch, its folder, and the TSF side's switch on Windows.
func logsGroup(cx *core.Scope, c caps.Caps) core.Node {
	store := prefs.Use(cx)
	shell := platform.Use(cx)
	paths := hostenv.UsePaths(cx)
	var title, help, reveal, failed string
	switch c.Platform {
	case hostenv.PlatformLinux:
		title, help, reveal, failed = locales.LogLinux(cx), locales.LogLinuxHelp(cx), locales.ShowInFiles(cx), locales.LogOpenFailedLinux(cx)
	case hostenv.PlatformMacOS:
		title, help, reveal, failed = locales.LogMacOS(cx), locales.LogMacOSHelp(cx), locales.ShowInFinder(cx), locales.LogOpenFailedMacOS(cx)
	default:
		title, help, reveal, failed = locales.LogWindows(cx), locales.LogWindowsHelp(cx), locales.OpenLogDirectory(cx), locales.LogOpenFailed(cx)
	}
	disabled := func() bool { return store == nil || store.State() != prefs.Ready }
	value := func(key string) func() bool {
		if store == nil {
			return func() bool { return false }
		}
		return prefs.Bool(store, key, false)
	}
	set := func(key string) func(bool) {
		return func(on bool) {
			if store != nil {
				store.Set(key, on)
			}
		}
	}
	rows := []core.Node{switchrow.Row{Title: title, Help: []string{help}, Checked: value(ServerLogKey), OnChange: set(ServerLogKey), Disabled: disabled, TestID: "server-log"}}
	if dir := LogDirectory(c.Platform, paths); dir != "" && shell != nil && shell.Can(platform.CanOpenDirectory) {
		problem := core.NewSignal(cx, "")
		rows = append(rows, row.Row{Title: locales.LogFile(cx), Help: []string{locales.LogFileHelp(cx)}, Problem: problem.Get, TestID: "log-file",
			Control: ui.Button{Text: reveal, Variant: ui.ButtonSecondary, TestID: "log-file-button", OnPress: func() {
				problem.Set("")
				rust.Do(cx, func(ctx context.Context) error { return shell.OpenDirectory(ctx, dir) }, func(err error) {
					if err != nil {
						problem.Set(failed)
					}
				})
			}}})
	}
	if c.Platform == hostenv.PlatformWindows {
		rows = append(rows, switchrow.Row{Title: locales.LogTSF(cx), Help: []string{locales.LogTSFHelp(cx)}, Checked: value(TSFLogKey), OnChange: set(TSFLogKey), Disabled: disabled, TestID: "tsf-log"})
	}
	return row.Group{Title: locales.LogsGroup(cx), Rows: rows, TestID: "logs"}
}

// cliGroup is 命令行工具: the switch that lets the packaged msime command (msime-mcp.exe on Windows) read candidates, off unless the user turns it on.
func cliGroup(cx *core.Scope, c caps.Caps) core.Node {
	store := prefs.Use(cx)
	command := "msime candidates"
	if c.Platform == hostenv.PlatformWindows {
		command = "msime-mcp candidates"
	}
	checked := func() bool { return false }
	if store != nil {
		checked = prefs.Bool(store, CLICandidatesKey, false)
	}
	return row.Group{Title: locales.CliGroup(cx), TestID: "cli", Rows: []core.Node{
		switchrow.Row{Title: locales.CliCandidates(cx), Help: []string{locales.CliCandidatesHelp(cx, command)}, TestID: "cli-candidates",
			Checked: checked, Disabled: func() bool { return store == nil || store.State() != prefs.Ready },
			OnChange: func(on bool) {
				if store != nil {
					store.Set(CLICandidatesKey, on)
				}
			}},
	}}
}
