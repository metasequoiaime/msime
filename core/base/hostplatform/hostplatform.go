// Package hostplatform is the Go port of HostPlatform and RouteError from crates/client-core/src/host_surface.rs. It is a leaf package: in Rust theme.rs imports HostPlatform from host_surface while host_surface imports preferences and preferences imports theme, a module cycle Go packages cannot form, so the platform vocabulary lives here on its own and the theme, preferences and surface ports all import it.
package hostplatform

// RouteError is why a route or a platform name was rejected; its messages are the Rust thiserror ones.
type RouteError uint8

const (
	// RouteEmpty: the route or name is empty.
	RouteEmpty RouteError = iota + 1
	// RouteTooLong: the route is longer than a surface route may be.
	RouteTooLong
	// RouteIllegalCharacter: the route contains a character a shell or a line-framed channel would reinterpret.
	RouteIllegalCharacter
	// RouteUnknown: the route or name is not a known one.
	RouteUnknown
)

func (e RouteError) Error() string {
	switch e {
	case RouteEmpty:
		return "route is empty"
	case RouteTooLong:
		return "route is too long"
	case RouteIllegalCharacter:
		return "route contains an unsupported character"
	case RouteUnknown:
		return "route is not a known surface"
	}
	return "invalid route error"
}

// Platform is the host an input method or settings surface runs in. The zero value is no platform: Parse never returns it and every method treats it as unknown.
type Platform uint8

const (
	Windows Platform = iota + 1
	MacOS
	Linux
	Android
	IOS
	// Harmony is the HarmonyOS phone host. Its keyboard is an InputMethodExtensionAbility panel, so it groups with the mobile hosts rather than the desktop ones.
	Harmony
)

// MaxCandidatePageSize is client-core's preferences::MAX_CANDIDATE_PAGE_SIZE (crates/client-core/src/preferences.rs), the largest candidate page any host lays out. It is repeated here so this package stays a leaf; the preferences port uses this constant.
const MaxCandidatePageSize uint8 = 10

// Parse reads the platform names settings-host init, settings.host_capabilities and the host libraries accept. The spellings are an interface: they are exactly the Rust ones, case-sensitive.
func Parse(value string) (Platform, error) {
	switch value {
	case "windows":
		return Windows, nil
	case "macos":
		return MacOS, nil
	case "linux":
		return Linux, nil
	case "android":
		return Android, nil
	case "ios":
		return IOS, nil
	case "harmony":
		return Harmony, nil
	case "":
		return 0, RouteEmpty
	}
	return 0, RouteUnknown
}

// AsStr is the name Parse reads back, also the serde kebab-case spelling of the Rust enum. It is empty for the zero value.
func (p Platform) AsStr() string {
	switch p {
	case Windows:
		return "windows"
	case MacOS:
		return "macos"
	case Linux:
		return "linux"
	case Android:
		return "android"
	case IOS:
		return "ios"
	case Harmony:
		return "harmony"
	}
	return ""
}

// String is AsStr.
func (p Platform) String() string { return p.AsStr() }

// IsDesktop reports whether the host owns separate panel windows; mobile hosts render the shared UI inside a single activity or container app.
func (p Platform) IsDesktop() bool {
	return p == Windows || p == MacOS || p == Linux
}

// MaxCandidatePageSize is the most candidates this host lays out on one page, HostCapabilities::max_candidate_page_size. It is 0 for the zero value.
func (p Platform) MaxCandidatePageSize() uint8 {
	switch p {
	case MacOS, Linux, Android:
		return MaxCandidatePageSize
	case Windows, IOS, Harmony:
		return 9
	}
	return 0
}

// ShowsNextWordPrediction reports whether the host shows next-word prediction after a commit (the next_word_prediction preference), HostCapabilities::next_word_prediction. Every host does today.
func (p Platform) ShowsNextWordPrediction() bool {
	switch p {
	case Android, Linux, MacOS, Windows, IOS, Harmony:
		return true
	}
	return false
}

// ReadsMixedInputMinimumPrefix reports whether the host reads the mixed Chinese-English trigger length from the preferences, HostCapabilities::mixed_input_minimum_prefix. Only the touch hosts do; the desktop hosts use the default.
func (p Platform) ReadsMixedInputMinimumPrefix() bool {
	return p == Android || p == IOS || p == Harmony
}

// FixedAICandidateLimit is the AI candidate count the host uses regardless of ai_assistant.candidate_limit, HostCapabilities::fixed_ai_candidate_limit; ok is false when the host follows the preference (Rust None).
func (p Platform) FixedAICandidateLimit() (limit uint8, ok bool) {
	switch p {
	case MacOS, Windows, Linux, Harmony:
		return 3, true
	}
	return 0, false
}

// FixedEffectIntensity is the typing effect intensity (0-100) the host uses regardless of plugins.effect_intensity, HostCapabilities::fixed_effect_intensity; ok is false when the host follows the preference (Rust None).
func (p Platform) FixedEffectIntensity() (intensity uint8, ok bool) {
	switch p {
	case MacOS, Windows, Harmony:
		return 50, true
	}
	return 0, false
}
