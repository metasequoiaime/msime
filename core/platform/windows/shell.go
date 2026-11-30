package windows

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf16"

	"msime/core/base/pathtrust"
	"msime/core/edition"
)

// The settings.host_paths resolution and the windows.* helpers of crates/settings-host/src/windows_shell.rs, which documents the resolution order (windows_shell.rs:1-5). This file has no build tags: everything the resolution reads from the process comes in through ShellEnvironment, so its tests run on every host.

const (
	// ShellOptionsFile is the HostOptions document's file name in the Server's state directory (windows_shell.rs:24-25).
	ShellOptionsFile = "runtime-options.json"
	// ShellMaxOptionsBytes is the largest HostOptions document read, as the Tauri shell reads it (windows_shell.rs:26-27).
	ShellMaxOptionsBytes = 2 << 20
	// ShellMaxPathBytes is the longest path accepted in a request or a document member (windows_shell.rs:28-29).
	ShellMaxPathBytes = 16_384
	// ShellAuxPipeBaseName is the Server's Aux pipe without the \\.\pipe\ prefix and the edition suffix: FANY_IME_AUX_NAMED_PIPE of shared/contracts/windows_ipc.h (windows_shell.rs:30-31).
	ShellAuxPipeBaseName = "FanyImeAuxNamedPipe"
	// ShellRestartVerb is the verb the Server's Aux listener restarts on, src/ipc/AuxListener.cpp (windows_shell.rs:32-33).
	ShellRestartVerb = "RestartServer"
	// ShellRestartAttempts is how often the restart tries to reach the pipe (windows_shell.rs:34-35).
	ShellRestartAttempts = 5
	// ShellRestartRetryDelay is how long the restart waits between two tries (windows_shell.rs:36).
	ShellRestartRetryDelay = 20 * time.Millisecond
)

// The details the resolution fails with, the Rust &'static str texts the host_paths_unavailable envelope carries. They name no path and quote no content.
const (
	shellNoDocumentYet       = "no HostOptions document yet: open the settings from the input method once"
	shellCannotRead          = "Cannot read prepared HostOptions JSON"
	shellStateDirRelative    = "MSIME_CLIENT_STATE_DIR must be absolute"
	shellLocalAppDataInvalid = "LOCALAPPDATA is not an absolute directory"
)

var (
	// ErrShellStorage is what ShellOpenDirectoryWith fails with: the directory cannot be created through real directories, or Explorer does not open it. core/svc answers it as storage.
	ErrShellStorage = errors.New("storage")
	// ErrShellUnavailable is what ShellRestart fails with: no Server listens on the pipe, or the edition has no Windows identity. core/svc answers it as unavailable.
	ErrShellUnavailable = errors.New("unavailable")
)

// ShellEnvironment is what the resolution reads from the process: environment variables, the Server's state directory and the package's edition declaration (windows_shell.rs:70-75), plus the JSON parser the HostOptions document is read with. Tests replace all of them.
type ShellEnvironment struct {
	// Getenv reads an environment variable; an empty value counts as unset, as the Rust treats an empty one (windows_shell.rs:122-126).
	Getenv func(string) string
	// ServerStateDirectory is the Server's state directory, ShellServerStateDirectory on Windows; false when there is none.
	ServerStateDirectory func() (string, bool)
	// PackageEdition is the edition the package beside this executable declares, edition.OfWindowsPackage on Windows. Its error text is the host_paths_unavailable detail.
	PackageEdition func() (*edition.Edition, error)
	// ParseValue decodes JSON as serde_json::from_slice::<serde_json::Value> does: objects as map[string]any, the last of two equal keys winning. core/svc passes svc.ParseValue.
	ParseValue func([]byte) (any, error)
}

// ShellParams is what the settings app told init (crates/settings-host/src/lib.rs:56-65) that the resolution uses.
type ShellParams struct {
	// Edition is the edition init named; nil when it named none.
	Edition *edition.Edition
	// HostOptionsPath is the HostOptions document init named, absolute; empty when it named none.
	HostOptionsPath string
}

// ShellResolution is the Windows state the settings app works on, resolved once per call (windows_shell.rs:104-114).
type ShellResolution struct {
	// OptionsPath is the HostOptions document that was read, absolute.
	OptionsPath string
	// Document is the document itself, a JSON object.
	Document map[string]any
	// Edition is the edition the state belongs to.
	Edition *edition.Edition
	// PreferencesDirectory is the state root: the shared preferences and everything else the Server keeps.
	PreferencesDirectory string
}

// ShellHostPaths is settings.host_paths' value on Windows, the members of core/svc's HostPaths (windows_shell.rs:204-216).
type ShellHostPaths struct {
	PreferencesDirectory string
	AccountDirectory     string
	// Resources is the Engine resources the document names; nil when it names none.
	Resources      *string
	StateDirectory string
}

// shellAbsoluteEnv is an absolute directory from the environment: false when unset or empty, an error with relative as its text when it is set but relative (windows_shell.rs:116-128).
func shellAbsoluteEnv(env ShellEnvironment, key, relative string) (string, bool, error) {
	value := env.Getenv(key)
	if value == "" {
		return "", false, nil
	}
	if !pathtrust.IsAbs(value) {
		return "", false, errors.New(relative)
	}
	return value, true, nil
}

// ShellAbsoluteMember is an absolute path member of the document: false when it is missing, not a string, longer than ShellMaxPathBytes or relative, as the WinUI window and the Tauri shell ignore a relative preferences_directory (windows_shell.rs:130-137).
func ShellAbsoluteMember(document map[string]any, key string) (string, bool) {
	value, ok := document[key].(string)
	if !ok || len(value) > ShellMaxPathBytes || !pathtrust.IsAbs(value) {
		return "", false
	}
	return value, true
}

// ShellResolve resolves the HostOptions document, the edition and the state root for params (windows_shell.rs:139-181). The error text is the host_paths_unavailable detail.
func ShellResolve(params ShellParams, env ShellEnvironment) (ShellResolution, error) {
	stateOverride, overridden, err := shellAbsoluteEnv(env, "MSIME_CLIENT_STATE_DIR", shellStateDirRelative)
	if err != nil {
		return ShellResolution{}, err
	}
	optionsPath, located := params.HostOptionsPath, false
	if optionsPath == "" {
		directory, ok := env.ServerStateDirectory()
		if !ok || !pathtrust.IsAbs(directory) {
			return ShellResolution{}, errors.New(shellNoDocumentYet)
		}
		optionsPath, located = pathtrust.Join(directory, ShellOptionsFile), true
	}
	document, err := ShellReadOptions(optionsPath, located, env.ParseValue)
	if err != nil {
		return ShellResolution{}, err
	}
	ed := params.Edition
	if ed == nil {
		if _, named := document[edition.HostOptionsKey]; named {
			if ed = edition.OfHostOptions(document); ed == nil {
				return ShellResolution{}, errors.New("the HostOptions document names an unknown edition")
			}
		} else if ed, err = env.PackageEdition(); err != nil {
			return ShellResolution{}, err
		}
	}
	preferences := stateOverride
	if !overridden {
		if member, ok := ShellAbsoluteMember(document, "preferences_directory"); ok {
			preferences = member
		} else {
			parent, ok := ShellRustParent(optionsPath)
			if !ok || !pathtrust.IsAbs(parent) {
				return ShellResolution{}, errors.New("the HostOptions document has no directory")
			}
			preferences = parent
		}
	}
	return ShellResolution{OptionsPath: optionsPath, Document: document, Edition: ed, PreferencesDirectory: preferences}, nil
}

// ShellAccountDirectory is the per-user directory of the account session for ed, %LOCALAPPDATA%\<user_data_directory>\account (windows_shell.rs:183-202).
func ShellAccountDirectory(env ShellEnvironment, ed *edition.Edition) (string, error) {
	local, ok, err := shellAbsoluteEnv(env, "LOCALAPPDATA", shellLocalAppDataInvalid)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New(shellLocalAppDataInvalid)
	}
	identity := ed.Windows()
	if identity == nil {
		return "", errors.New("the edition has no Windows identifiers")
	}
	return pathtrust.Join(pathtrust.Join(local, identity.UserDataDirectory), "account"), nil
}

// ShellResolveHostPaths is the Windows answer to settings.host_paths (windows_shell.rs:204-220). The WinUI window and the Tauri shell keep their own state in the Server's state root too (typing statistics, the clipboard history, skins), so the state directory is the state root.
func ShellResolveHostPaths(params ShellParams, env ShellEnvironment) (ShellHostPaths, error) {
	resolution, err := ShellResolve(params, env)
	if err != nil {
		return ShellHostPaths{}, err
	}
	account, err := ShellAccountDirectory(env, resolution.Edition)
	if err != nil {
		return ShellHostPaths{}, err
	}
	paths := ShellHostPaths{
		PreferencesDirectory: resolution.PreferencesDirectory,
		AccountDirectory:     account,
		StateDirectory:       resolution.PreferencesDirectory,
	}
	if resources, ok := ShellAbsoluteMember(resolution.Document, "resources"); ok {
		paths.Resources = &resources
	}
	return paths, nil
}

// errShellNotDirectory and errShellLinkAncestor are ShellCheckDirectoryAncestors' failures (windows_shell.rs:232-241).
var (
	errShellLinkAncestor = errors.New("directory has a symbolic-link ancestor")
	errShellNotDirectory = errors.New("directory parent is not a directory")
)

// ShellCheckDirectoryAncestors checks that path and all its existing levels are real directories, so nothing is read or created through a symbolic link or a junction; Windows has no system aliases to trust (windows_shell.rs:222-249). The levels are Rust's Path::components and only names are checked; a missing level ends the walk successfully, since the caller is about to create it.
func ShellCheckDirectoryAncestors(path string) error {
	current := ""
	for _, part := range pathtrust.Components(path) {
		current = shellPush(current, part)
		if part.Kind != pathtrust.Normal {
			continue
		}
		kind, err := shellLstat(current)
		switch {
		case err != nil && shellIsNotFound(err):
			return nil
		case err != nil:
			return err
		case kind == shellEntryLink:
			return errShellLinkAncestor
		case kind != shellEntryDirectory:
			return errShellNotDirectory
		}
	}
	return nil
}

// shellPush is PathBuf::push of one component as check_directory_ancestors pushes it (windows_shell.rs:226): a root replaces everything after the prefix, a name gets one separator before it unless the path is empty, ends in a separator or is a bare prefix such as C:.
func shellPush(current string, part pathtrust.Component) string {
	switch part.Kind {
	case pathtrust.Prefix:
		return part.Name
	case pathtrust.RootDir:
		return filepath.VolumeName(current) + string(filepath.Separator)
	}
	if current == "" || os.IsPathSeparator(current[len(current)-1]) || filepath.VolumeName(current) == current {
		return current + part.Name
	}
	return current + string(filepath.Separator) + part.Name
}

// ShellRustParent is Rust's Path::parent with its bytes: the path without its last component and the separators and "." levels before it, cut from path as it is written, so "/a//b/x" gives "/a//b" where pathtrust.Parent would give "/a/b". False when path has no name level (empty, or only a prefix and a root).
func ShellRustParent(path string) (string, bool) {
	head := filepath.VolumeName(path)
	rest := path[len(head):]
	if rest != "" && os.IsPathSeparator(rest[0]) {
		head, rest = path[:len(head)+1], rest[1:]
	}
	// A "." counts as a level only at the start of a relative path, as Components keeps it.
	level := func(name string, first bool) bool {
		return name != "" && (name != "." || (first && head == ""))
	}
	cut := func() (string, bool) {
		i := len(rest) - 1
		for i >= 0 && !os.IsPathSeparator(rest[i]) {
			i--
		}
		name := rest[i+1:]
		if i < 0 {
			rest = ""
		} else {
			rest = rest[:i]
		}
		return name, i < 0
	}
	for {
		if rest == "" {
			return "", false
		}
		if name, first := cut(); level(name, first) {
			break
		}
	}
	for rest != "" {
		saved := rest
		if name, first := cut(); level(name, first) {
			rest = saved
			break
		}
	}
	return head + rest, true
}

// ShellReadOptions reads the HostOptions document at path as a JSON object, the way the Tauri shell reads it (windows_shell.rs:251-283): no symbolic link in its directory or at the file itself, at most ShellMaxOptionsBytes. located says the path is the Server's standard document, which is missing until the Server has prepared its state. The errors name no path and quote no content. parse decodes as serde_json::Value does.
func ShellReadOptions(path string, located bool, parse func([]byte) (any, error)) (map[string]any, error) {
	if !pathtrust.IsAbs(path) {
		return nil, errors.New("HostOptions path must be absolute")
	}
	parent, ok := ShellRustParent(path)
	if !ok {
		return nil, errors.New(shellCannotRead)
	}
	if ShellCheckDirectoryAncestors(parent) != nil {
		return nil, errors.New(shellCannotRead)
	}
	kind, err := shellLstat(path)
	switch {
	case err != nil && located && shellIsNotFound(err):
		return nil, errors.New(shellNoDocumentYet)
	case err != nil, kind != shellEntryFile:
		return nil, errors.New(shellCannotRead)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New(shellCannotRead)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, ShellMaxOptionsBytes+1))
	if err != nil {
		return nil, errors.New(shellCannotRead)
	}
	if len(data) > ShellMaxOptionsBytes {
		return nil, errors.New("Prepared HostOptions JSON exceeds size limit")
	}
	value, err := parse(data)
	if err != nil {
		return nil, errors.New("Cannot parse prepared HostOptions JSON")
	}
	document, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("Prepared HostOptions JSON must be an object")
	}
	return document, nil
}

// shellCreateDirectoryAndCheck creates path when it and its existing levels are real directories, then checks it is one (windows_shell.rs:336-348). The mode is the 0777 (before the umask) std::fs::create_dir_all uses; Windows ignores it, and the directory is the one the user asked to see, not state of the inventory.
func shellCreateDirectoryAndCheck(path string) error {
	if err := ShellCheckDirectoryAncestors(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		return err
	}
	kind, err := shellLstat(path)
	if err != nil {
		return err
	}
	if kind != shellEntryDirectory {
		return errors.New("directory is not a real directory")
	}
	return nil
}

// ShellOpenDirectoryWith creates the directory at path and shows it with opener in place of Explorer (windows_shell.rs:371-385); ErrShellStorage when it cannot be created through real directories or the opener fails. The opener gets the absolute path without the verbatim prefix canonicalizing would add, which is for file system calls and not for Explorer's navigation.
func ShellOpenDirectoryWith(path string, opener func(string) bool) error {
	if shellCreateDirectoryAndCheck(path) != nil {
		return ErrShellStorage
	}
	directory, err := shellAbsolute(path)
	if err != nil {
		return ErrShellStorage
	}
	if !opener(directory) {
		return ErrShellStorage
	}
	return nil
}

// ShellRestartEdition is the edition whose Server the settings app speaks to (windows_shell.rs:400-409): the one the state resolves to when init ran and the state resolves, else the package's; nil when neither is known.
func ShellRestartEdition(params *ShellParams, env ShellEnvironment) *edition.Edition {
	if params != nil {
		if resolution, err := ShellResolve(*params, env); err == nil {
			return resolution.Edition
		}
	}
	if ed, err := env.PackageEdition(); err == nil {
		return ed
	}
	return nil
}

// ShellRestartPayload is ShellRestartVerb as UTF-16LE without a terminator, what the Aux listener reads.
func ShellRestartPayload() []byte {
	units := utf16.Encode([]rune(ShellRestartVerb))
	out := make([]byte, 0, 2*len(units))
	for _, unit := range units {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

// ShellRestart writes ShellRestartPayload to the Aux pipe of ed's Server, with open in place of opening the pipe for writing and sleep in place of waiting (windows_shell.rs:411-440). The Server answers nothing and restarts through its watchdog; the pipe is retried briefly, as the Tauri shell does, because a Server between two clients has no instance listening. ErrShellUnavailable when ed is nil or has no Windows identity, no try opens the pipe, or the write fails.
func ShellRestart(ed *edition.Edition, open func(pipe string) (io.WriteCloser, error), sleep func(time.Duration)) error {
	if ed == nil || ed.Windows() == nil {
		return ErrShellUnavailable
	}
	pipe := ed.Windows().PipeName(ShellAuxPipeBaseName)
	payload := ShellRestartPayload()
	for attempt := range ShellRestartAttempts {
		writer, err := open(pipe)
		if err != nil {
			if attempt+1 < ShellRestartAttempts {
				sleep(ShellRestartRetryDelay)
			}
			continue
		}
		_, err = writer.Write(payload)
		writer.Close()
		if err != nil {
			return ErrShellUnavailable
		}
		return nil
	}
	return ErrShellUnavailable
}

// ShellServerStateDirectoryWith is msime_host_windows::server_state_directory for the package's identity (crates/host-windows/src/lib.rs:687-706), the order server_main.cpp's production_state_directory uses: the absolute value of the edition's data directory variable, else the absolute DataDir the installer recorded (installedDataDir, given the registry key), else %LOCALAPPDATA%\<state_directory> when that is absolute. False when the identity is unknown, so a broken package declaration never falls back to full's directory.
func ShellServerStateDirectoryWith(identity func() (*edition.WindowsIdentity, error), getenv func(string) string, installedDataDir func(registryKey string) (string, bool)) (string, bool) {
	id, err := identity()
	if err != nil {
		return "", false
	}
	if value := getenv(id.DataDirEnvironmentVariable); pathtrust.IsAbs(value) {
		return value, true
	}
	if value, ok := installedDataDir(id.RegistryKey); ok && pathtrust.IsAbs(value) {
		return value, true
	}
	if local := getenv("LOCALAPPDATA"); local != "" {
		if path := pathtrust.Join(local, id.StateDirectory); pathtrust.IsAbs(path) {
			return path, true
		}
	}
	return "", false
}
