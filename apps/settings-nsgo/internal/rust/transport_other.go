//go:build !darwin && !linux && !windows

package rust

import (
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// platformTransport reports that this target has no way into the Rust core besides the stdio bridge.
func platformTransport(hostenv.Env, *core.Scope) (Transport, error) {
	return nil, errors.New("rust: no transport on this target; set MSIME_HOST_BRIDGE")
}
