# Typing preference fields

`typing-fields.json` lists the top-level preference keys that the per-key code reads: the options the engine is built with, the runtime's per-session switches, punctuation routing, the online and translation queries, commit post-processing, the reply to a preferences update, and the usage-reporting consent the spool checks. It is the single list both tracks build from:

- Rust: `crates/engine-runtime/build.rs` runs `scripts/test-typing-fields-parity.py --emit-rust` and includes the result in `msime_engine_runtime::prefs::typing`: the `TypingPreferences` struct (one field per entry), `TYPING_FIELDS_JSON`, `TYPING_FIELDS_VERSION`, `TYPING_FIELD_KEYS` and the `typing_preferences_from!` macro. host-api converts client-core's `Preferences` with that macro (`crates/host-api/src/typing_preferences.rs`), so a key whose field is missing or has another type in `Preferences` does not compile.
- Go: the Go track generates its reader from the same file and checks it against this one.

The full preference schema, recovery and every write stay with the document's owner; this list is only what a process that types needs to read.

## Shape

```json
{
  "version": 1,
  "fields": [
    {
      "key": "candidate_page_size",
      "type": "u8",
      "opaque": false,
      "default": { "default": 6 },
      "engine_option": "first_page_rows",
      "surfaces": ["engine_options", "session"],
      "read_migrations": []
    }
  ]
}
```

- `key`: a top-level field of `Preferences` (`crates/client-core/src/preferences.rs`), with the same name in the preferences document.
- `type`: for a typed entry the Rust type of that field, a primitive or a path under `msime_engine_runtime` (optionally in `Option<>` or `Vec<>`); its last path segments match the type `Preferences` declares. For an opaque entry it is `serde_json::Value`.
- `opaque`: `true` when engine-runtime keeps the field as its JSON value and only compares it for equality. The host keeps interpreting these: the translation services (`custom_translation`, `local_translation`, `tencent_tmt`, `niutrans`), the plugin tables and key sounds (`plugins`), the floating toolbar in the update reply (`floating_toolbar`), and the reporting consent history (`usage_reporting_consent`, whose consent epoch only the spool parses).
- `default.default`: the field's JSON value in `Preferences::default()` on macOS. `default.by_edition` maps an edition id of `shared/contracts/editions.json` to the value `Preferences::for_edition` gives that edition, when it differs. `default.by_platform` maps a platform (`windows`, `macos`, `linux`, `android`, `ios`, `harmony`) to the value on that platform, for a field whose default goes through a `cfg!`. A reader takes `default`, then `by_edition` for its edition, then `by_platform` for its platform (`TypingPreferences::defaults`).
- `engine_option`: the `EngineOptions` field the key feeds, a list when it feeds several, `null` when it feeds none.
- `surfaces`: where the per-key code reads it: `engine_options` (the options the engine is built and rebuilt with), `session` (runtime switches set at session creation or on a preferences update, the key grid, the rebuild decision), `punctuation` (punctuation routing and repeat), `online` (cloud and AI candidate queries), `translation` (candidate translation queries), `commit` (commit post-processing), `response` (the reply to a preferences update), `spool` (the usage-reporting consent check).
- `read_migrations`: the read-time migrations that can change the key when an older document is read, by name. A reader without the document's owner applies the same rules.

## Defaults come from Rust

The default values are never written by hand. The `typing_preferences` tests in host-api compare them with `Preferences::default()` and `Preferences::for_edition` for every edition on the platform the tests run on, and with `MSIME_TYPING_FIELDS_DEFAULTS_OUT=<file>` the test `typing_fields_defaults_match_rust` also writes what Rust gives there:

```sh
rbuild --pull target/typing-fields-defaults.json -- env MSIME_TYPING_FIELDS_DEFAULTS_OUT=target/typing-fields-defaults.json cargo test -p msime-host-api typing_fields_defaults_match_rust
```

A relative path is taken from the repository root. The file has `platform`, `default` (every key's value in `Preferences::default()`) and `by_edition` (every edition's values in `Preferences::for_edition`). Copy the values into `default.default` (from macOS), `by_edition` (where an edition differs from `default`) and `by_platform` (from a run on each platform whose value differs; values of platforms you cannot run come from reading the `cfg!` branches).

## Adding a field

1. Make sure the field's type is defined in engine-runtime (`crates/engine-runtime/src/prefs/types.rs` or another engine-runtime module, re-exported by client-core at its old path), or that the field is opaque.
2. Add an entry to `typing-fields.json` in the order of the fields of `Preferences`, with `read_migrations` empty unless a read-time migration touches the key, and bump `version`.
3. Generate its defaults with the command above on macOS (and Linux when the default goes through a `cfg!`) and fill in `default`, `by_edition` and `by_platform`.
4. Run `python3 -I scripts/test-typing-fields-parity.py` and `cargo test -p msime-host-api typing_preferences`, and tell the Go track: the entry shape and the key list are a cross-track contract.
