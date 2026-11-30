#!/usr/bin/env python3
"""shared/contracts/host-api-inventory/exports.json must list exactly the functions of msime_client.h and the #[no_mangle] exports of crates/host-api, each once, with a group, a target and callers, and must be what the generator produces from the current tree."""
from __future__ import annotations

import importlib.util
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
HEADER = ROOT / "crates/host-api/include/msime_client.h"
RUST_SRC = ROOT / "crates/host-api/src"
JNI = ROOT / "platforms/android/native/client_jni.cpp"
INVENTORY = ROOT / "shared/contracts/host-api-inventory/exports.json"
GENERATOR = ROOT / "scripts/gen-host-api-inventory.py"
GROUPS = {"A", "B", "C", "D"}
KINDS = {"engine", "codec", "go", "native"}
JNI_MAPS = re.compile(r"^(engine-jni-shim|native-only|core:[a-z0-9_]+(,[a-z0-9_]+)*)$")


def strip_c_comments(text: str) -> str:
    """Comments out, string literals kept (so a `//` inside a string does not start a comment)."""
    return re.sub(r'//[^\n]*|/\*.*?\*/|("(?:\\.|[^"\\\n])*")', lambda m: m.group(1) or " ", text, flags=re.S)


def header_functions(text: str) -> set[str]:
    """Every msime_client_* name followed by an argument list in the header: declarations and the static inline helpers. Function pointer typedefs name the type before `)(`, so they are not matched."""
    code = strip_c_comments(text)
    code = re.sub(r"^[ \t]*#[^\n]*", "", code, flags=re.M)
    return set(re.findall(r"\b(msime_client_\w+)\s*\(", code))


def rust_exports() -> set[str]:
    names = set()
    for path in sorted(RUST_SRC.rglob("*.rs")):
        parts = path.relative_to(RUST_SRC).parts
        if path.name == "tests.rs" or path.name.endswith("_tests.rs") or "tests" in parts[:-1]:
            continue
        code = strip_c_comments(path.read_text(encoding="utf-8"))
        names |= set(re.findall(r"#\[(?:unsafe\()?no_mangle\)?\][^;{]*?\bfn\s+(msime_client_\w+)", code, re.S))
    return names


def compare(declared: set[str], doc: dict) -> list[str]:
    """Header names against the inventory: every name exactly once, nothing extra."""
    errors = []
    listed = [e["name"] for e in doc["exports"]] + [h["name"] for h in doc["inline_helpers"]]
    for name in sorted({n for n in listed if listed.count(n) > 1}):
        errors.append(f"{name} appears {listed.count(name)} times in exports.json")
    for name in sorted(declared - set(listed)):
        errors.append(f"{name} is in msime_client.h but not in exports.json")
    # An export the header lacks is listed on purpose (and reported below as undeclared); anything else extra is stale.
    rust_only = {e["name"] for e in doc["exports"] if not e["declared_in_header"]}
    for name in sorted(set(listed) - declared - rust_only):
        errors.append(f"{name} is in exports.json but not in msime_client.h")
    return errors


def citations(text: str) -> list[str]:
    bad = []
    found = re.findall(r"([A-Za-z0-9_./+-]+\.[A-Za-z0-9]+|[A-Za-z0-9_./+-]*/[A-Za-z0-9_.+-]+):(\d+)", text)
    if not found:
        return ["no file:line citation"]
    for path, line in found:
        f = ROOT / path
        if not f.is_file():
            bad.append(f"{path} does not exist")
        elif int(line) > len(f.read_text(encoding="utf-8", errors="replace").split("\n")):
            bad.append(f"{path}:{line} is past the end")
    return bad


def main() -> int:
    errors: list[str] = []
    header_text = HEADER.read_text(encoding="utf-8")
    declared = header_functions(header_text)
    exported = rust_exports()
    doc = json.loads(INVENTORY.read_text(encoding="utf-8"))
    exports = doc["exports"]
    by_name = {e["name"]: e for e in exports}

    # 1. Header and Rust against the inventory.
    errors += compare(declared, doc)
    inline = {h["name"] for h in doc["inline_helpers"]}
    for name in sorted(exported - set(by_name)):
        errors.append(f"{name} is exported by crates/host-api but not in exports.json")
    for name in sorted(n for n, e in by_name.items() if e["exported_by_rust"] and n not in exported):
        errors.append(f"{name} is marked exported_by_rust but crates/host-api does not export it")
    for name in sorted(declared - inline - exported):
        errors.append(f"{name} is declared in msime_client.h but crates/host-api does not export it")
    for name in sorted(exported - declared):
        errors.append(f"{name} is exported by crates/host-api but msime_client.h does not declare it")

    # Every other msime_client_* name in the header is a type, listed once under header_types.
    code = re.sub(r"^[ \t]*#[^\n]*", "", strip_c_comments(header_text), flags=re.M)
    type_names = set(re.findall(r"\bmsime_client_\w+", code)) - declared
    listed_types = [h["name"] for h in doc["header_types"]]
    if sorted(listed_types) != sorted(type_names):
        errors.append(f"header_types differ from the header: missing {sorted(type_names - set(listed_types))}, extra {sorted(set(listed_types) - type_names)}")
    if len(listed_types) != len(set(listed_types)):
        errors.append("a header type is listed twice")

    # 2. Totals are what the sources say, not numbers written into the file.
    t = doc["totals"]
    expected = {
        "header_functions": len(declared - inline),
        "header_inline_helpers": len(inline & declared),
        "header_types": len(type_names),
        "rust_no_mangle_exports": len(exported),
        "exports": len(declared - inline | exported),
        "android_jni_entries": len(re.findall(r"JNIEXPORT\s", strip_c_comments(JNI.read_text(encoding="utf-8")))),
    }
    for key, value in expected.items():
        if t.get(key) != value:
            errors.append(f"totals.{key} is {t.get(key)}, the sources give {value}")
    if sum(t["by_group"].values()) != len(exports):
        errors.append("totals.by_group does not add up to the exports")

    # 3. Every export carries a group, a target and its callers.
    for e in exports:
        n = e["name"]
        if e["group"] not in GROUPS:
            errors.append(f"{n}: group {e['group']!r}")
        if e["target_kind"] not in KINDS or not e["target"]:
            errors.append(f"{n}: target {e['target_kind']!r} {e['target']!r}")
        if e["target_kind"] == "go" and not e["target"].startswith("go:core/"):
            errors.append(f"{n}: go target {e['target']!r} is not a go:core/ package")
        if e["target_kind"] == "codec" and not re.fullmatch(r"codec:[A-Z_0-9]+", e["target"]):
            errors.append(f"{n}: codec target {e['target']!r}")
        if e["target_kind"] == "engine" and (not e["target"].startswith("msime_engine_") or not e["abi_group"]):
            errors.append(f"{n}: engine target {e['target']!r} without an ABI group")
        if not isinstance(e["callers"], dict) or sorted(e["callers"]) != e["caller_processes"]:
            errors.append(f"{n}: caller_processes does not match callers")
        if e["no_caller"] != (not e["callers"]):
            errors.append(f"{n}: no_caller is wrong")
        if e["ambiguous"] and not e["why"]:
            errors.append(f"{n}: ambiguous without why")
        if e["signal_group"] and e["signal_group"] != e["group"] and not e["why"]:
            errors.append(f"{n}: group {e['group']} contradicts signal {e['signal_group']} without why")
        for field in ("why", "gap"):
            if e[field]:
                errors += [f"{n}: {field} {b}" for b in citations(e[field])]

    # 4. The sets the design asks for.
    sets = doc["sets"]
    per = sets["per_process"]
    for p in doc["processes"]:
        if sorted(per[p]) != sorted(e["name"] for e in exports if p in e["callers"]):
            errors.append(f"sets.per_process.{p} does not match the callers")
    if sets["windows-tip"] != per["windows-tip"] or not sets["windows-tip"]:
        errors.append("sets.windows-tip is missing or differs from the TIP's callers")
    keyboard = sorted(n for names in sets["ios-keyboard"].values() for n in names)
    if keyboard != sorted(per["ios-keyboard"]) or not keyboard:
        errors.append("sets.ios-keyboard does not partition the keyboard extension's exports")
    for area, names in sets["ios-keyboard"].items():
        for n in names:
            if n not in by_name:
                errors.append(f"sets.ios-keyboard.{area} holds {n}, which is not an export")
            elif by_name[n]["area"] != area:
                errors.append(f"sets.ios-keyboard.{area} holds {n}, whose area is {by_name[n]['area']}")
    for j in doc["android_jni"]:
        if not JNI_MAPS.match(j["maps_to"]):
            errors.append(f"android_jni {j['entry']}: maps_to {j['maps_to']!r}")
        if j["exports"] and j["maps_to"] == "native-only":
            errors.append(f"android_jni {j['entry']}: calls exports but maps to native-only")

    # 5. The check itself catches a header change the inventory has not followed.
    probe = "msime_client_inventory_probe"
    added = compare(header_functions(header_text + f"\nchar *{probe}(const uint8_t *request, size_t length);\n"), doc)
    if not any(probe in a for a in added):
        errors.append("a declaration added to msime_client.h was not reported")
    some = sorted(declared - inline)[0]
    removed = compare(header_functions(re.sub(r"\b" + some + r"\s*\(", "msime_client_renamed_probe(", header_text)), doc)
    if not any(some in r for r in removed):
        errors.append("a declaration removed from msime_client.h was not reported")

    # 6. The file is what the generator produces from this tree.
    spec = importlib.util.spec_from_file_location("gen_host_api_inventory", GENERATOR)
    gen = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(gen)
    fresh, problems = gen.build()
    errors += [f"generator: {p}" for p in problems]
    if gen.render(fresh) != INVENTORY.read_text(encoding="utf-8"):
        errors.append("exports.json is stale; run scripts/gen-host-api-inventory.py")

    for e in errors:
        print(e, file=sys.stderr)
    if errors:
        return 1
    print(f"host-api inventory: {len(declared - inline)} header functions + {len(inline & declared)} inline helpers + {len(type_names)} type names, {len(exported)} Rust exports, {len(exports)} exports listed once each; {len(doc['android_jni'])} JNI entries mapped")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
