package windows

import (
	"io"
	"os"
	"runtime"
	"syscall"

	"msime/core/base/pathtrust"
	"msime/core/edition"

	syswindows "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ShellServerStateDirectory is msime_host_windows::server_state_directory (crates/host-windows/src/lib.rs:687-706) for the edition the package beside this executable declares, with getenv reading the environment.
func ShellServerStateDirectory(getenv func(string) string) (string, bool) {
	return ShellServerStateDirectoryWith(edition.WindowsPackageIdentity, getenv, shellInstalledDataDirectory)
}

// shellInstalledDataDirectory is the DataDir the installer recorded under the edition's key of HKEY_LOCAL_MACHINE, read in the 64-bit view, which Windows 7 does not pick by RegGetValueW's flags alone (lib.rs:708-773). RegGetValueW with RRF_RT_REG_SZ also takes a REG_EXPAND_SZ value and expands it; the value ends at its first NUL, may be at most 32768 UTF-16 units with its terminator (the limit the Rust checks on the size RegGetValueW reports, here applied after the expansion) and must not be empty.
func shellInstalledDataDirectory(registryKey string) (string, bool) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, registryKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", false
	}
	defer key.Close()
	value, kind, err := key.GetStringValue("DataDir")
	if err != nil {
		return "", false
	}
	switch kind {
	case registry.SZ:
	case registry.EXPAND_SZ:
		if value, err = registry.ExpandString(value); err != nil {
			return "", false
		}
	default:
		return "", false
	}
	units, err := syscall.UTF16FromString(value)
	if err != nil || len(units) > 32768 || value == "" {
		return "", false
	}
	return value, true
}

// ShellOpenDirectory shows an existing absolute directory in Explorer (msime_host_windows::open_directory, lib.rs:626-634); false for a relative path, a path that is not a directory, or when the shell does not open it. The shell call runs on an OS thread of its own, as the settings host runs it on a thread of its own (windows_shell.rs:350-357), so it never shares a COM apartment with other work: the goroutine stays locked to its thread and Go ends that thread with it.
func ShellOpenDirectory(path string) bool {
	if !pathtrust.IsAbs(path) {
		return false
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return false
	}
	target, err := syswindows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	opened := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		opened <- shellExecuteOpen(target)
	}()
	return <-opened
}

// shellExecuteOpen is shell_open (lib.rs:656-685): ShellExecuteW "open" inside a single-threaded apartment, released again when it was entered (any success HRESULT, S_FALSE included).
func shellExecuteOpen(target *uint16) bool {
	verb, err := syswindows.UTF16PtrFromString("open")
	if err != nil {
		return false
	}
	entered := true
	if err := syswindows.CoInitializeEx(0, syswindows.COINIT_APARTMENTTHREADED); err != nil {
		errno, ok := err.(syscall.Errno)
		entered = ok && int32(uint32(errno)) >= 0
	}
	opened := syswindows.ShellExecute(0, verb, target, nil, nil, syswindows.SW_SHOWNORMAL) == nil
	if entered {
		syswindows.CoUninitialize()
	}
	return opened
}

// ShellOpenPipe opens the named pipe for writing as std::fs::OpenOptions::new().write(true).open does on Windows (windows_shell.rs:449): GENERIC_WRITE, shared for reading, writing and deletion, the existing pipe only, no flags.
func ShellOpenPipe(name string) (io.WriteCloser, error) {
	path, err := syswindows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	handle, err := syswindows.CreateFile(path, syswindows.GENERIC_WRITE, syswindows.FILE_SHARE_READ|syswindows.FILE_SHARE_WRITE|syswindows.FILE_SHARE_DELETE, nil, syswindows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}
