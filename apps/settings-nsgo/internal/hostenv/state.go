package hostenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
)

// Paths are the directories the app reads and writes: settings.host_paths' value on desktop, the host's parameters on phones.
type Paths struct {
	PreferencesDirectory string `json:"preferences_directory"`
	AccountDirectory     string `json:"account_directory"`
	Resources            string `json:"resources"`
	StateDirectory       string `json:"state_directory"`
}

// Caller is the part of rust.Client that ResolvePaths needs; hostenv sits below package rust and cannot import it.
type Caller interface {
	Call(ctx context.Context, method string, params, out any) error
}

// ErrNoPreferencesDirectory is ResolvePaths' error when neither the host nor settings.host_paths names an absolute preferences directory, without which nothing can be loaded or saved.
var ErrNoPreferencesDirectory = errors.New("hostenv: no absolute preferences directory")

// ResolvePaths returns the app's directories. On phones they come from the host's parameters; on desktop from settings.host_paths, which each platform package implements in msime-settings-host, with MSIME_CLIENT_STATE_DIR overriding the state directory. It blocks on Rust: call it off the graph goroutine.
func ResolvePaths(ctx context.Context, env Env, c Caller) (Paths, error) {
	var p Paths
	if env.Mobile {
		p = Paths{PreferencesDirectory: env.PreferencesDirectory, Resources: env.Resources}
	} else if err := c.Call(ctx, "settings.host_paths", nil, &p); err != nil {
		return Paths{}, err
	}
	if env.StateDir != "" {
		p.StateDirectory = env.StateDir
	}
	if !filepath.IsAbs(p.PreferencesDirectory) {
		return p, ErrNoPreferencesDirectory
	}
	return p, nil
}

// InstanceDirectory is where the desktop single-instance socket lives. It must be known before nsgo.Run and before any Rust call, so it cannot come from settings.host_paths: it is MSIME_CLIENT_STATE_DIR when set, else a directory of the user's cache named after the app.
func InstanceDirectory(env Env) (string, error) {
	if env.StateDir != "" {
		return env.StateDir, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "app.msime.settings-nsgo"), nil
}

var pathsKey = core.NewKey("msime.hostenv.paths", Paths{})

// ProvidePaths makes p the directories of cx's subtree.
func ProvidePaths(cx *core.Scope, p Paths) { pathsKey.Provide(cx, p) }

// UsePaths returns the directories the nearest owner provides.
func UsePaths(cx *core.Scope) Paths { return pathsKey.Use(cx) }
