//go:build linux

package svc

import (
	"encoding/json"
	"testing"

	"msime/core/wire"
)

// prefsTestRegisterSettingsSave registers nothing on Linux, where settings.save_preferences is P2-44's (it saves and publishes the runtime options).
func prefsTestRegisterSettingsSave(*wire.Core) {}

// prefsTestDescribeSettingsSave checks nothing on Linux; the Linux registration describes itself in P2-44's tests.
func prefsTestDescribeSettingsSave(*testing.T, map[string]json.RawMessage) {}
