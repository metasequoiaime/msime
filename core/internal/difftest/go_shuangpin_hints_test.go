//go:build bridge && linux && !android

package difftest

import "testing"

func TestRustVsGoShuangpinHints(t *testing.T) {
	GoRouteRustVsGo(t, "shuangpin_key_hints", "shuangpin_zero_initials")
}
