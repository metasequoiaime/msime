#!/usr/bin/env python3
"""Check shared/contracts/preferences/typing-fields.json, and generate the Rust side of it.

typing-fields.json lists the top-level preference keys that the per-key code reads (the typing subset). engine-runtime's build script turns it into `TypingPreferences`; the Go track generates its own reader from the same file. Run bare, this script checks that:

- the document validates against typing-fields.schema.json;
- every key is a `pub` field of client-core's `Preferences`, listed once;
- every typed entry names a primitive or a `pub` type under crates/engine-runtime/src whose name matches the `Preferences` field's type, and every opaque entry is `serde_json::Value`;
- the `by_edition` and `by_platform` keys are edition ids from editions.json and platform names of engine-runtime's `Platform`, and no entry has both;
- crates/engine-runtime names no msime-client-core, -services, -providers or -base crate, in its source or its manifest;
- the README documents how to add a field.

With `--emit-rust <file>` it writes the generated Rust instead (engine-runtime's build.rs runs it that way), after the checks on the document itself. Standard library only, so the build needs nothing beyond the Python it already requires for OpenCC.
"""

from __future__ import annotations

import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
CONTRACT = ROOT / "shared/contracts/preferences"
FIELDS = CONTRACT / "typing-fields.json"
SCHEMA = CONTRACT / "typing-fields.schema.json"
README = CONTRACT / "README.md"
PREFERENCES = ROOT / "crates/client-core/src/preferences.rs"
EDITIONS = ROOT / "shared/contracts/editions.json"
ENGINE_RUNTIME = ROOT / "crates/engine-runtime"
PLATFORM = ENGINE_RUNTIME / "src/platform.rs"

PRIMITIVES = {"bool", "u8", "u16", "u32", "u64", "usize", "i8", "i16", "i32", "i64", "f32", "f64", "String"}
OPAQUE_TYPE = "serde_json::Value"
ENGINE_RUNTIME_PATH = "msime_engine_runtime::"
FORBIDDEN_CRATES = re.compile(r"msime[_-]client[_-](core|services|providers|base)\b")


def validate(value, schema: dict, root: dict, where: str, errors: list[str]) -> None:
    """The subset of JSON Schema typing-fields.schema.json uses: $ref into $defs, type, const, enum, pattern, minimum, properties, required, additionalProperties, propertyNames, items, minItems and uniqueItems."""
    if "$ref" in schema:
        name = schema["$ref"].removeprefix("#/$defs/")
        validate(value, root["$defs"][name], root, where, errors)
        return
    kinds = schema.get("type")
    if kinds is not None:
        kinds = [kinds] if isinstance(kinds, str) else kinds
        actual = {
            dict: "object",
            list: "array",
            str: "string",
            bool: "boolean",
            type(None): "null",
        }.get(type(value), "integer" if isinstance(value, int) else "number")
        if actual not in kinds and not (actual == "integer" and "number" in kinds):
            errors.append(f"{where}: expected {' or '.join(kinds)}, found {actual}")
            return
    if "const" in schema and value != schema["const"]:
        errors.append(f"{where}: expected {schema['const']!r}, found {value!r}")
    if "enum" in schema and value not in schema["enum"]:
        errors.append(f"{where}: {value!r} is not one of {schema['enum']}")
    if isinstance(value, str) and "pattern" in schema and not re.search(schema["pattern"], value):
        errors.append(f"{where}: {value!r} does not match {schema['pattern']}")
    if isinstance(value, int) and not isinstance(value, bool) and "minimum" in schema and value < schema["minimum"]:
        errors.append(f"{where}: {value} is below {schema['minimum']}")
    if isinstance(value, dict):
        properties = schema.get("properties", {})
        for key in schema.get("required", []):
            if key not in value:
                errors.append(f"{where}: missing {key!r}")
        for key, item in value.items():
            if "propertyNames" in schema:
                validate(key, schema["propertyNames"], root, f"{where} key {key!r}", errors)
            if key in properties:
                validate(item, properties[key], root, f"{where}.{key}", errors)
            elif schema.get("additionalProperties") is False:
                errors.append(f"{where}: {key!r} is not allowed")
            elif isinstance(schema.get("additionalProperties"), dict):
                validate(item, schema["additionalProperties"], root, f"{where}.{key}", errors)
    if isinstance(value, list):
        if len(value) < schema.get("minItems", 0):
            errors.append(f"{where}: needs at least {schema['minItems']} items")
        if schema.get("uniqueItems") and len({json.dumps(item, sort_keys=True) for item in value}) != len(value):
            errors.append(f"{where}: items are not unique")
        if "items" in schema:
            for index, item in enumerate(value):
                validate(item, schema["items"], root, f"{where}[{index}]", errors)


def load_document(errors: list[str]) -> dict:
    document = json.loads(FIELDS.read_text(encoding="utf-8"))
    schema = json.loads(SCHEMA.read_text(encoding="utf-8"))
    validate(document, schema, schema, "typing-fields.json", errors)
    if errors:
        return document
    keys = [field["key"] for field in document["fields"]]
    duplicates = sorted({key for key in keys if keys.count(key) > 1})
    if duplicates:
        errors.append(f"typing-fields.json: keys listed more than once: {duplicates}")
    for field in document["fields"]:
        if field["opaque"] != (field["type"] == OPAQUE_TYPE):
            errors.append(f"{field['key']}: an entry is opaque exactly when its type is {OPAQUE_TYPE}")
    return document


def preferences_fields() -> dict[str, str]:
    """The `pub` fields of client-core's `Preferences` and their declared types."""
    source = PREFERENCES.read_text(encoding="utf-8")
    body = re.search(r"\npub struct Preferences \{\n(.*?)\n\}\n", source, re.S)
    if not body:
        raise SystemExit(f"{PREFERENCES.relative_to(ROOT)}: `pub struct Preferences` not found; the parser needs updating")
    fields = {}
    for line in body.group(1).splitlines():
        match = re.match(r"    pub ([a-z_0-9]+): (.+),$", line)
        if match:
            fields[match.group(1)] = match.group(2)
    return fields


def type_name(rust_type: str) -> str:
    """The type with every path reduced to its last segment: `Option<a::b::C>` is `Option<C>`."""
    return re.sub(r"(?:[A-Za-z_][A-Za-z_0-9]*::)+", "", rust_type)


def engine_runtime_paths(rust_type: str) -> list[str]:
    return re.findall(r"msime_engine_runtime(?:::[A-Za-z_][A-Za-z_0-9]*)+", rust_type)


def names_pub_type(path: str) -> bool:
    """Whether `msime_engine_runtime::a::b::T` is a `pub` struct, enum or type alias in module `a::b` of crates/engine-runtime/src, or in a module below it (a re-export through `pub use child::*`)."""
    *modules, name = path.removeprefix(ENGINE_RUNTIME_PATH).split("::")
    base = ENGINE_RUNTIME / "src" / pathlib.Path(*modules) if modules else ENGINE_RUNTIME / "src/lib"
    files = [base.with_suffix(".rs"), base / "mod.rs"]
    if base.is_dir():
        files.extend(sorted(base.rglob("*.rs")))
    declaration = re.compile(rf"^pub (?:struct|enum|type) {re.escape(name)}\b", re.M)
    return any(file.is_file() and declaration.search(file.read_text(encoding="utf-8")) for file in files)


def platform_names() -> set[str]:
    source = PLATFORM.read_text(encoding="utf-8")
    return set(re.findall(r'Self::\w+ => "([a-z-]+)"', source))


def check_keys_and_types(document: dict, errors: list[str]) -> None:
    fields = preferences_fields()
    for field in document["fields"]:
        key = field["key"]
        if key not in fields:
            errors.append(f"{key}: not a pub field of Preferences in {PREFERENCES.relative_to(ROOT)}")
            continue
        rust_type = field["type"]
        if field["opaque"]:
            continue
        if rust_type in PRIMITIVES:
            pass
        else:
            paths = engine_runtime_paths(rust_type)
            if not paths or re.sub(r"msime_engine_runtime(?:::\w+)+", "", rust_type) not in {"", "Option<>", "Vec<>"}:
                errors.append(f"{key}: {rust_type!r} is neither a primitive nor a type under {ENGINE_RUNTIME_PATH} (optionally in Option<> or Vec<>)")
                continue
            for path in paths:
                if not names_pub_type(path):
                    errors.append(f"{key}: {path} is not a pub type under {(ENGINE_RUNTIME / 'src').relative_to(ROOT)}")
        if type_name(rust_type) != type_name(fields[key]):
            errors.append(f"{key}: typing-fields.json says {rust_type!r} but Preferences declares {fields[key]!r}")


def check_default_keys(document: dict, errors: list[str]) -> None:
    editions = {edition["id"] for edition in json.loads(EDITIONS.read_text(encoding="utf-8"))["editions"]}
    platforms = platform_names()
    if len(platforms) != 6:
        errors.append(f"{PLATFORM.relative_to(ROOT)}: expected six platform names, found {sorted(platforms)}")
    for field in document["fields"]:
        default = field["default"]
        unknown = set(default.get("by_edition", {})) - editions
        if unknown:
            errors.append(f"{field['key']}: by_edition names editions not in editions.json: {sorted(unknown)}")
        unknown = set(default.get("by_platform", {})) - platforms
        if unknown:
            errors.append(f"{field['key']}: by_platform names platforms engine-runtime does not have: {sorted(unknown)}")
        if default.get("by_edition") and default.get("by_platform"):
            errors.append(f"{field['key']}: has both by_edition and by_platform; the platform value would hide the edition value")


def check_dependency_rule(errors: list[str]) -> None:
    # Imported here, not at the top: the build runs this script with `--emit-rust` and needs only Python 3.10, and tomllib is 3.11.
    import tomllib

    for path in sorted(ENGINE_RUNTIME.rglob("*.rs")):
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            if re.search(r"msime_client_(core|services|providers|base)\b", line):
                errors.append(f"{path.relative_to(ROOT)}:{number}: engine-runtime must not name a msime-client crate")
    manifest = tomllib.loads((ENGINE_RUNTIME / "Cargo.toml").read_text(encoding="utf-8"))
    tables = [manifest.get(name, {}) for name in ("dependencies", "dev-dependencies", "build-dependencies")]
    for target in manifest.get("target", {}).values():
        tables.extend(target.get(name, {}) for name in ("dependencies", "dev-dependencies", "build-dependencies"))
    for table in tables:
        for name, spec in table.items():
            package = spec.get("package", name) if isinstance(spec, dict) else name
            if FORBIDDEN_CRATES.fullmatch(package) or FORBIDDEN_CRATES.fullmatch(name):
                errors.append(f"crates/engine-runtime/Cargo.toml: depends on {package}")


def check_readme(errors: list[str]) -> None:
    text = README.read_text(encoding="utf-8")
    if not re.search(r"^## Adding a field$", text, re.M):
        errors.append(f"{README.relative_to(ROOT)}: no '## Adding a field' section")
    for needle in ("typing-fields.json", "MSIME_TYPING_FIELDS_DEFAULTS_OUT", "read_migrations"):
        if needle not in text:
            errors.append(f"{README.relative_to(ROOT)}: does not mention {needle}")


def rust_string(text: str) -> str:
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def rust_type(field: dict) -> str:
    if field["opaque"]:
        return "::serde_json::Value"
    text = field["type"].replace(ENGINE_RUNTIME_PATH, "crate::")
    return re.sub(r"\bOption<", "::core::option::Option<", re.sub(r"\bVec<", "::std::vec::Vec<", text))


def emit_rust(document: dict, output: pathlib.Path) -> None:
    fields = document["fields"]
    lines = [
        "// @generated by scripts/test-typing-fields-parity.py --emit-rust from shared/contracts/preferences/typing-fields.json. Do not edit; change the json and rebuild.",
        "",
        "/// The typing subset of the preferences: one field per entry of typing-fields.json, named and typed as the same top-level field of client-core's `Preferences`. Opaque entries are kept as the field's JSON value, which engine-runtime compares but does not interpret.",
        "#[derive(Clone, Debug, PartialEq, ::serde::Serialize, ::serde::Deserialize)]",
        "pub struct TypingPreferences {",
    ]
    for field in fields:
        kind = "opaque" if field["opaque"] else "typed"
        lines.append(f"    /// `{field['key']}` ({kind}; surfaces: {', '.join(field['surfaces'])}).")
        lines.append(f"    pub {field['key']}: {rust_type(field)},")
    lines += [
        "}",
        "",
        "/// typing-fields.json as compiled in.",
        f"pub const TYPING_FIELDS_JSON: &str = include_str!({rust_string(str(FIELDS))});",
        "",
        "/// The `version` of typing-fields.json.",
        f"pub const TYPING_FIELDS_VERSION: u32 = {int(document['version'])};",
        "",
        "/// Every key of typing-fields.json, in its order.",
        f"pub const TYPING_FIELD_KEYS: [&str; {len(fields)}] = [",
    ]
    lines += [f"    {rust_string(field['key'])}," for field in fields]
    lines += [
        "];",
        "",
        "/// Builds a [`TypingPreferences`](crate::prefs::typing::TypingPreferences) from any value with fields of the same names: typed fields are cloned, so a field that is missing or has another type is a compile error at the call; opaque fields are converted with `serde_json::to_value`.",
        "#[macro_export]",
        "macro_rules! typing_preferences_from {",
        "    ($source:expr) => {{",
        "        let source = &$source;",
        "        $crate::prefs::typing::TypingPreferences {",
    ]
    for field in fields:
        key = field["key"]
        if field["opaque"]:
            lines.append(f"            {key}: $crate::prefs::typing::opaque_value(&source.{key}),")
        else:
            lines.append(f"            {key}: ::core::clone::Clone::clone(&source.{key}),")
    lines += ["        }", "    }};", "}", ""]
    text = "\n".join(lines)
    if not output.exists() or output.read_text(encoding="utf-8") != text:
        output.write_text(text, encoding="utf-8")


def main(arguments: list[str]) -> int:
    errors: list[str] = []
    document = load_document(errors)
    if len(arguments) == 2 and arguments[0] == "--emit-rust":
        if errors:
            print("\n".join(errors), file=sys.stderr)
            return 1
        emit_rust(document, pathlib.Path(arguments[1]))
        return 0
    if arguments:
        print("usage: test-typing-fields-parity.py [--emit-rust <file>]", file=sys.stderr)
        return 2
    if not errors:
        check_keys_and_types(document, errors)
        check_default_keys(document, errors)
    check_dependency_rule(errors)
    check_readme(errors)
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"typing-fields: {len(document['fields'])} keys of Preferences, types and defaults agree with client-core, engine-runtime and editions.json")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
