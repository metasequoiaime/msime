//go:build android

package platform

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// androidShell is the Android shell: the app is embedded in the msime app, which answers the native.* host calls (P-and implements the handlers). The legacy settings are the host's own pages, opened with native.open_legacy; there are no panels or folders to open.
type androidShell struct {
	root *core.Scope
}

func newShell(root *core.Scope, _ hostenv.Env) Shell { return &androidShell{root: root} }

func (s *androidShell) Can(c Capability) bool {
	return c == CanOpenLegacy || c == CanOpenURL || c == CanCallNative
}

func (s *androidShell) OpenPanel(context.Context, string) error { return ErrUnavailable }

func (s *androidShell) OpenLegacy(ctx context.Context, route string) error {
	if _, err := hostenv.ParseRoute(route); err != nil {
		return err
	}
	_, err := callHost(ctx, s.root, NativeOpenLegacy, map[string]any{"route": route})
	return err
}

func (s *androidShell) OpenURL(ctx context.Context, url string) error {
	return openURL(ctx, s.root, url)
}

func (s *androidShell) OpenDirectory(context.Context, string) error { return ErrUnavailable }

func (s *androidShell) CallNative(ctx context.Context, name string, data any) (any, error) {
	return callHost(ctx, s.root, name, data)
}
