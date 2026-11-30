//go:build !(linux && !android)

package platform

// Preflight checks, before nsgo.Run, that this target can show the app at all. Only desktop Linux has something to check (preflight_desktoplinux.go).
func Preflight() {}
