// Package deps only keeps the Go dependencies that P2-00 pinned for the P2 packages required in go.mod until those packages import them, so that go mod tidy does not drop them in the meantime. It holds no code and nothing imports it; P2-52 removes it once every module below has a real importer.
package deps

import (
	_ "github.com/ebitengine/purego"
	_ "github.com/fsnotify/fsnotify"
	_ "github.com/nationallibraryofnorway/whatwg-url/url"
	_ "github.com/rivo/uniseg"
	_ "golang.org/x/net/idna"
	_ "msime/engine-go"
)
