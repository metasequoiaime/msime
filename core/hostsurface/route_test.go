package hostsurface

import (
	"errors"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
)

// tests.rs:7-16
func TestHostsurfaceEveryRouteRoundTripsThroughItsArgument(t *testing.T) {
	for _, route := range AllSurfaceRoutes {
		got, err := ParseSurfaceRoute(route.AsArg())
		if err != nil || got != route {
			t.Fatalf("%v: got %v, %v", route, got, err)
		}
	}
	for _, category := range AllSettingsCategories {
		route := SettingsRoute(category)
		got, err := ParseSurfaceRoute(route.AsArg())
		if err != nil || got != route {
			t.Fatalf("%v: got %v, %v", route, got, err)
		}
	}
}

// tests.rs:18-46
func TestHostsurfaceSettingsDeepLinkNamesACategory(t *testing.T) {
	for _, tc := range []struct {
		argument string
		want     SurfaceRoute
	}{
		{"settings:voice", SettingsRoute(SettingsVoice)},
		{"settings:floating-toolbar", SettingsRoute(SettingsFloatingToolbar)},
		// The pages the redesigned navigation added are routable by their page ids.
		{"settings:expression", SettingsRoute(SettingsExpression)},
		{"settings:developer", SettingsRoute(SettingsDeveloper)},
		{"settings:mcp", SettingsRoute(SettingsMCP)},
		{"settings:plugins", SettingsRoute(SettingsPlugins)},
		{"settings", SettingsRoute(0)},
	} {
		got, err := ParseSurfaceRoute(tc.argument)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %v, %v; want %v", tc.argument, got, err, tc.want)
		}
	}
}

// tests.rs:48-77
func TestHostsurfaceMalformedRoutesAreRejectedRatherThanGuessed(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  hostplatform.RouteError
	}{
		{"", hostplatform.RouteEmpty},
		{strings.Repeat("a", MaxRouteBytes+1), hostplatform.RouteTooLong},
		{"Settings", hostplatform.RouteIllegalCharacter},
		{"emoji\n", hostplatform.RouteIllegalCharacter},
		{"emoji panel", hostplatform.RouteIllegalCharacter},
		{"settings:voice:extra", hostplatform.RouteUnknown},
		{"settings:unknown", hostplatform.RouteUnknown},
		{"emoji:input", hostplatform.RouteUnknown},
		{"account", hostplatform.RouteUnknown},
	} {
		_, err := ParseSurfaceRoute(tc.value)
		var routeError hostplatform.RouteError
		if !errors.As(err, &routeError) || routeError != tc.want {
			t.Fatalf("%q: got %v, want %v", tc.value, err, tc.want)
		}
	}
	// A route of exactly the limit is not rejected for its length.
	if _, err := ParseSurfaceRoute(strings.Repeat("a", MaxRouteBytes)); !errors.Is(err, hostplatform.RouteUnknown) {
		t.Fatalf("64 bytes: got %v", err)
	}
	// An empty settings sub-route is RouteEmpty, from SettingsCategory::parse("").
	if _, err := ParseSurfaceRoute("settings:"); !errors.Is(err, hostplatform.RouteEmpty) {
		t.Fatalf("settings: got %v", err)
	}
}

// tests.rs:79-107
func TestHostsurfaceSettingsRoutesNameTheSectionToOpen(t *testing.T) {
	for _, tc := range []struct {
		argument string
		want     SettingsCategory
	}{
		{"settings:about", SettingsAbout},
		{"settings:dictionary", SettingsDictionary},
	} {
		route, err := ParseSurfaceRoute(tc.argument)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := route.SettingsCategory(); !ok || got != tc.want {
			t.Fatalf("%q: got %v, %v", tc.argument, got, ok)
		}
	}
	// A bare settings route keeps whichever page the shared UI defaults to, and a panel route never selects a settings section.
	for _, route := range []SurfaceRoute{SettingsRoute(0), {Surface: SurfaceEmoji}, {Surface: SurfaceClipboard}} {
		if _, ok := route.SettingsCategory(); ok {
			t.Fatalf("%v names a section", route)
		}
	}
	// Every category round-trips through the route a launcher would emit.
	for _, category := range AllSettingsCategories {
		route, err := ParseSurfaceRoute(SettingsRoute(category).AsArg())
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := route.SettingsCategory(); !ok || got != category {
			t.Fatalf("%v: got %v, %v", category, got, ok)
		}
	}
}

// tests.rs:109-143
func TestHostsurfacePanelRoutesKeepTheLabelsTheHostsAlreadyUse(t *testing.T) {
	for _, route := range []SurfaceRoute{SettingsRoute(0), SettingsRoute(SettingsInput)} {
		if _, ok := route.Panel(); ok {
			t.Fatalf("%v opens a panel", route)
		}
	}
	keyboard, ok := SurfaceRoute{Surface: SurfaceKeyboard}.Panel()
	if !ok || keyboard.Label != "keyboard-panel" || keyboard.Query != "keyboard" {
		t.Fatalf("keyboard: %+v, %v", keyboard, ok)
	}
	// The vocabulary panel and the settings vocabulary page are two routes.
	if route, err := ParseSurfaceRoute("vocabulary"); err != nil || route != (SurfaceRoute{Surface: SurfaceVocabulary}) {
		t.Fatalf("vocabulary: %v, %v", route, err)
	}
	vocabulary, ok := SurfaceRoute{Surface: SurfaceVocabulary}.Panel()
	if !ok || vocabulary.Label != "vocabulary-panel" || vocabulary.Width != 560 || vocabulary.Height != 680 {
		t.Fatalf("vocabulary panel: %+v, %v", vocabulary, ok)
	}
	route, err := ParseSurfaceRoute("settings:vocabulary")
	if err != nil {
		t.Fatal(err)
	}
	if category, ok := route.SettingsCategory(); !ok || category != SettingsVocabulary {
		t.Fatalf("settings:vocabulary: %v, %v", category, ok)
	}
	for _, route := range AllSurfaceRoutes {
		panel, ok := route.Panel()
		if !ok {
			continue
		}
		// The window label is the query with the shared panel suffix.
		if panel.Label != panel.Query+"-panel" || panel.Width == 0 || panel.Height == 0 {
			t.Fatalf("%v: %+v", route, panel)
		}
	}
}

// tests.rs:145-182
func TestHostsurfaceWindowsPanelsOpenWhereTheShippedNativePanelsDid(t *testing.T) {
	for _, tc := range []struct {
		surface       Surface
		width, height uint32
		placement     PanelPlacement
	}{
		{SurfaceEmoji, 550, 610, PlacementCenter},
		{SurfaceHandwriting, 980, 650, PlacementCenter},
		{SurfaceKeyboard, 1100, 400, PlacementBottomCenter},
	} {
		panel, ok := SurfaceRoute{Surface: tc.surface}.PanelFor(hostplatform.Windows)
		if !ok || panel.Width != tc.width || panel.Height != tc.height || panel.Placement != tc.placement {
			t.Fatalf("%v: %+v, %v", tc.surface, panel, ok)
		}
	}
	for _, route := range AllSurfaceRoutes {
		shared, sharedOK := route.Panel()
		// Labels and routes never change per host, only the geometry.
		windows, windowsOK := route.PanelFor(hostplatform.Windows)
		if windowsOK != sharedOK || windows.Label != shared.Label || windows.Query != shared.Query || windows.Title != shared.Title {
			t.Fatalf("%v: windows %+v, shared %+v", route, windows, shared)
		}
		// Every other host keeps the shared geometry.
		for _, platform := range []hostplatform.Platform{hostplatform.MacOS, hostplatform.Linux} {
			if panel, ok := route.PanelFor(platform); ok != sharedOK || panel != shared {
				t.Fatalf("%v on %v: %+v", route, platform, panel)
			}
		}
	}
}

// tests.rs:611-625
func TestHostsurfacePlatformNamesRoundTrip(t *testing.T) {
	for _, platform := range hostsurfacePlatforms {
		if got, err := hostplatform.Parse(platform.AsStr()); err != nil || got != platform {
			t.Fatalf("%v: got %v, %v", platform, got, err)
		}
	}
	if _, err := hostplatform.Parse(""); !errors.Is(err, hostplatform.RouteEmpty) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := hostplatform.Parse("bsd"); !errors.Is(err, hostplatform.RouteUnknown) {
		t.Fatalf("bsd: %v", err)
	}
}

// The serde forms host-api writes into parse_surface_route's envelope (host-api ffi/host.rs:152-162): SurfaceRoute is adjacently tagged, SettingsCategory kebab-case.
func TestHostsurfaceSurfaceRouteSerializesAsSerde(t *testing.T) {
	for _, tc := range []struct {
		route SurfaceRoute
		want  string
	}{
		{SettingsRoute(0), `{"surface":"settings","category":null}`},
		{SettingsRoute(SettingsTypingStatistics), `{"surface":"settings","category":"typing-statistics"}`},
		{SurfaceRoute{Surface: SurfaceCloudClipboard}, `{"surface":"cloud-clipboard"}`},
	} {
		got, err := sjson.Marshal(tc.route)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%v: got %s, %v; want %s", tc.route, got, err, tc.want)
		}
	}
	for _, route := range []SurfaceRoute{{}, {Surface: SurfaceEmoji, Category: SettingsInput}} {
		if got, err := sjson.Marshal(route); err == nil {
			t.Fatalf("%+v marshals to %s", route, got)
		}
	}
	for _, category := range AllSettingsCategories {
		var back SettingsCategory
		text, err := category.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		if err := back.UnmarshalText(text); err != nil || back != category {
			t.Fatalf("%v: got %v, %v", category, back, err)
		}
	}
}
