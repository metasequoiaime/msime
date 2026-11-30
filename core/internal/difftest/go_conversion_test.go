//go:build bridge && linux && !android

package difftest

import "testing"

func TestRustVsGoChineseConversion(t *testing.T) {
	GoRouteRustVsGo(t, "simplified_to_traditional", "convert_to_traditional")
}
