package router

import "testing"

func TestHarmonyAccountSettingsRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := []string{"account_harmony_settings_export", "account_harmony_settings_apply"}
	routes, err := resolveRoutes(generated, "ohos", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range methods {
		if routes[name] != Go {
			t.Fatalf("%s route = %s", name, routes[name])
		}
	}
	routes, err = resolveRoutes(generated, "ohos", nil, "account_harmony_settings_export=rust")
	if err != nil {
		t.Fatal(err)
	}
	if routes[methods[0]] != Rust || routes[methods[1]] != Go {
		t.Fatalf("rollback changed routes: export=%s apply=%s", routes[methods[0]], routes[methods[1]])
	}
	if got := generated[methods[0]].On("darwin"); got != Rust {
		t.Fatalf("Harmony route leaked to darwin: %s", got)
	}
}
