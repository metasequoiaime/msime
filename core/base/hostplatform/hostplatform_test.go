package hostplatform

import (
	"errors"
	"testing"
)

// hostplatformRow is one Rust variant with every value host_surface.rs gives it.
type hostplatformRow struct {
	platform       Platform
	name           string
	desktop        bool
	pageSize       uint8
	nextWord       bool
	mixedPrefix    bool
	aiLimit        uint8
	aiLimitFixed   bool
	intensity      uint8
	intensityFixed bool
}

var hostplatformRows = []hostplatformRow{
	{Windows, "windows", true, 9, true, false, 3, true, 50, true},
	{MacOS, "macos", true, 10, true, false, 3, true, 50, true},
	{Linux, "linux", true, 10, true, false, 3, true, 0, false},
	{Android, "android", false, 10, true, true, 0, false, 0, false},
	{IOS, "ios", false, 9, true, true, 0, false, 0, false},
	{Harmony, "harmony", false, 9, true, true, 3, true, 50, true},
}

func TestHostplatformRows(t *testing.T) {
	for _, row := range hostplatformRows {
		p := row.platform
		if got := p.AsStr(); got != row.name {
			t.Errorf("%v.AsStr() = %q, want %q", p, got, row.name)
		}
		if got := p.String(); got != row.name {
			t.Errorf("%v.String() = %q, want %q", p, got, row.name)
		}
		if got := p.IsDesktop(); got != row.desktop {
			t.Errorf("%s IsDesktop = %v", row.name, got)
		}
		if got := p.MaxCandidatePageSize(); got != row.pageSize {
			t.Errorf("%s MaxCandidatePageSize = %d", row.name, got)
		}
		if got := p.ShowsNextWordPrediction(); got != row.nextWord {
			t.Errorf("%s ShowsNextWordPrediction = %v", row.name, got)
		}
		if got := p.ReadsMixedInputMinimumPrefix(); got != row.mixedPrefix {
			t.Errorf("%s ReadsMixedInputMinimumPrefix = %v", row.name, got)
		}
		if limit, ok := p.FixedAICandidateLimit(); limit != row.aiLimit || ok != row.aiLimitFixed {
			t.Errorf("%s FixedAICandidateLimit = %d, %v", row.name, limit, ok)
		}
		if intensity, ok := p.FixedEffectIntensity(); intensity != row.intensity || ok != row.intensityFixed {
			t.Errorf("%s FixedEffectIntensity = %d, %v", row.name, intensity, ok)
		}
	}
}

// TestHostplatformNamesRoundTrip is client-core's platform_names_round_trip (crates/client-core/src/host_surface/tests.rs) plus the spellings Parse must not accept.
func TestHostplatformNamesRoundTrip(t *testing.T) {
	for _, row := range hostplatformRows {
		got, err := Parse(row.platform.AsStr())
		if err != nil || got != row.platform {
			t.Errorf("Parse(%q) = %v, %v; want %v", row.name, got, err, row.platform)
		}
	}
	for value, want := range map[string]RouteError{
		"":          RouteEmpty,
		"bsd":       RouteUnknown,
		"macOS":     RouteUnknown,
		"MacOS":     RouteUnknown,
		"Windows":   RouteUnknown,
		"iOS":       RouteUnknown,
		"mac":       RouteUnknown,
		"osx":       RouteUnknown,
		"darwin":    RouteUnknown,
		"win":       RouteUnknown,
		"harmonyos": RouteUnknown,
		"ohos":      RouteUnknown,
		" macos":    RouteUnknown,
		"macos ":    RouteUnknown,
		"macos\n":   RouteUnknown,
		"mac-os":    RouteUnknown,
		"linux\x00": RouteUnknown,
		"\xff":      RouteUnknown,
	} {
		got, err := Parse(value)
		if got != 0 || !errors.Is(err, want) {
			t.Errorf("Parse(%q) = %v, %v; want %v", value, got, err, want)
		}
		// settings-host answers "unknown platform" for either error; the message itself is the Rust thiserror text.
		var routeErr RouteError
		if !errors.As(err, &routeErr) || routeErr != want {
			t.Errorf("Parse(%q) error is not RouteError %v", value, want)
		}
	}
}

func TestHostplatformRouteErrorMessages(t *testing.T) {
	for err, want := range map[RouteError]string{
		RouteEmpty:            "route is empty",
		RouteTooLong:          "route is too long",
		RouteIllegalCharacter: "route contains an unsupported character",
		RouteUnknown:          "route is not a known surface",
	} {
		if got := err.Error(); got != want {
			t.Errorf("%d.Error() = %q, want %q", err, got, want)
		}
	}
}

func TestHostplatformZeroValueIsNoPlatform(t *testing.T) {
	var p Platform
	if p.AsStr() != "" || p.IsDesktop() || p.MaxCandidatePageSize() != 0 || p.ShowsNextWordPrediction() || p.ReadsMixedInputMinimumPrefix() {
		t.Fatal("zero Platform claims a capability")
	}
	if _, ok := p.FixedAICandidateLimit(); ok {
		t.Fatal("zero Platform fixes the AI candidate limit")
	}
	if _, ok := p.FixedEffectIntensity(); ok {
		t.Fatal("zero Platform fixes the effect intensity")
	}
}
