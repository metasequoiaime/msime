//go:build linux && !android

package linux

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/text"
	"msime/core/edition"
)

// This file is the filesystem side of crates/client-services/src/linux_setup.rs: where the setup script and the runtime options locator are, whether a state directory is prepared, occupied or holds only the installer's anonymous account, and the host's dictionary-outdated markers. setup_run.go runs the script and the framework tools.

// SetupReportEnv is set to 1 for every run of the script, which then also prints the machine-read stage, note and result lines (the script's report); a run in a terminal prints none (linux_setup.rs:33-34).
const SetupReportEnv = "MSIME_LINUX_SETUP_REPORT"

// SetupStages are the stages msime-linux-setup reports, in the order a first setup passes them; update is the switch to the new dictionary generation of an update (linux_setup.rs:40-43).
var SetupStages = [...]string{"verify", "download", "prepare", "services", "register", "update"}

// setupAnonymousAccountFiles are the files the package's postinst leaves in a state directory before first setup when it registers each user's anonymous account (linux_setup.rs:27-32). msime-linux-setup's ANONYMOUS_ACCOUNT_FILES and msime-linux-prepare's installer_account_state list the same three.
var setupAnonymousAccountFiles = [...]string{"anonymous-account.json", "anonymous-session.json", "account-refresh.lock"}

// setupDictionaryOutdatedMarker is the marker msime-linux-first-run-guide --reason dictionary-outdated leaves when the host finds the downloaded dictionary older than this version (linux_setup.rs:44-45).
const setupDictionaryOutdatedMarker = "dictionary-outdated"

// SetupError is a LinuxSetupError: the code the methods answer with (linux_setup.rs:226-235).
type SetupError struct {
	Code string
}

func (e *SetupError) Error() string { return "linux setup: " + e.Code }

// setupFail returns a *SetupError with code.
func setupFail(code string) error { return &SetupError{Code: code} }

// SetupErrorCode is err's code when it is a *SetupError, else setup_failed.
func SetupErrorCode(err error) string {
	var e *SetupError
	if errors.As(err, &e) {
		return e.Code
	}
	return "setup_failed"
}

// SetupRegistration is what msime-linux-setup last reported about the input method list: the framework that runs (fcitx5 or ibus, nil when neither does) and whether MSIME is in its list (linux_setup.rs:82-88). The JSON members are in the order serde_json::to_value writes them.
type SetupRegistration struct {
	Host       *string `json:"host"`
	Registered bool    `json:"registered"`
}

// SetupStatus is a LinuxSetupStatus (linux_setup.rs:54-68). The settings host answers it through serde_json::to_value, which sorts the members, so the fields are declared in that order.
type SetupStatus struct {
	// DictionaryOutdated: the host reported the downloaded dictionary older than this version, so the settings app offers the update first.
	DictionaryOutdated bool `json:"dictionaryOutdated"`
	// DirectoryOccupied: the directory exists, has no runtime options and holds more than the installer's anonymous account files; the script refuses to prepare over it.
	DirectoryOccupied bool `json:"directoryOccupied"`
	// Notes are what a setup that just ran asks the user to notice; empty otherwise, never nil.
	Notes []string `json:"notes"`
	// Prepared: the runtime options exist as a real file.
	Prepared bool `json:"prepared"`
	// Registration is how the setup that just ran registered the input method; nil otherwise.
	Registration *SetupRegistration `json:"registration"`
	// SetupAvailable: the setup script was found.
	SetupAvailable bool `json:"setupAvailable"`
	// StateDirectory is the runtime options' directory, lossy UTF-8; nil without a locator.
	StateDirectory *string `json:"stateDirectory"`
}

// SetupProgramName is this package's first-run setup command (linux_setup.rs:18-21): msime-linux-setup for full, msime-linux-<id>-setup for another edition. The settings app only sets up its own edition.
func SetupProgramName() string {
	return edition.LinuxPackageIdentityOrFull().SetupProgram()
}

// SetupConfigHome is $XDG_CONFIG_HOME, or ~/.config; a relative value of either is invalid per the base directory specification and is ignored, as the setup script ignores it (linux_setup.rs:156-165). An unset variable is passed as "", which is not absolute either.
func SetupConfigHome(xdg, home string) (string, bool) {
	if pathtrust.IsAbs(xdg) {
		return xdg, true
	}
	if pathtrust.IsAbs(home) {
		return pathtrust.Join(home, ".config"), true
	}
	return "", false
}

// SetupUserRuntimeOptions is the fixed locator every Linux frontend reads, $XDG_CONFIG_HOME/<client_directory>/runtime-options.json, with the client directory of this package's edition (linux_setup.rs:167-178); getenv reads the process environment.
func SetupUserRuntimeOptions(getenv func(string) string) (string, bool) {
	directory, ok := SetupConfigHome(getenv("XDG_CONFIG_HOME"), getenv("HOME"))
	if !ok {
		return "", false
	}
	return pathtrust.Join(pathtrust.Join(directory, edition.LinuxPackageIdentityOrFull().ClientDirectory), "runtime-options.json"), true
}

// SetupDictionaryOutdatedMarkers are the places the guide script leaves its marker, by the rule of msime-linux-first-run-guide's guide_dir: below an absolute XDG_RUNTIME_DIR (cleared with the login session), then below the cache directory (linux_setup.rs:180-207). Both are checked because the marker may have been written in another environment than the settings app's. clientDirectory is the edition's: edition_linux.py rewrites msime-client in each edition's guide script.
func SetupDictionaryOutdatedMarkers(clientDirectory, runtime, cache, home string) []string {
	var directories []string
	if pathtrust.IsAbs(runtime) {
		directories = append(directories, runtime)
	}
	switch {
	case pathtrust.IsAbs(cache):
		directories = append(directories, cache)
	case pathtrust.IsAbs(home):
		directories = append(directories, pathtrust.Join(home, ".cache"))
	}
	markers := make([]string, 0, len(directories))
	for _, directory := range directories {
		markers = append(markers, pathtrust.Join(pathtrust.Join(directory, clientDirectory), setupDictionaryOutdatedMarker))
	}
	return markers
}

// SetupSessionDictionaryOutdatedMarkers are the markers of this session's environment (linux_setup.rs:209-217).
func SetupSessionDictionaryOutdatedMarkers(getenv func(string) string) []string {
	return SetupDictionaryOutdatedMarkers(edition.LinuxPackageIdentityOrFull().ClientDirectory, getenv("XDG_RUNTIME_DIR"), getenv("XDG_CACHE_HOME"), getenv("HOME"))
}

// CheckDirectoryAncestors checks that path and all its existing ancestors are real directories, the rule the Tauri shell's atomic_file::check_directory_ancestors applies (linux_setup.rs:237-263): a symbolic link at any level is refused unless pathtrust trusts it as a system alias (on Linux, a link only root can change), a level that exists and is not a directory is refused, and the walk ends at the first level that does not exist, which the caller is about to create. Levels are Rust's Path::components, each lstat'ed from the root down.
func CheckDirectoryAncestors(path string) error {
	current := ""
	for _, part := range pathtrust.Components(path) {
		if part.Kind == pathtrust.RootDir {
			current = "/"
		} else {
			current = pathtrust.Join(current, part.Name)
		}
		info, err := os.Lstat(current)
		switch {
		case err == nil && info.Mode()&fs.ModeSymlink != 0:
			if !pathtrust.IsTrustedSystemAlias(current) {
				return &fs.PathError{Op: "check directory ancestors", Path: current, Err: errors.New("directory has a symbolic-link ancestor")}
			}
		case err == nil && !info.IsDir():
			return &fs.PathError{Op: "check directory ancestors", Path: current, Err: errors.New("directory parent is not a directory")}
		case err == nil:
		case errors.Is(err, fs.ErrNotExist):
			return nil
		default:
			return err
		}
	}
	return nil
}

// SetupFindProgram is the script named name beside executableDir (when it is not ""), else the first one in an absolute directory of searchPath, a PATH value (linux_setup.rs:265-281). The installer puts the script beside the desktop binary; that copy wins so a second installation on PATH cannot prepare against another prefix's lock. A candidate counts when it is a regular file, following symbolic links.
func SetupFindProgram(name, executableDir, searchPath string) (string, bool) {
	var candidates []string
	if executableDir != "" {
		candidates = append(candidates, pathtrust.Join(executableDir, name))
	}
	// std::env::split_paths on Unix: every ':' separates, and an empty value is one empty (relative) entry.
	for _, directory := range strings.Split(searchPath, ":") {
		if pathtrust.IsAbs(directory) {
			candidates = append(candidates, pathtrust.Join(directory, name))
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, true
		}
	}
	return "", false
}

// SetupProgram is the setup script of this process (linux_setup.rs:283-290): beside its executable, else on the PATH getenv gives.
func SetupProgram(getenv func(string) string) (string, bool) {
	executableDir := ""
	if executable, err := os.Executable(); err == nil {
		if parent, ok := SetupParent(executable); ok {
			executableDir = parent
		}
	}
	return SetupFindProgram(SetupProgramName(), executableDir, getenv("PATH"))
}

// setupOnlyAnonymousAccount is msime-linux-prepare's installer_account_state, the stricter of it and the script's anonymous_account_state since it also checks owner and mode (linux_setup.rs:292-316): a non-empty directory, not a symbolic link, owned by the effective user and closed to group and others, whose every entry is one of the anonymous account files as a regular file with the same owner and mode.
func setupOnlyAnonymousAccount(directory string) bool {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || !setupPrivate(info) {
		return false
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) == 0 {
		return false
	}
	for _, entry := range entries {
		known := false
		for _, name := range setupAnonymousAccountFiles {
			if entry.Name() == name {
				known = true
			}
		}
		if !known {
			return false
		}
		info, err := os.Lstat(pathtrust.Join(directory, entry.Name()))
		if err != nil || !info.Mode().IsRegular() || !setupPrivate(info) {
			return false
		}
	}
	return true
}

// SetupStatusFor is the setup state of the runtime options at options ("" without a locator), with program ("" when none was found) as the setup script (linux_setup.rs:318-337). The dictionary marker is not consulted (SetupWithDictionaryOutdated).
func SetupStatusFor(options, program string) SetupStatus {
	directory, hasDirectory := "", false
	if options != "" {
		directory, hasDirectory = SetupParent(options)
	}
	prepared := false
	if options != "" {
		ancestors := directory
		if !hasDirectory {
			ancestors = "."
		}
		if CheckDirectoryAncestors(ancestors) == nil {
			if info, err := os.Lstat(options); err == nil && info.Mode().IsRegular() {
				prepared = true
			}
		}
	}
	status := SetupStatus{Prepared: prepared, SetupAvailable: program != "", Notes: []string{}}
	if hasDirectory {
		lossy := SetupLossy(directory)
		status.StateDirectory = &lossy
		if !prepared {
			if _, err := os.Stat(directory); err == nil && !setupOnlyAnonymousAccount(directory) {
				status.DirectoryOccupied = true
			}
		}
	}
	return status
}

// SetupWithDictionaryOutdated adds whether the host reported the dictionary outdated: a regular file at one of markers (linux_setup.rs:339-349). It only means something once prepared, since a first setup brings the current dictionary anyway.
func SetupWithDictionaryOutdated(status SetupStatus, markers []string) SetupStatus {
	status.DictionaryOutdated = status.Prepared && setupAnyMarker(markers)
	return status
}

func setupAnyMarker(markers []string) bool {
	for _, marker := range markers {
		if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// SetupRemoveMarkers removes every marker that is a regular file, ignoring failures, as a successful dictionary update does (linux_setup.rs:701-706).
func SetupRemoveMarkers(markers []string) {
	for _, marker := range markers {
		if info, err := os.Lstat(marker); err == nil && info.Mode().IsRegular() {
			_ = os.Remove(marker)
		}
	}
}

// SetupArguments are the script's arguments for a first setup of stateDirectory (linux_setup.rs:365-378): --download only when the user allowed it, --cloud-candidates likewise.
func SetupArguments(stateDirectory string, download, cloudCandidates bool) []string {
	arguments := []string{"--state", stateDirectory}
	if download {
		arguments = append(arguments, "--download")
	}
	if cloudCandidates {
		arguments = append(arguments, "--cloud-candidates")
	}
	return arguments
}

// SetupUpdateArguments are the script's arguments for the dictionary update, the same as the terminal command msime-linux-setup --update --download (linux_setup.rs:380-387).
func SetupUpdateArguments(stateDirectory string) []string {
	return []string{"--state", stateDirectory, "--update", "--download"}
}

// SetupParent is Rust's Path::parent on the bytes of path: false for an empty path or a root; otherwise path up to its last component, without the separators and "." levels that ended it, so "/a//b/c" gives "/a//b" and "a" gives "". Rust keeps the parent's bytes as written, which is what the methods report and pass to the script.
func SetupParent(path string) (string, bool) {
	parts := pathtrust.Components(path)
	if len(parts) == 0 {
		return "", false
	}
	switch parts[len(parts)-1].Kind {
	case pathtrust.RootDir, pathtrust.Prefix:
		return "", false
	}
	trimmed := setupTrimBack(path)
	cut := strings.LastIndexByte(trimmed, '/')
	if cut < 0 {
		return "", true
	}
	head := trimmed[:cut+1]
	if strings.Trim(head, "/") == "" {
		return head, true
	}
	return setupTrimBack(head), true
}

// setupTrimBack drops the separators and the "." levels that end path, as Rust's Components::as_path trims the back; a path that is only separators keeps them, a leading "." stays.
func setupTrimBack(path string) string {
	for {
		switch {
		case len(path) > 1 && strings.HasSuffix(path, "/") && strings.Trim(path, "/") != "":
			path = path[:len(path)-1]
		case strings.HasSuffix(path, "/."):
			path = path[:len(path)-1]
		default:
			return path
		}
	}
}

// SetupLossy 复用与 Rust 路径转换相同的 UTF-8 替换规则。
func SetupLossy(value string) string { return text.LossyUTF8(value) }
