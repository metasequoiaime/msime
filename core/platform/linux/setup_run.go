//go:build linux && !android

package linux

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"msime/core/edition"
)

// This file runs msime-linux-setup and the framework tools as crates/client-services/src/linux_setup.rs does (:389-871). The script and every helper but the settings tools run in a process group of their own, so a child that inherits their output cannot outlive the request or hold the readers open; every wait has a deadline. Where Rust blocks a thread, these take a context as well: when it ends (job.cancel, or the core closing every job) the process and its group are killed at once, so no child outlives a cancelled job or a closed core.

// SetupTimeout bounds a first setup or a dictionary update: the first download is about 320 MB, and a stalled mirror must still end the run rather than leave the page busy forever (linux_setup.rs:23-24).
const SetupTimeout = 30 * time.Minute

const (
	// setupMaxLineBytes cuts an overlong output line instead of buffering it without limit (linux_setup.rs:25).
	setupMaxLineBytes = 2048
	// setupMaxLines is how many lines of stdout and stderr together reach the caller (linux_setup.rs:26).
	setupMaxLines = 2000
	// setupStatusTimeout bounds --status --json, which may wait on the D-Bus services of both frameworks (linux_setup.rs:46-47).
	setupStatusTimeout = 40 * time.Second
	// setupDownloadsTimeout bounds --list-downloads --json, which only reads the packaged lock file (linux_setup.rs:48-49).
	setupDownloadsTimeout = 10 * time.Second
	// setupLaunchCheck is how long a launched settings tool must keep running, or exit successfully, to count as opened (linux_setup.rs:50-51).
	setupLaunchCheck = 300 * time.Millisecond
	// setupGnomeSettings is GNOME's settings application (linux_setup.rs:52).
	setupGnomeSettings = "gnome-control-center"
)

// SetupLine is one line the script printed (linux_setup.rs:219-224): Error when it came on stderr.
type SetupLine struct {
	Text  string
	Error bool
}

// SetupReadLines splits stream into lossy, bounded lines (linux_setup.rs:389-409): a line longer than 2048 bytes is cut and its rest read as the next line, the line feeds and carriage returns that end a line are removed, and the last line is emitted without a line feed too. A read error ends the stream, dropping the line it interrupted.
func SetupReadLines(stream io.Reader, emit func(string)) {
	reader := bufio.NewReader(stream)
	buffer := make([]byte, 0, setupMaxLineBytes)
	for {
		buffer = buffer[:0]
		for len(buffer) < setupMaxLineBytes {
			b, err := reader.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) && len(buffer) > 0 {
					emit(SetupLossy(string(setupTrimLineEnd(buffer))))
				}
				return
			}
			buffer = append(buffer, b)
			if b == '\n' {
				break
			}
		}
		emit(SetupLossy(string(setupTrimLineEnd(buffer))))
	}
}

func setupTrimLineEnd(line []byte) []byte {
	for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
		line = line[:len(line)-1]
	}
	return line
}

// setupCommand is Command::new(program).args(arguments): a bare name is looked up on PATH, as Rust's Command does, a match in a relative PATH entry included.
func setupCommand(program string, arguments []string) *exec.Cmd {
	cmd := exec.Command(program, arguments...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil
	}
	return cmd
}

// setupEnded is how a waited-for child ended.
type setupEnded int

const (
	setupExited    setupEnded = iota // it exited by itself
	setupTimedOut                    // the deadline passed and it was killed
	setupCancelled                   // ctx ended and it was killed
)

// setupWait waits for cmd, started, until timeout or ctx's end; then, or on any other failure to wait, it kills the child, reaps it and reports which. On every path the child's process group is killed afterwards when group is true, ending whatever the child left running in it.
func setupWait(ctx context.Context, cmd *exec.Cmd, timeout time.Duration, group bool) (setupEnded, error) {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ended, err := setupExited, error(nil)
	select {
	case err = <-done:
	case <-timer.C:
		_ = cmd.Process.Kill()
		err = <-done
		ended = setupTimedOut
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		err = <-done
		ended = setupCancelled
	}
	if group {
		setupKillGroup(cmd.Process.Pid)
	}
	return ended, err
}

// SetupRun runs program with arguments and hands every line of its stdout and stderr to emit as it is printed, at most 2000 lines, waiting at most timeout (run_setup, linux_setup.rs:411-479). The run has MSIME_LINUX_SETUP_REPORT=1 and PYTHONUNBUFFERED=1 (a piped Python stdout is block-buffered, so the page would see nothing until the end), stdin from /dev/null, and a process group of its own, killed once the script ends so a child that inherited the output cannot hold it open. emit is called from two goroutines at once, and never after SetupRun returns.
//
// Errors are *SetupError: setup_unavailable when it cannot start, setup_failed when it exits unsuccessfully, setup_timeout when the deadline passed. When ctx ends first the script is killed and the run is setup_failed, as the script killed by a signal would be; Rust cannot cancel a run.
func SetupRun(ctx context.Context, program string, arguments []string, timeout time.Duration, emit func(SetupLine)) error {
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		return setupFail("setup_unavailable")
	}
	stderrRead, stderrWrite, err := os.Pipe()
	if err != nil {
		stdoutRead.Close()
		stdoutWrite.Close()
		return setupFail("setup_unavailable")
	}
	cmd := setupCommand(program, arguments)
	cmd.Env = append(os.Environ(), SetupReportEnv+"=1", "PYTHONUNBUFFERED=1")
	cmd.SysProcAttr = setupOwnGroup()
	cmd.Stdout, cmd.Stderr = stdoutWrite, stderrWrite
	err = cmd.Start()
	stdoutWrite.Close()
	stderrWrite.Close()
	if err != nil {
		stdoutRead.Close()
		stderrRead.Close()
		return setupFail("setup_unavailable")
	}
	var emitted atomic.Int64
	var readers sync.WaitGroup
	for _, stream := range []struct {
		file  *os.File
		error bool
	}{{stdoutRead, false}, {stderrRead, true}} {
		readers.Add(1)
		go func() {
			defer readers.Done()
			defer stream.file.Close()
			SetupReadLines(stream.file, func(text string) {
				if emitted.Add(1) <= setupMaxLines {
					emit(SetupLine{Text: text, Error: stream.error})
				}
			})
		}()
	}
	ended, waitErr := setupWait(ctx, cmd, timeout, true)
	readers.Wait()
	switch {
	case ended == setupTimedOut:
		return setupFail("setup_timeout")
	case ended == setupCancelled || waitErr != nil:
		return setupFail("setup_failed")
	}
	return nil
}

// SetupCaptureOutput is the script's stdout as one text, each line followed by separator, its stderr dropped, for the read-only queries (capture_output, linux_setup.rs:487-506).
func SetupCaptureOutput(ctx context.Context, program string, arguments []string, timeout time.Duration, separator string) (string, error) {
	var mu sync.Mutex
	var output strings.Builder
	err := SetupRun(ctx, program, arguments, timeout, func(line SetupLine) {
		if !line.Error {
			mu.Lock()
			output.WriteString(line.Text)
			output.WriteString(separator)
			mu.Unlock()
		}
	})
	if err != nil {
		return "", err
	}
	return output.String(), nil
}

// SetupStatusText is the script's answer to --status --json, its lines joined without separators as the Rust capture joins them, for the caller to read as a serde_json::Value (input_method_status_document, linux_setup.rs:516-525); setup_unavailable when there is no script.
func SetupStatusText(ctx context.Context, getenv func(string) string) (string, error) {
	program, ok := SetupProgram(getenv)
	if !ok {
		return "", setupFail("setup_unavailable")
	}
	return SetupCaptureOutput(ctx, program, []string{"--status", "--json"}, setupStatusTimeout, "")
}

// SetupDownloadsText is the script's answer to --list-downloads --json, each line followed by a line feed (dictionary_downloads, linux_setup.rs:583-595); setup_unavailable when there is no script.
func SetupDownloadsText(ctx context.Context, getenv func(string) string) (string, error) {
	program, ok := SetupProgram(getenv)
	if !ok {
		return "", setupFail("setup_unavailable")
	}
	return SetupDownloadsTextOf(ctx, program, []string{"--list-downloads", "--json"})
}

// SetupDownloadsTextOf is SetupDownloadsText for a given program and arguments (load_dictionary_downloads, linux_setup.rs:583-589).
func SetupDownloadsTextOf(ctx context.Context, program string, arguments []string) (string, error) {
	return SetupCaptureOutput(ctx, program, arguments, setupDownloadsTimeout, "\n")
}

// setupGnomeSettingsMajor is the major version gnome-control-center --version prints, as "gnome-control-center 46.0" or, in the 3.x era, "3.36.8" (linux_setup.rs:527-536): the last whitespace-separated word up to its first dot, read as Rust's u32::from_str reads it (an optional +, then decimal digits).
func setupGnomeSettingsMajor(version string) (uint32, bool) {
	words := strings.Fields(version)
	if len(words) == 0 {
		return 0, false
	}
	major, _, _ := strings.Cut(words[len(words)-1], ".")
	major = strings.TrimPrefix(major, "+")
	if major == "" || strings.ContainsAny(major, "+-") {
		return 0, false
	}
	value, err := strconv.ParseUint(major, 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}

// SetupInputMethodSettingsCommand is the settings tool that edits the list --status --json reports as list, for status read as a serde_json::Value (input_method_settings_command, linux_setup.rs:538-562): fcitx5-configtool for Fcitx5; for IBus under GNOME, whose input sources only GNOME's settings change, gnome-control-center keyboard, or region before GNOME 40 (gnomeVersion is only asked then, and a version it cannot read opens keyboard); ibus-setup for IBus otherwise, also when an older script reports no list. False when no framework runs.
func SetupInputMethodSettingsCommand(status any, gnomeVersion func() (string, bool)) (string, []string, bool) {
	object, _ := status.(map[string]any)
	host, _ := object["host"].(string)
	list, _ := object["list"].(string)
	switch host {
	case "fcitx5":
		return "fcitx5-configtool", []string{}, true
	case "ibus":
		if list == "gnome" {
			before := false
			if version, ok := gnomeVersion(); ok {
				if major, ok := setupGnomeSettingsMajor(version); ok && major < 40 {
					before = true
				}
			}
			if before {
				return setupGnomeSettings, []string{"region"}, true
			}
			return setupGnomeSettings, []string{"keyboard"}, true
		}
		return "ibus-setup", []string{}, true
	}
	return "", nil, false
}

// SetupOpenFcitx5Configtool starts fcitx5-configtool for the result card's Open Fcitx5 configuration, where the user adds MSIME to the current group when the setup could not (linux_setup.rs:564-569); configtool_unavailable when it does not start or fails at once. It blocks for up to 300 ms.
func SetupOpenFcitx5Configtool() error {
	if !setupLaunch("fcitx5-configtool", nil, setupLaunchCheck) {
		return setupFail("configtool_unavailable")
	}
	return nil
}

// SetupOpenInputMethodSettings opens the running framework's own settings without sending a prepared user through setup again (linux_setup.rs:571-581): status is the script's --status --json read as a serde_json::Value; configtool_unavailable when no framework runs or the tool does not open.
func SetupOpenInputMethodSettings(status any) error {
	program, arguments, ok := SetupInputMethodSettingsCommand(status, func() (string, bool) {
		return setupReadText(setupGnomeSettings, []string{"--version"}, 256, 3*time.Second)
	})
	if !ok || !setupLaunch(program, arguments, setupLaunchCheck) {
		return setupFail("configtool_unavailable")
	}
	return nil
}

// setupRestartCommand is the command that restarts the input method (linux_setup.rs:713-734): with Fcitx5 running, a ReloadAddonConfig of the edition's addon through the Fcitx5 controller over gdbus, which resets MSIME in process without taking the user's other input methods down (fcitx5-remote -r reloads only Fcitx5's global configuration and never reaches an addon); otherwise ibus restart.
func setupRestartCommand(fcitx5Running bool, addon string) (string, []string) {
	if fcitx5Running {
		return "gdbus", []string{"call", "--session", "--dest", "org.fcitx.Fcitx5", "--object-path", "/controller", "--method", "org.fcitx.Fcitx.Controller1.ReloadAddonConfig", "'" + addon + "'"}
	}
	return "ibus", []string{"restart"}
}

// SetupRestartInputMethod is Maintenance's Restart the input method service, as the Tauri shell's restart_input_method (linux_setup.rs:736-747): fcitx5-remote --check asks only a running Fcitx5 controller, without D-Bus activating one, so an installed but stopped Fcitx5 does not take IBus's action; restart_failed when the command fails. It blocks for up to four seconds.
func SetupRestartInputMethod() error {
	running := setupRunStatus("fcitx5-remote", []string{"--check"}, time.Second)
	program, arguments := setupRestartCommand(running, edition.LinuxPackageIdentityOrFull().Fcitx5Addon)
	if !setupRunStatus(program, arguments, 3*time.Second) {
		return setupFail("restart_failed")
	}
	return nil
}

// setupRunStatus runs a session command without its output and with a hard deadline, in a process group of its own that is killed when the deadline passes; whether it exited successfully in time (run_status, linux_setup.rs:749-774).
func setupRunStatus(program string, arguments []string, timeout time.Duration) bool {
	cmd := setupCommand(program, arguments)
	cmd.SysProcAttr = setupOwnGroup()
	if cmd.Start() != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err == nil
	case <-timer.C:
		setupKillGroup(cmd.Process.Pid)
		_ = cmd.Process.Kill()
		<-done
		return false
	}
}

// setupLaunch starts a settings tool such as fcitx5-configtool (linux_setup.rs:776-807): an exit within check is its answer; a tool still running after check has opened, and is left to run, reaped by a goroutine of its own, rather than killed. It stays in this process's group, as the Rust launcher leaves it.
func setupLaunch(program string, arguments []string, check time.Duration) bool {
	cmd := setupCommand(program, arguments)
	if cmd.Start() != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(check)
	defer timer.Stop()
	select {
	case err := <-done:
		return err == nil
	case <-timer.C:
		return true
	}
}

// setupReadText is the whole stdout of a short command, at most maxBytes of UTF-8 without NUL, or false when it cannot start, exits unsuccessfully, prints more or other text, or is not done within timeout (read_text, linux_setup.rs:809-871). It runs in a process group of its own, killed on every failure, which also covers a descendant that keeps stdout open.
func setupReadText(program string, arguments []string, maxBytes int, timeout time.Duration) (string, bool) {
	read, write, err := os.Pipe()
	if err != nil {
		return "", false
	}
	cmd := setupCommand(program, arguments)
	cmd.SysProcAttr = setupOwnGroup()
	cmd.Stdout = write
	err = cmd.Start()
	write.Close()
	if err != nil {
		read.Close()
		return "", false
	}
	type result struct {
		bytes []byte
		err   error
	}
	output := make(chan result, 1)
	go func() {
		defer read.Close()
		bytes, err := io.ReadAll(io.LimitReader(read, int64(maxBytes)+1))
		output <- result{bytes, err}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	// kill ends the command and its group on a failure and reaps it; the reader then sees the end of its pipe.
	kill := func() {
		setupKillGroup(cmd.Process.Pid)
		_ = cmd.Process.Kill()
		<-done
	}
	var got result
	select {
	case got = <-output:
	case <-deadline.C:
		kill()
		<-output
		return "", false
	}
	if got.err != nil || len(got.bytes) > maxBytes {
		kill()
		return "", false
	}
	var exitErr error
	select {
	case exitErr = <-done:
	case <-deadline.C:
		kill()
		return "", false
	}
	text := string(got.bytes)
	if exitErr != nil || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		setupKillGroup(cmd.Process.Pid)
		return "", false
	}
	return text, true
}
