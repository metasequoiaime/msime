package router

import (
	"fmt"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
)

//go:generate go run ./internal/genroutes

// State is how one method is routed.
type State string

const (
	// Rust sends the method to the fallback.
	Rust State = "rust"
	// Shadow sends it to both, answers with Rust's envelope and reports a Go envelope that differs. Only for pure functions (request building, parsing, markdown, world clock, the *_endpoint_issue checks), on development builds.
	Shadow State = "shadow"
	// Go answers it from the Go core.
	Go State = "go"
)

// Valid reports whether s is one of the three states.
func (s State) Valid() bool { return s == Rust || s == Shadow || s == Go }

// EnvRoute is the emergency switch: comma-separated method=state pairs that override every other route, such as MSIME_CORE_ROUTE=settings.save_preferences=rust.
const EnvRoute = "MSIME_CORE_ROUTE"

// lookupEnv is os.Getenv, read once per New.
var lookupEnv = os.Getenv

// Route is one entry of the generated table: the method's state and the GOOS values it applies on, nil for every GOOS. A go or shadow route whose GOOS does not list the running GOOS resolves to rust.
type Route struct {
	State State
	GOOS  []string
}

// AppliesOn reports whether the route applies on goos.
func (r Route) AppliesOn(goos string) bool { return len(r.GOOS) == 0 || slices.Contains(r.GOOS, goos) }

// On returns the state the route resolves to on goos.
func (r Route) On(goos string) State {
	if r.State != Rust && !r.AppliesOn(goos) {
		return Rust
	}
	return r.State
}

// hostGOOS is the GOOS routes are resolved for; tests replace it.
var hostGOOS = runtime.GOOS

// Generated returns a copy of the generated table: every wire v1 method the Rust core describes, and the other platforms' and Go-only methods routes.json lists, by name, with its route.
func Generated() map[string]Route {
	out := make(map[string]Route, len(generated))
	for name, r := range generated {
		out[name] = Route{State: r.State, GOOS: slices.Clone(r.GOOS)}
	}
	return out
}

// resolveRoutes resolves table for goos, then layers overrides, then the MSIME_CORE_ROUTE value env, which overrides everything.
func resolveRoutes(table map[string]Route, goos string, overrides map[string]State, env string) (map[string]State, error) {
	routes := make(map[string]State, len(table))
	for name, r := range table {
		routes[name] = r.On(goos)
	}
	for name, st := range overrides {
		if !st.Valid() {
			return nil, fmt.Errorf("router: %s: unknown state %q", name, st)
		}
		routes[name] = st
	}
	forced, err := ParseEnv(env)
	if err != nil {
		return nil, err
	}
	maps.Copy(routes, forced)
	return routes, nil
}

// ParseEnv parses a MSIME_CORE_ROUTE value. Blank entries are skipped; a malformed entry or an unknown state is an error rather than ignored, since the variable exists to force a route in an emergency.
func ParseEnv(env string) (map[string]State, error) {
	out := map[string]State{}
	for entry := range strings.SplitSeq(env, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, st, ok := strings.Cut(entry, "=")
		name, st = strings.TrimSpace(name), strings.TrimSpace(st)
		if !ok || name == "" {
			return nil, fmt.Errorf("router: %s: %q is not method=state", EnvRoute, entry)
		}
		if !State(st).Valid() {
			return nil, fmt.Errorf("router: %s: %s: unknown state %q, want rust, shadow or go", EnvRoute, name, st)
		}
		out[name] = State(st)
	}
	return out, nil
}
