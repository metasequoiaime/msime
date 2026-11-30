// Package hostenv gathers what the host hands the settings app at launch: the route to open, the host options file, the host library and, on phones, the embedding host's parameters; and resolves the directories the app works in.
package hostenv

import (
	"errors"
	"strings"
)

// MaxRouteBytes is the longest route accepted, as client-core's SurfaceRoute::parse (MAX_ROUTE_BYTES).
const MaxRouteBytes = 64

// Route is a parsed surface route: Surface is the head ("settings", or a panel or mobile root such as "emoji", "home" or "try-keyboard") and Page the settings category after "settings:", empty for the default page.
type Route struct {
	Surface string
	Page    string
}

// SurfaceSettings is the settings surface's head.
const SurfaceSettings = "settings"

// String writes r back in its wire form.
func (r Route) String() string {
	if r.Page == "" {
		return r.Surface
	}
	return r.Surface + ":" + r.Page
}

// IsSettings reports whether r opens the settings surface.
func (r Route) IsSettings() bool { return r.Surface == SurfaceSettings }

// Route errors.
var (
	ErrRouteEmpty   = errors.New("hostenv: empty route")
	ErrRouteTooLong = errors.New("hostenv: route longer than 64 bytes")
	ErrRouteChar    = errors.New("hostenv: route has a character outside [a-z0-9:-]")
	ErrRouteShape   = errors.New("hostenv: only settings takes a sub-route, and only one")
)

// ParseRoute checks raw's syntax as client-core does: at most 64 bytes of [a-z0-9:-], and a sub-route only after "settings". It does not check that the page exists; the shell's router resolves pages against its registry.
func ParseRoute(raw string) (Route, error) {
	if raw == "" {
		return Route{}, ErrRouteEmpty
	}
	if len(raw) > MaxRouteBytes {
		return Route{}, ErrRouteTooLong
	}
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == ':') {
			return Route{}, ErrRouteChar
		}
	}
	head, tail, sub := strings.Cut(raw, ":")
	if !sub {
		return Route{Surface: head}, nil
	}
	if head != SurfaceSettings || tail == "" || strings.Contains(tail, ":") {
		return Route{}, ErrRouteShape
	}
	return Route{Surface: head, Page: tail}, nil
}

// RouteFromProcess returns the route a desktop host passed: the first --route=<r> argument after the program name, else MSIME_CLIENT_ROUTE (which the Windows server sets in the child's environment). A malformed route yields the zero Route, which opens the default settings page rather than failing the launch, as the Tauri shell does.
func RouteFromProcess(args []string, getenv func(string) string) Route {
	raw, found := "", false
	if len(args) > 1 {
		for _, a := range args[1:] {
			if v, ok := strings.CutPrefix(a, "--route="); ok {
				raw, found = v, true
				break
			}
		}
	}
	if !found {
		raw = getenv("MSIME_CLIENT_ROUTE")
	}
	r, err := ParseRoute(strings.TrimSpace(raw))
	if err != nil {
		return Route{}
	}
	return r
}
