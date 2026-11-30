// Package prefs is the Go port of crates/client-core/src/preferences.rs and its submodules (preferences/*.rs), together with the preference value types that P1 moved to crates/engine-runtime/src/prefs/types.rs and that client-core re-exports unchanged: the preference value types and enums, the sections, the Preferences document with its defaults, validation and default omission, and the store that reads and writes preferences.json.
//
// Byte compatibility with the Rust writers is the contract (design 2026-11-15-nsgo-go-core.md section 4). Every JSON byte this package writes, digests or compares goes through msime/core/base/sjson, never encoding/json: struct fields are declared in Rust declaration order, every field carries an explicit json name, and sjson's go-json-experiment tag rules stand in for serde's attributes.
//
// The encoding conventions of the value types:
//
//   - A unit enum is a uint8 type whose zero value is the Rust #[default] variant, so omitzero on a field is skip_serializing_if = "X::is_default". An enum without a Rust Default has its first declared variant as the zero value. String returns the serde name, MarshalText writes it, and UnmarshalJSON reads what serde reads: a derived Deserialize takes the name (or serde_json's single-key {"name": null} enum form) and fails on anything else, while the enums with a hand-written lenient Deserialize read an unknown string as the default and still fail on a value that is not a string.
//   - Option<T> is *T: nil writes null, unless the Rust field is skip_serializing_if = "Option::is_none", which is omitzero.
//   - A struct marked #[serde(default)] has an UnmarshalJSON that starts from the struct's own Default before reading, so a member missing from the input takes that default exactly as serde does, whatever value the Go field held before.
//   - A skip_serializing_if predicate that is not Go's zero value is carried by a MarshalJSON that leaves the field out where Rust does.
package prefs
