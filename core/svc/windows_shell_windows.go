package svc

import (
	"time"

	"msime/core/edition"
	platformwindows "msime/core/platform/windows"
	"msime/core/wire"
)

// The windows area registers on Windows only, as registry.rs:66-67 registers windows_shell only there.
func init() {
	addArea("windows", func(c *wire.Core, d *Deps) {
		windowsShellRegister(c, d, windowsShellSystem{
			serverStateDirectory: func() (string, bool) { return platformwindows.ShellServerStateDirectory(d.Getenv) },
			packageEdition:       edition.OfWindowsPackage,
			openDirectory:        platformwindows.ShellOpenDirectory,
			openPipe:             platformwindows.ShellOpenPipe,
			sleep:                time.Sleep,
		})
	})
}
