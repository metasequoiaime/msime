// Package linux is the Linux desktop side of the Go core: what the settings app's linux.* methods need from the operating system, ported from crates/client-services and crates/settings-host. Its files build only on linux && !android; this file carries no constraint so the package exists, empty, on every platform.
//
//   - setup*.go: the packaged msime-linux-setup script (crates/client-services/src/linux_setup.rs), which owns first-run setup and the dictionary update: locating it through the edition's LinuxIdentity, running it for a state directory in a process group of its own with bounded, streamed output, the read-only queries it answers (--status --json, --list-downloads --json), the setup status of a runtime options locator, the input method framework's own settings tool and the restart of the input method; and CheckDirectoryAncestors, the real-directory check the data directory move uses too.
//
// The method logic and the wire side (linux.* methods, job events, SystemInputProbe) are core/svc's linux_setup area.
package linux
