// Package platform is what the settings app asks of the OS and of the host app around it: opening panels, the legacy settings, URLs and folders on desktop, and the native.* calls of the iOS and Android hosts. Each target has one shell file; capabilities a target lacks report false from Can, and the UI hides what needs them.
package platform

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// Capability is something a Shell may be able to do.
type Capability uint8

const (
	// CanOpenPanel opens an input panel (handwriting, voice, emoji...) of the desktop client.
	CanOpenPanel Capability = iota + 1
	// CanOpenLegacy opens the legacy settings (Tauri, WinUI or the mobile host's own pages) on a route.
	CanOpenLegacy
	// CanOpenURL opens a web page in the user's browser.
	CanOpenURL
	// CanOpenDirectory reveals a folder in the file manager.
	CanOpenDirectory
	// CanCallNative reaches the embedding host's native.* handlers.
	CanCallNative
)

// ErrUnavailable is what a Shell returns for something its target cannot do.
var ErrUnavailable = errors.New("platform: not available here")

// Shell carries out requests that leave the app. Its methods block until the request is handed off and may be called from any goroutine except the graph's; pages call them through rust.Do or a goroutine of their own.
type Shell interface {
	Can(Capability) bool
	// OpenPanel opens the desktop panel surface, such as "handwriting".
	OpenPanel(ctx context.Context, surface string) error
	// OpenLegacy opens the legacy settings on route, such as "settings:skin".
	OpenLegacy(ctx context.Context, route string) error
	OpenURL(ctx context.Context, url string) error
	OpenDirectory(ctx context.Context, path string) error
	// CallNative calls the embedding host's handler name (a Native* constant) with data and returns its answer.
	CallNative(ctx context.Context, name string, data any) (any, error)
}

// Core is the part of the connected Rust client a shell hands requests to that the core carries out itself, such as macos.open_directory. *rust.Client implements it; platform cannot import rust, which imports platform.
type Core interface {
	Has(method string) bool
	Call(ctx context.Context, method string, params, out any) error
}

// coreBinder is a shell that hands some requests to the core once it is connected.
type coreBinder interface{ bindCore(Core) }

// Bind hands s the connected core, replacing the one of an earlier connection; a shell that needs none ignores it. Call it before the pages run, from any goroutine.
func Bind(s Shell, c Core) {
	if b, ok := s.(coreBinder); ok {
		b.bindCore(c)
	}
}

// New returns the shell of the target this binary was built for. root must be the app's root scope: mobile shells make their host calls on it, as a page's scope may be disposed before the answer comes.
func New(root *core.Scope, env hostenv.Env) Shell { return newShell(root, env) }

// nativeCallTimeout bounds a native.* call; the user may sit in a system sheet (a picker, Face ID) for a while.
const nativeCallTimeout = 120 * time.Second

// callHost makes a host call on root from any goroutine but the graph's and waits for the answer.
func callHost(ctx context.Context, root *core.Scope, name string, data any) (any, error) {
	type reply struct {
		result any
		err    error
	}
	replies := make(chan reply, 1)
	root.Post(func() {
		if !root.HasHost() {
			replies <- reply{nil, ErrUnavailable}
			return
		}
		root.CallHostTimeout(name, data, nativeCallTimeout, func(result any, err error) { replies <- reply{result, err} })
	})
	select {
	case r := <-replies:
		if errors.Is(r.err, ErrUnavailable) {
			return nil, r.err
		}
		if r.err != nil {
			return nil, fmt.Errorf("platform: %s: %w", name, r.err)
		}
		return r.result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// openURL opens u through NSGo's own OpenURL, which every target implements, from any goroutine but the graph's.
func openURL(ctx context.Context, root *core.Scope, u string) error {
	opened := make(chan bool, 1)
	root.Post(func() { root.OpenURL(u, func(ok bool) { opened <- ok }) })
	select {
	case ok := <-opened:
		if !ok {
			return fmt.Errorf("platform: nothing opened %s", u)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

var shellKey = core.NewKey[Shell]("msime.platform.shell", nil)

// Provide makes s the shell of cx's subtree.
func Provide(cx *core.Scope, s Shell) { shellKey.Provide(cx, s) }

// Use returns the shell the nearest owner provides, nil outside the app.
func Use(cx *core.Scope) Shell { return shellKey.Use(cx) }
