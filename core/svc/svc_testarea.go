//go:build msime_svc_testarea

package svc

import (
	"msime/core/wire"
)

// This file is a test-only area, built only with the msime_svc_testarea tag, so core/internal/difftest can show that its route helper forces a method to Go and that the Go answer is what the replay compares (TestRustVsGoRouteHelper). It serves parse_surface_route, described as the Rust row describes it (crates/host-api/src/dispatch/table.rs:190), by handing the call to the Rust core through Deps.Rust: what a replay sees is the Rust answer, now reached through the Go core. No build without the tag contains it.

// testareaMarkEnv, when it is 1 in the environment, makes the test area answer testarea_marked instead, so a test can tell the Go core answered.
const testareaMarkEnv = "MSIME_SVC_TESTAREA_MARK"

// testareaSpec is parse_surface_route's row.
var testareaSpec = Spec{
	Name: "parse_surface_route",
	Args: RowArgs([]RowArg{{Name: "value", Kind: KindText}}),
}

func init() {
	addArea("testarea", testareaRegister)
}

func testareaRegister(c *wire.Core, d *Deps) {
	Handle(c, testareaSpec, func(r *Request) []byte {
		if d.Getenv(testareaMarkEnv) == "1" {
			return Err("testarea_marked", nil)
		}
		if d.Rust == nil {
			return Err(wire.CodeHostUnavailable, nil)
		}
		env, err := d.Rust.Call(r.Ctx, r.Method, r.Params)
		if err != nil {
			return Err(wire.CodeHostUnavailable, nil)
		}
		return env
	})
}
