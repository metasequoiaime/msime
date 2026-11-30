package router

import "testing"

func TestHarmonyAccountRouteUsesGoAndCanRollBack(t *testing.T) {
	routes, err := resolveRoutes(generated, "ohos", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if routes["account"] != Go {
		t.Fatalf("account route = %s", routes["account"])
	}
	routes, err = resolveRoutes(generated, "ohos", nil, "account=rust")
	if err != nil {
		t.Fatal(err)
	}
	if routes["account"] != Rust {
		t.Fatalf("account rollback route = %s", routes["account"])
	}
	if got := generated["account"].On("android"); got != Rust {
		t.Fatalf("Harmony account route leaked to Android: %s", got)
	}
}
