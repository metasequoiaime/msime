// Package svc is the Go method table of design section 3.1: wire v1 method names mapped to Go handlers, registered on a wire.Core behind core/router while methods move from the Rust core (crates/host-api's dispatcher and crates/settings-host) to Go.
//
// Areas register themselves: each area file calls addArea from its init with a function that adds the area's methods to a wire.Core, and addPostHooks for the post hooks it declares, so no central list names them and packages that add areas in parallel never edit the same file. Unexported identifiers in an area file carry the area's name as a prefix for the same reason. Register runs every area; RouterOptions hands Register, the post hooks and the dispatch.describe identity to router.New.
//
// The rest of the package reproduces what every Rust method relies on, so that a method moved to Go answers byte for byte what the Rust one answers:
//
//   - Init and HostParams: msime_settings_host_init's request, checks and answer (crates/settings-host/src/lib.rs:53-157), with the first-wins registration points the platform areas install (HostPathsResolver, SystemInputProbe; crates/settings-host/src/registry.rs:13-51).
//   - OK, Err, InvalidParams, UnknownMethod and Result: the dispatcher's envelopes (crates/host-api/src/dispatch/mod.rs:343-370, 535-537).
//   - Parse, ParseValue, TakesNoParams and U53: request decoding as serde_json 1.0.154 decodes it into a #[derive(Deserialize)] struct, error messages and their line and column included (Request::parse, mod.rs:148-154).
//   - DecodeRow: the decoding of the C export rows (crates/host-api/src/dispatch/builtin.rs:183-249).
//   - Spec: method descriptions as dispatch.describe reports them (mod.rs:206-330).
//   - ReadHostOptions: the HostOptions document as settings-host reads it (crates/settings-host/src/settings.rs:80-93).
package svc
