#!/usr/bin/env python3
"""Re-derive the persistence call sites that shared/contracts/persisted-state/inventory.json must cover.

The inventory itself is curated by hand (it records facts that grep cannot find: path templates, lock kinds, writers and readers). This script only finds the call sites a grep can find, writes them to call-sites.json next to the inventory, and re-anchors the file:line references in the inventory when unrelated edits move a call site to another line.

Modes:
  (default) or --write  scan, rewrite call-sites.json, re-anchor inventory call_sites whose line moved
  --check               scan and fail when call-sites.json or the inventory call_sites are out of date
  --list                print the fresh scan, one site per line, without writing anything
"""
from __future__ import annotations

import argparse
import fnmatch
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CONTRACT_DIR = ROOT / "shared/contracts/persisted-state"
INVENTORY = CONTRACT_DIR / "inventory.json"
CALL_SITES = CONTRACT_DIR / "call-sites.json"

# Rust crates and the Tauri app whose production code reads or writes user state.
RUST_ROOTS = [
    "crates/engine-runtime",
    "crates/client-base",
    "crates/client-core",
    "crates/client-services",
    "crates/client-providers",
    "crates/host-api",
    "crates/input-runtime",
    "crates/settings-host",
    "crates/host-macos",
    "crates/host-windows",
    "apps/desktop/src-tauri",
]

# Native hosts and the host code under shared/ (the Swift backend in shared/backend, the Apple session bridge in shared/apple, and the other shared host sources). Every directory is scanned; non-shipping code is excluded through the inventory's excluded_call_sites with a reason, so nothing disappears silently.
HOST_ROOTS = [
    "platforms/android",
    "platforms/common",
    "platforms/harmony",
    "platforms/ios",
    "platforms/linux",
    "platforms/macos",
    "platforms/windows",
    "shared",
]

RUST_PATTERNS = [
    ("file_lock::", re.compile(r"\bfile_lock::")),
    ("ScopedFileLock::", re.compile(r"\bScopedFileLock::(exclusive|try_exclusive|try_exclusive_with_grace|try_shared|from_locked)\b")),
    ("storage::write_private", re.compile(r"\bstorage::(write_private|replace_private|persist_replacing|PrivateStagedFile)")),
    ("write_private_file*", re.compile(r"(?<![:\w])(write_private_file\w*|replace_private_file\w*|persist_replacing)\s*\(")),
    ("PrivateStagedFile::new", re.compile(r"(?<![:\w])PrivateStagedFile::new\b")),
    ("to_vec_pretty", re.compile(r"\bto_(vec|string|writer)_pretty\b")),
    ("fs::write", re.compile(r"\bfs::write\b")),
]

HOST_PATTERNS = {
    ".py": [
        ("py:json.dump", re.compile(r"\bjson\.dump\(")),
        ("py:write_text", re.compile(r"\.write_(text|bytes)\(")),
        ("py:os.replace", re.compile(r"\bos\.(replace|rename)\(")),
        ("py:open-write", re.compile(r"\bopen\([^)]*[\"'][wax]b?\+?[\"']")),
        ("py:flock", re.compile(r"\bfcntl\.(flock|lockf)\(")),
    ],
    ".java": [
        ("java:writeAtomically", re.compile(r"\bwriteAtomically\(")),
        ("java:FileOutputStream", re.compile(r"\bnew FileOutputStream\(")),
        ("java:AtomicFile", re.compile(r"\bnew AtomicFile\(")),
        ("java:Files.write", re.compile(r"\bFiles\.(write|writeString|newOutputStream|newBufferedWriter)\(")),
        ("java:FileWriter", re.compile(r"\bnew FileWriter\(")),
        ("java:SharedPreferences", re.compile(r"\bgetSharedPreferences\(")),
        ("java:FileLock", re.compile(r"\.(tryLock|lock)\(\s*\)")),
    ],
    ".swift": [
        ("swift:write(to:)", re.compile(r"\.write\(to:")),
        ("swift:createFile", re.compile(r"\bcreateFile\(atPath")),
        ("swift:FileHandle-writing", re.compile(r"\bFileHandle\(forWriting")),
        ("swift:UserDefaults-suite", re.compile(r"\bUserDefaults\(suiteName")),
        ("swift:flock", re.compile(r"\bflock\(")),
    ],
    ".mm": [
        ("objc:writeToFile", re.compile(r"\bwriteTo(File|URL):")),
        ("objc:NSUserDefaults-suite", re.compile(r"\binitWithSuiteName:")),
        ("c:flock", re.compile(r"\bflock\(")),
        ("c:fopen", re.compile(r"\bfopen\(")),
        ("c:open-create", re.compile(r"\bopen\([^;]*O_(CREAT|WRONLY|RDWR)")),
        ("cpp:ofstream", re.compile(r"\bstd::ofstream\b")),
    ],
    ".cpp": [
        ("cpp:ofstream", re.compile(r"\bstd::ofstream\b")),
        ("c:fopen", re.compile(r"\b_?w?fopen(_s)?\(")),
        ("win:CreateFileW", re.compile(r"\bCreateFileW\(")),
        ("win:MoveFileExW", re.compile(r"\b(MoveFileExW|ReplaceFileW)\(")),
        ("win:LockFileEx", re.compile(r"\bLockFileEx\(")),
        ("c:flock", re.compile(r"\bflock\(")),
        ("c:open-create", re.compile(r"\bopen\([^;]*O_(CREAT|WRONLY|RDWR)")),
    ],
    ".ets": [
        ("ets:fs.write", re.compile(r"\b(fs|fileIo)\.(writeSync|write|renameSync|rename|copyFileSync|moveFileSync)\(")),
        ("ets:preferences", re.compile(r"\bpreferences\.getPreferences(Sync)?\(")),
    ],
}
HOST_PATTERNS[".m"] = HOST_PATTERNS[".mm"]
HOST_PATTERNS[".h"] = HOST_PATTERNS[".cpp"]
HOST_PATTERNS[".cc"] = HOST_PATTERNS[".cpp"]
HOST_PATTERNS[".c"] = HOST_PATTERNS[".cpp"]
HOST_PATTERNS[".ts"] = HOST_PATTERNS[".ets"]

SKIP_DIR_NAMES = {
    "target", "build", "node_modules", "third_party", ".cxx", ".gradle", "oh_modules", ".hvigor",
    "tests", "test", "Tests", "UITests", "KeyboardTests", "ServiceTests", "TransportTests", "KeyboardTestHost",
    "androidTest", "benches", "examples", "fixtures",
}
TEST_FILE_GLOBS = ["tests.rs", "*_tests.rs", "test_*.rs", "*_test.rs", "test_support.rs", "*Test.java", "*Tests.java", "*Tests.swift", "*Test.swift", "test_*.py", "*_test.py", "*_test.cpp", "*Tests.mm", "*.test.ts", "*.test.ets"]
# Lines that only name a helper and never call it: imports, module declarations and macro definitions.
DECLARATION = re.compile(r"^\s*(pub(\([^)]*\))?\s+)?(use|mod|macro_rules!)\b")
# A function signature names the helper it defines (`fn write_private_file(`); only the body after its first `{` can hold a call.
FN_SIGNATURE = re.compile(r"^\s*(pub(\([^)]*\))?\s+)?(unsafe\s+)?fn\b")


def rust_scan_text(code_part: str) -> str | None:
    """The part of a Rust line the patterns are matched against: None for a declaration or a signature with no body on this line, the text after the opening `{` for a single-line function, the line itself otherwise."""
    if DECLARATION.match(code_part):
        return None
    if FN_SIGNATURE.match(code_part):
        brace = code_part.find("{")
        return code_part[brace + 1:] if brace >= 0 else None
    return code_part


def rust_pattern(code_part: str) -> str | None:
    """The name of the first persistence pattern a Rust line matches, or None."""
    text = rust_scan_text(code_part)
    if text is None:
        return None
    for name, pattern in RUST_PATTERNS:
        if pattern.search(text):
            return name
    return None


def rel(path: Path) -> str:
    return path.relative_to(ROOT).as_posix()


def is_test_file(path: Path) -> bool:
    return any(fnmatch.fnmatch(path.name, glob) for glob in TEST_FILE_GLOBS)


def host_kind(path: Path) -> str | None:
    """The pattern set for a host source: its suffix, or `.py` for an extensionless script with a python shebang (the Linux provider services and setup are installed without a suffix)."""
    if path.suffix in HOST_PATTERNS:
        return path.suffix
    if path.suffix:
        return None
    try:
        with path.open("rb") as handle:
            first = handle.readline(200)
    except OSError:
        return None
    return ".py" if first.startswith(b"#!") and b"python" in first else None


def walk(root: Path, suffixes: set[str] | None):
    if not root.exists():
        return
    stack = [root]
    while stack:
        current = stack.pop()
        for child in sorted(current.iterdir()):
            if child.is_symlink():
                continue
            if child.is_dir():
                if child.name in SKIP_DIR_NAMES or child.name.startswith("."):
                    continue
                stack.append(child)
            elif not is_test_file(child) and (child.suffix in suffixes if suffixes is not None else host_kind(child) is not None):
                yield child


class RustLexer:
    """Strips string, char and comment contents so braces can be counted. State carries across lines for block comments and multi-line strings."""

    def __init__(self) -> None:
        self.block_depth = 0
        self.in_string = False
        self.raw_hashes: int | None = None

    def code(self, line: str) -> str:
        out = []
        i = 0
        n = len(line)
        while i < n:
            c = line[i]
            if self.block_depth:
                if line.startswith("*/", i):
                    self.block_depth -= 1
                    i += 2
                elif line.startswith("/*", i):
                    self.block_depth += 1
                    i += 2
                else:
                    i += 1
                continue
            if self.raw_hashes is not None:
                end = '"' + "#" * self.raw_hashes
                if line.startswith(end, i):
                    self.raw_hashes = None
                    out.append('"')
                    i += len(end)
                else:
                    i += 1
                continue
            if self.in_string:
                if c == "\\":
                    i += 2
                elif c == '"':
                    self.in_string = False
                    out.append('"')
                    i += 1
                else:
                    i += 1
                continue
            if line.startswith("//", i):
                break
            if line.startswith("/*", i):
                self.block_depth = 1
                i += 2
                continue
            raw = re.match(r'b?r(#*)"', line[i:])
            if raw and (i == 0 or not (line[i - 1].isalnum() or line[i - 1] == "_")):
                self.raw_hashes = len(raw.group(1))
                out.append('"')
                i += raw.end()
                continue
            if c == '"':
                self.in_string = True
                out.append('"')
                i += 1
                continue
            if c == "'":
                char = re.match(r"'(\\.[^']*|[^\\'])'", line[i:])
                if char:
                    out.append("' '")
                    i += char.end()
                    continue
            out.append(c)
            i += 1
        return "".join(out)


def top_level_arguments(text: str) -> list[str]:
    """Splits `a, all(b, c), d` at depth-0 commas."""
    parts, depth, current = [], 0, []
    for char in text:
        if char == "(":
            depth += 1
        elif char == ")":
            depth -= 1
        if char == "," and depth == 0:
            parts.append("".join(current).strip())
            current = []
        else:
            current.append(char)
    if "".join(current).strip():
        parts.append("".join(current).strip())
    return parts


def is_test_only_cfg(attribute: str) -> bool:
    """True for `#[cfg(test)]` and `#[cfg(all(test, ...))]`: items that exist only in test builds. `any(test, ...)` is not test-only."""
    compact = " ".join(attribute.split())
    match = re.fullmatch(r"#\[cfg\((.*)\)\]", compact)
    if not match:
        return False
    predicate = match.group(1).strip()
    if predicate == "test":
        return True
    conjunction = re.fullmatch(r"all\((.*)\)", predicate)
    return bool(conjunction) and "test" in top_level_arguments(conjunction.group(1))
INNER_CFG_TEST = re.compile(r"^\s*#!\[cfg\(test\)\]")
TEST_MOD_DECL = re.compile(r"^\s*(pub(\([^)]*\))?\s+)?mod\s+(\w+)\s*;")
PATH_ATTR = re.compile(r'^\s*#\[path\s*=\s*"([^"]+)"\]')


def rust_production_lines(path: Path, lines: list[str], skipped_modules: set[Path]) -> list[int]:
    """Returns the 1-based line numbers that are not inside a #[cfg(test)] item, and records test-only child modules declared with `mod name;`."""
    if any(INNER_CFG_TEST.match(line) for line in lines[:40]):
        return []
    lexer = RustLexer()
    keep: list[int] = []
    pending_test = False
    pending_path: str | None = None
    skip_depth: int | None = None
    attribute: list[str] | None = None
    depth = 0
    for index, line in enumerate(lines, start=1):
        code = lexer.code(line)
        stripped = code.strip()
        if attribute is not None:
            # Inside a multi-line `#[cfg(...)]`: collect until its brackets balance.
            attribute.append(stripped)
            text = " ".join(attribute)
            if text.count("[") <= text.count("]"):
                attribute = None
                if is_test_only_cfg(text):
                    pending_test = True
            continue
        opens = code.count("{")
        closes = code.count("}")
        if skip_depth is not None:
            depth += opens - closes
            if depth <= skip_depth:
                skip_depth = None
            continue
        if pending_test:
            if stripped.startswith("#[") or not stripped:
                path_attr = PATH_ATTR.match(line)
                if path_attr:
                    pending_path = path_attr.group(1)
                continue
            pending_test = False
            module = TEST_MOD_DECL.match(code)
            if module and opens == 0:
                base = path.parent if path.name in ("mod.rs", "lib.rs", "main.rs") else path.parent / path.stem
                if pending_path:
                    skipped_modules.add((path.parent / pending_path).resolve())
                else:
                    skipped_modules.add((base / f"{module.group(3)}.rs").resolve())
                    skipped_modules.add((base / module.group(3)).resolve())
                pending_path = None
                continue
            pending_path = None
            if opens == 0 and stripped.endswith(";"):
                continue
            if opens == 0:
                # Attribute on an item whose body starts on a later line (for example a multi-line fn signature).
                skip_depth = depth
                continue
            skip_depth = depth
            depth += opens - closes
            if depth <= skip_depth:
                skip_depth = None
            continue
        if skip_depth is None and not pending_test and stripped.startswith("#[cfg("):
            if stripped.count("[") > stripped.count("]"):
                attribute = [stripped]
                continue
            if is_test_only_cfg(stripped):
                pending_test = True
                continue
        depth += opens - closes
        keep.append(index)
    return keep


def scan() -> list[dict]:
    sites: list[dict] = []
    skipped_modules: set[Path] = set()
    rust_files: list[Path] = []
    for root in RUST_ROOTS:
        rust_files.extend(walk(ROOT / root, {".rs"}))
    # Two passes so test-only modules declared in a parent file are skipped wherever they sit in walk order.
    parsed = {}
    for path in rust_files:
        lines = path.read_text(encoding="utf-8").splitlines()
        parsed[path] = (lines, rust_production_lines(path, lines, skipped_modules))

    def under_skipped(path: Path) -> bool:
        resolved = path.resolve()
        return any(resolved == module or module in resolved.parents for module in skipped_modules)

    for path in rust_files:
        if under_skipped(path):
            continue
        lines, keep = parsed[path]
        for number in keep:
            line = lines[number - 1]
            name = rust_pattern(line.split("//", 1)[0])
            if name is not None:
                sites.append({"site": f"{rel(path)}:{number}", "lang": "rust", "pattern": name, "text": line.strip()})
    for root in HOST_ROOTS:
        for path in walk(ROOT / root, None):
            kind = host_kind(path)
            patterns = HOST_PATTERNS[kind]
            try:
                lines = path.read_text(encoding="utf-8").splitlines()
            except UnicodeDecodeError:
                lines = path.read_text(encoding="latin-1").splitlines()
            for number, line in enumerate(lines, start=1):
                stripped = line.strip()
                if stripped.startswith(("//", "#", "*", "/*")):
                    continue
                for name, pattern in patterns:
                    if pattern.search(line):
                        sites.append({"site": f"{rel(path)}:{number}", "lang": kind.lstrip("."), "pattern": name, "text": stripped})
                        break
    sites.sort(key=lambda site: (site["site"].rsplit(":", 1)[0], int(site["site"].rsplit(":", 1)[1])))
    return sites


def render(sites: list[dict]) -> str:
    document = {
        "comment": "Generated by scripts/gen-persisted-state-inventory.py. Do not edit; every site must be covered by an inventory entry or an excluded_call_sites rule (scripts/test-persisted-state-inventory.py).",
        "rust_roots": RUST_ROOTS,
        "host_roots": HOST_ROOTS,
        "rust_patterns": [name for name, _ in RUST_PATTERNS],
        "host_patterns": sorted({name for patterns in HOST_PATTERNS.values() for name, _ in patterns}),
        "sites": sites,
    }
    return json.dumps(document, ensure_ascii=False, indent=2) + "\n"


def inventory_site_refs(inventory: dict):
    """Yields (container, index) for every call_sites reference of the entries and of excluded_call_sites, so they can be re-anchored in place."""
    for group in inventory.get("entries", []) + inventory.get("excluded_call_sites", []):
        refs = group.get("call_sites", [])
        for index in range(len(refs)):
            yield refs, index


def reanchor(inventory: dict, old_sites: list[dict], new_sites: list[dict]) -> list[str]:
    """Moves inventory call_sites whose line moved to the line that now holds the same text. Returns the references it could not place."""
    old_text = {site["site"]: site["text"] for site in old_sites}
    new_by_file: dict[str, list[dict]] = {}
    for site in new_sites:
        new_by_file.setdefault(site["site"].rsplit(":", 1)[0], []).append(site)
    present = {site["site"] for site in new_sites}
    unplaced = []
    for refs, index in inventory_site_refs(inventory):
        ref = refs[index]
        if ref in present:
            continue
        text = old_text.get(ref)
        file_name, line = ref.rsplit(":", 1)
        candidates = [site for site in new_by_file.get(file_name, []) if text is not None and site["text"] == text]
        taken = set(refs)
        candidates = [site for site in candidates if site["site"] not in taken]
        if candidates:
            best = min(candidates, key=lambda site: abs(int(site["site"].rsplit(":", 1)[1]) - int(line)))
            refs[index] = best["site"]
        else:
            unplaced.append(ref)
    return unplaced


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--list", action="store_true")
    args = parser.parse_args()

    sites = scan()
    if args.list:
        for site in sites:
            print(f"{site['site']}\t{site['pattern']}\t{site['text']}")
        return 0

    rendered = render(sites)
    inventory_text = INVENTORY.read_text(encoding="utf-8") if INVENTORY.exists() else None
    inventory = json.loads(inventory_text) if inventory_text else None
    old_sites = json.loads(CALL_SITES.read_text(encoding="utf-8"))["sites"] if CALL_SITES.exists() else []

    if args.check:
        errors = []
        if not CALL_SITES.exists() or CALL_SITES.read_text(encoding="utf-8") != rendered:
            old_set = {site["site"]: site["text"] for site in old_sites}
            new_set = {site["site"]: site["text"] for site in sites}
            added = sorted(set(new_set) - set(old_set))
            removed = sorted(set(old_set) - set(new_set))
            changed = sorted(key for key in set(new_set) & set(old_set) if new_set[key] != old_set[key])
            errors.append(f"{rel(CALL_SITES)} is stale: {len(added)} added, {len(removed)} removed, {len(changed)} changed; run scripts/gen-persisted-state-inventory.py --write")
            for key in added[:20]:
                errors.append(f"  + {key}  {new_set[key]}")
            for key in removed[:20]:
                errors.append(f"  - {key}  {old_set[key]}")
            for key in changed[:20]:
                errors.append(f"  ~ {key}  {new_set[key]}")
        if inventory is None:
            errors.append(f"{rel(INVENTORY)} is missing")
        else:
            present = {site["site"] for site in sites}
            stale = [refs[index] for refs, index in inventory_site_refs(inventory) if refs[index] not in present]
            if stale:
                errors.append(f"{rel(INVENTORY)} cites {len(stale)} call sites that are no longer found; run --write to re-anchor moved lines, then fix the rest by hand")
                errors.extend(f"  ! {ref}" for ref in stale[:40])
        if errors:
            print("\n".join(errors), file=sys.stderr)
            return 1
        print(f"persisted-state call sites up to date: {len(sites)} sites")
        return 0

    if inventory is not None:
        unplaced = reanchor(inventory, old_sites, sites)
        updated = json.dumps(inventory, ensure_ascii=False, indent=2) + "\n"
        if updated != inventory_text:
            INVENTORY.write_text(updated, encoding="utf-8")
        for ref in unplaced:
            print(f"inventory call site no longer found: {ref}", file=sys.stderr)
    CONTRACT_DIR.mkdir(parents=True, exist_ok=True)
    CALL_SITES.write_text(rendered, encoding="utf-8")
    print(f"wrote {rel(CALL_SITES)}: {len(sites)} sites")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
