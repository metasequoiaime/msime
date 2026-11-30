package svc

import (
	"testing"

	"msime/core/wire"
)

func TestAreasNeverOverwriteAnotherAreasMethods(t *testing.T) {
	seen := map[string]string{}
	deps := &Deps{Getenv: func(string) string { return "" }, HostParams: func() (HostParams, bool) { return HostParams{}, false }}
	deps.fill()
	for _, area := range sortedAreas() {
		if area.register == nil {
			continue
		}
		core := wire.New(wire.Options{})
		t.Cleanup(func() { _ = core.Close() })
		area.register(core, deps)
		for _, method := range core.Describe().Methods {
			if wire.IsAdapter(method.Name) {
				continue
			}
			if previous, duplicate := seen[method.Name]; duplicate {
				t.Errorf("method %s is registered by both %s and %s", method.Name, previous, area.name)
			}
			seen[method.Name] = area.name
		}
	}
	if len(seen) == 0 {
		t.Fatal("no service methods were registered")
	}
}
