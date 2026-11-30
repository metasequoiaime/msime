//go:build bridge && linux && !android

package difftest

import "testing"

func TestRustVsGoTyping(t *testing.T) {
	GoRouteRustVsGo(t, "typing_statistics")
}
