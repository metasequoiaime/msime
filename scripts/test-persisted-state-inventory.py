#!/usr/bin/env python3
"""Checks shared/contracts/persisted-state/inventory.json against the code.

- Every persistence call site scripts/gen-persisted-state-inventory.py finds now is covered by exactly one entry's call_sites or by excluded_call_sites, and nothing the inventory cites as a call site has disappeared.
- Every entry records paths, format, encoder, size bounds, lock kind, atomic write, writers and readers (crate and processes), byte sensitivity with a reason, and legacy formats, each with path:line evidence where the field requires it.
- Every evidence reference names an existing file and lines inside it.
- Every process named is in the processes table, and writer_without_go_after_migration matches the writers: an entry is flagged exactly when a writer runs in a process with no Go and no core IPC after the migration (iOS keyboard extension, Windows TIP, HarmonyOS, the Linux clipboard tool).
- No paths template, writer or reader, or entry note records an open question ("not traced", "not checked", "not enumerated") instead of a fact.
- Every build line (CMake, shell, Nix, PowerShell, vcxproj, build.rs) or #include line that names a source in shared_host_sources is cited there, and every writer or reader whose evidence cites such a source lists every process that source runs in, so a source shared by several binaries cannot be credited to only some of them.
- The files the work package requires are present.
"""
from __future__ import annotations

import importlib.util
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
INVENTORY = ROOT / "shared/contracts/persisted-state/inventory.json"
GENERATOR = ROOT / "scripts/gen-persisted-state-inventory.py"

REQUIRED_ENTRIES = {
    "preferences": "preferences.json and its lock",
    "runtime-options-linux": "runtime-options.json on Linux",
    "runtime-options-windows": "runtime-options.json on Windows",
    "typing-statistics": "typing statistics",
    "telemetry": "telemetry queue",
    "telemetry-crash-records": "crash records",
    "clipboard-history-desktop": "desktop clipboard history",
    "clipboard-history-mobile": "mobile clipboard history",
    "vocabulary-wordbooks": "personal wordbook",
    "vocabulary-progress": "vocabulary review",
    "custom-keyboard-skin-library": "skin library",
    "candidate-skins": "installed skins",
    "android-community-skin-cache": "community cache",
    "community-resource-library": "community library",
    "plugin-packs": "plugin install directories",
    "account-session": "account session",
    "account-anonymous-account": "anonymous account identity",
    "cloud-clipboard-keystore": "credentials (clipboard keystore)",
    "linux-provider-credentials-ai": "credentials files",
    "notices-cache": "notices cache",
    "update-check-state": "update-check state",
    "resource-packs": "resource-pack state",
    "dictionary-updates-state": "dictionary update state",
    "dictionary-quiesce-lease": "dictionary quiesce lock",
    "dictionary-access-lock": "dictionary access lock",
    "dictionary-webdav-state": "WebDAV sync state",
    "cloud-clipboard-webdav-state": "clipboard WebDAV state",
    "dictionary-snapshot-queue": "snapshot queue (Android MSQ1)",
}
FORMATS = {"json", "jsonl", "binary", "dir", "text", "xml", "plist", "preferences"}
KINDS = {"file", "directory"}
# Wording that records an open question instead of a fact; encoder.kind, size_bounds, paths, writers, readers and entry notes must not use it.
UNTRACED = re.compile(r"\bnot (traced|checked|enumerated)\b", re.IGNORECASE)
REFERENCE = re.compile(r"^(?P<path>[^\s:][^:]*):(?P<start>\d+)(?:-(?P<end>\d+))?$")
# Where shared_host_sources looks for the build lines and #include lines that name a shared source.
SHARED_SOURCE_ROOTS = ["platforms", "shared", "crates", "apps"]
BUILD_FILE_NAMES = {"CMakeLists.txt", "build.rs"}
BUILD_FILE_SUFFIXES = {".cmake", ".sh", ".nix", ".ps1", ".vcxproj", ".yml", ".gradle", ".json5"}
INCLUDE_FILE_SUFFIXES = {".c", ".cc", ".cpp", ".h", ".hpp", ".m", ".mm"}
INCLUDE = re.compile(r'^\s*#\s*(?:include|import)\s+"([^"]+)"')


def load_generator():
    # Loading the generator by path would otherwise leave a .pyc of it under scripts/__pycache__.
    sys.dont_write_bytecode = True
    spec = importlib.util.spec_from_file_location("gen_persisted_state_inventory", GENERATOR)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def shared_source_candidates(generator) -> tuple[list[Path], list[Path]]:
    """The build files and the C-family host sources under SHARED_SOURCE_ROOTS, skipping the directories and test files the call-site scan skips."""
    build, include = [], []
    for name in SHARED_SOURCE_ROOTS:
        stack = [ROOT / name]
        while stack:
            current = stack.pop()
            for child in sorted(current.iterdir()):
                if child.is_symlink():
                    continue
                if child.is_dir():
                    if child.name not in generator.SKIP_DIR_NAMES and not child.name.startswith("."):
                        stack.append(child)
                elif generator.is_test_file(child):
                    continue
                elif child.name in BUILD_FILE_NAMES or child.suffix in BUILD_FILE_SUFFIXES:
                    build.append(child)
                elif child.suffix in INCLUDE_FILE_SUFFIXES:
                    include.append(child)
    return build, include


def read_lines(path: Path) -> list[str]:
    try:
        return path.read_text(encoding="utf-8").splitlines()
    except UnicodeDecodeError:
        return path.read_text(encoding="latin-1").splitlines()


def build_lines_naming(source: str, files: list[Path]) -> list[str]:
    """`file:line` of every non-comment build line that names `source` by its last two path components (`common/Telemetry.cpp`, with either slash)."""
    parent, name = Path(source).parent.name, Path(source).name
    pattern = re.compile(r"(?<![\w-])" + re.escape(parent) + r"[/\\]" + re.escape(name) + r"(?![\w.])")
    found = []
    for path in files:
        for number, line in enumerate(read_lines(path), start=1):
            if line.strip().startswith(("#", "//", "<!--")):
                continue
            if pattern.search(line):
                found.append(f"{path.relative_to(ROOT).as_posix()}:{number}")
    return found


def include_lines_naming(source: str, files: list[Path]) -> list[str]:
    """`file:line` of every `#include "..."` that resolves to `source` relative to the includer, or that names its file name bare (found through an include directory)."""
    target = (ROOT / source).resolve()
    name = Path(source).name
    found = []
    for path in files:
        if path.resolve() == target:
            continue
        for number, line in enumerate(read_lines(path), start=1):
            match = INCLUDE.match(line)
            if not match or Path(match.group(1)).name != name:
                continue
            resolved = (path.parent / match.group(1)).resolve()
            if resolved == target or (not resolved.exists() and "/" not in match.group(1)):
                found.append(f"{path.relative_to(ROOT).as_posix()}:{number}")
    return found


def cited(site: str, refs: list[str]) -> bool:
    file_name, line = site.rsplit(":", 1)
    for ref in refs:
        match = REFERENCE.match(ref)
        if match and match["path"] == file_name and int(match["start"]) <= int(line) <= int(match["end"] or match["start"]):
            return True
    return False


class Checker:
    def __init__(self) -> None:
        self.errors: list[str] = []
        self.line_counts: dict[str, int | None] = {}

    def fail(self, message: str) -> None:
        self.errors.append(message)

    def lines_in(self, path: str) -> int | None:
        if path not in self.line_counts:
            file = ROOT / path
            if not file.is_file():
                self.line_counts[path] = None
            else:
                with file.open("rb") as handle:
                    self.line_counts[path] = sum(1 for _ in handle)
        return self.line_counts[path]

    def reference(self, where: str, value: object) -> None:
        if not isinstance(value, str):
            self.fail(f"{where}: evidence {value!r} is not a string")
            return
        match = REFERENCE.match(value)
        if not match:
            self.fail(f"{where}: evidence {value!r} is not path:line or path:start-end")
            return
        count = self.lines_in(match["path"])
        if count is None:
            self.fail(f"{where}: evidence {value!r} names a missing file")
            return
        start = int(match["start"])
        end = int(match["end"] or start)
        if start < 1 or end < start or end > count:
            self.fail(f"{where}: evidence {value!r} is outside the file's {count} lines")

    def evidence(self, where: str, block: object, required: bool) -> None:
        if not isinstance(block, dict):
            self.fail(f"{where}: not an object")
            return
        refs = block.get("evidence", [])
        if not isinstance(refs, list):
            self.fail(f"{where}.evidence: not a list")
            return
        if required and not refs:
            self.fail(f"{where}: needs path:line evidence")
        for ref in refs:
            self.reference(where, ref)


def main() -> int:
    checker = Checker()
    fail = checker.fail
    inventory = json.loads(INVENTORY.read_text(encoding="utf-8"))
    processes = inventory.get("processes", {})
    entries = inventory.get("entries", [])
    exclusions = inventory.get("excluded_call_sites", [])

    for name, process in processes.items():
        if process.get("go_after_migration") not in inventory.get("go_after_migration", {}):
            fail(f"process {name}: unknown go_after_migration {process.get('go_after_migration')!r}")
        checker.evidence(f"process {name}", process, required=True)
    for name, root in inventory.get("state_roots", {}).items():
        checker.evidence(f"state_roots.{name}", root, required=True)
    lock_kinds = inventory.get("lock_kinds", {})
    for name, kind in lock_kinds.items():
        checker.evidence(f"lock_kinds.{name}", kind, required=False)

    no_go = {name for name, process in processes.items() if process.get("go_after_migration") == "none"}
    ids = set()
    for entry in entries:
        entry_id = entry.get("id")
        where = f"entry {entry_id}"
        if not entry_id or entry_id in ids:
            fail(f"{where}: missing or duplicate id")
        ids.add(entry_id)
        for field in ("title", "kind", "paths", "format", "encoder", "size_bounds", "lock", "atomic_write", "writers", "readers", "byte_sensitive", "legacy_formats", "writer_without_go_after_migration", "call_sites"):
            if field not in entry:
                fail(f"{where}: missing {field}")
        if entry.get("kind") not in KINDS:
            fail(f"{where}: kind {entry.get('kind')!r}")
        if entry.get("format") not in FORMATS:
            fail(f"{where}: format {entry.get('format')!r}")
        paths = entry.get("paths")
        if not isinstance(paths, dict) or not paths or not all(isinstance(value, str) and value for value in paths.values()):
            fail(f"{where}: paths must map platforms to non-empty templates")
        for platform, template in (paths.items() if isinstance(paths, dict) else []):
            if isinstance(template, str) and UNTRACED.search(template):
                fail(f"{where}: paths.{platform} {template!r} must give the path template, not say it was not traced")
        if UNTRACED.search(entry.get("note") or ""):
            fail(f"{where}: note {entry['note']!r} must record what the code does, not say it was not traced")
        encoder = entry.get("encoder", {})
        if not encoder.get("kind"):
            fail(f"{where}: encoder.kind")
        elif UNTRACED.search(encoder["kind"]):
            fail(f"{where}: encoder.kind {encoder['kind']!r} must name the encoding call, not say it was not traced")
        checker.evidence(f"{where}.encoder", encoder, required=True)
        size = entry.get("size_bounds", {})
        limit = size.get("max_read_bytes")
        if "max_read_bytes" not in size or (limit is None and not size.get("note")):
            fail(f"{where}: size_bounds needs max_read_bytes or a note saying why there is none")
        if limit is not None and (not isinstance(limit, int) or isinstance(limit, bool) or limit <= 0):
            fail(f"{where}: size_bounds.max_read_bytes {limit!r} is not a positive byte count")
        if UNTRACED.search(size.get("note", "")):
            fail(f"{where}: size_bounds.note {size['note']!r} must give the limit or show there is none, not say it was not checked")
        # A limit cites the constant or check; no limit cites the unbounded read (or the write-only code). Only framework-managed stores have no code of their own to cite.
        checker.evidence(f"{where}.size_bounds", size, required=not size.get("note", "").startswith("Framework-managed"))
        lock = entry.get("lock", {})
        lock_kind = lock.get("kind", "")
        if not lock_kind or not all(part.strip() in lock_kinds for part in lock_kind.split("/")):
            fail(f"{where}: lock.kind {lock_kind!r} is not in lock_kinds")
        checker.evidence(f"{where}.lock", lock, required=lock_kind != "none")
        atomic = entry.get("atomic_write", {})
        if not atomic.get("helper"):
            fail(f"{where}: atomic_write.helper")
        if UNTRACED.search(atomic.get("helper", "")):
            fail(f"{where}: atomic_write.helper {atomic['helper']!r} must name how the file is published, not say it was not traced")
        checker.evidence(f"{where}.atomic_write", atomic, required=not atomic.get("helper", "").startswith(("none", "framework")))
        for role in ("writers", "readers"):
            parties = entry.get(role)
            if not isinstance(parties, list) or not parties:
                fail(f"{where}: {role} must be a non-empty list")
                continue
            if not any(party.get("evidence") for party in parties):
                fail(f"{where}: {role} need path:line evidence")
            for index, party in enumerate(parties):
                if not party.get("crate"):
                    fail(f"{where}.{role}[{index}]: crate (code that reads or writes)")
                for field in ("crate", "note"):
                    if UNTRACED.search(party.get(field) or ""):
                        fail(f"{where}.{role}[{index}].{field} {party[field]!r} must name the processes and call sites, not say they were not traced")
                for process in party.get("processes", []):
                    if process not in processes:
                        fail(f"{where}.{role}[{index}]: unknown process {process!r}")
                checker.evidence(f"{where}.{role}[{index}]", party, required=False)
        sensitive = entry.get("byte_sensitive", {})
        if not isinstance(sensitive.get("value"), bool) or not sensitive.get("reason"):
            fail(f"{where}: byte_sensitive needs a boolean value and a reason")
        checker.evidence(f"{where}.byte_sensitive", sensitive, required=True)
        for index, legacy in enumerate(entry.get("legacy_formats", [])):
            if not legacy.get("description"):
                fail(f"{where}.legacy_formats[{index}]: description")
            checker.evidence(f"{where}.legacy_formats[{index}]", legacy, required=True)
        expected = []
        for party in entry.get("writers", []):
            for process in party.get("processes", []):
                if process in no_go and process not in expected:
                    expected.append(process)
        flag = entry.get("writer_without_go_after_migration", {})
        if flag.get("flagged") != bool(expected) or sorted(flag.get("processes", [])) != sorted(expected):
            fail(f"{where}: writer_without_go_after_migration should be flagged={bool(expected)} processes={expected}")
        if expected and not flag.get("reason"):
            fail(f"{where}: a flagged entry needs a reason")

    for entry_id, what in REQUIRED_ENTRIES.items():
        if entry_id not in ids:
            fail(f"required entry {entry_id} ({what}) is missing")

    for index, exclusion in enumerate(exclusions):
        if not exclusion.get("category") or not exclusion.get("reason") or not exclusion.get("call_sites"):
            fail(f"excluded_call_sites[{index}]: needs category, reason and call_sites")

    generator = load_generator()
    # A source compiled into, or included by, several binaries: the table must cite every build or #include line that names it, and every party citing it must list every process it runs in.
    build_files, include_files = shared_source_candidates(generator)
    shared = inventory.get("shared_host_sources", {}).get("sources", [])
    if not shared:
        fail("shared_host_sources.sources is missing or empty")
    runs_in_by_path: dict[str, set[str]] = {}
    for index, source in enumerate(shared):
        path = source.get("path", "")
        where = f"shared_host_sources[{index}] {path}"
        if not (ROOT / path).is_file():
            fail(f"{where}: path is not a file")
            continue
        if path in runs_in_by_path:
            fail(f"{where}: listed twice")
        runs_in = source.get("runs_in", [])
        if not runs_in or not source.get("description"):
            fail(f"{where}: needs a description and runs_in")
        refs: list[str] = []
        names: set[str] = set()
        for position, run in enumerate(runs_in):
            if not run.get("processes"):
                fail(f"{where}.runs_in[{position}]: processes")
            for process in run.get("processes", []):
                if process not in processes:
                    fail(f"{where}.runs_in[{position}]: unknown process {process!r}")
                names.add(process)
            checker.evidence(f"{where}.runs_in[{position}]", run, required=True)
            refs.extend(ref for ref in run.get("evidence", []) if isinstance(ref, str))
        for position, other in enumerate(source.get("other_references", [])):
            if not other.get("reason"):
                fail(f"{where}.other_references[{position}]: reason")
            checker.evidence(f"{where}.other_references[{position}]", other, required=True)
            refs.extend(ref for ref in other.get("evidence", []) if isinstance(ref, str))
        runs_in_by_path[path] = names
        scan = source.get("scan")
        if scan == "build":
            found = build_lines_naming(path, build_files)
        elif scan == "include":
            found = include_lines_naming(path, include_files)
        else:
            fail(f"{where}: scan {scan!r} is not build or include")
            continue
        if not found:
            fail(f"{where}: no {scan} line names it any more")
        for site in found:
            if not cited(site, refs):
                fail(f"{where}: {site} names it but is not cited under runs_in or other_references")
    for entry in entries:
        for role in ("writers", "readers"):
            for index, party in enumerate(entry.get(role, [])):
                cited_files = {ref.rsplit(":", 1)[0] for ref in party.get("evidence", []) if isinstance(ref, str)}
                for path, names in runs_in_by_path.items():
                    missing = sorted(names - set(party.get("processes", [])))
                    if path in cited_files and missing:
                        fail(f"entry {entry.get('id')}.{role}[{index}]: cites {path}, which runs in {missing} too; list them (shared_host_sources)")

    # The Rust line filter must still see a call inside a single-line function body, and must not report the signature or import that only names a helper.
    for line, expected in (
        ('pub fn probe() { let _ = std::fs::write("probe.json", b"{}"); }', "fs::write"),
        ('fn save(path: &Path) -> io::Result<()> { storage::write_private_file(path, b"") }', "storage::write_private"),
        ("pub(crate) fn write_private_file(path: &Path, bytes: &[u8]) -> io::Result<()> {", None),
        ("pub(crate) unsafe fn persist_replacing(", None),
        ("use std::fs::write;", None),
        ("    let _ = std::fs::write(path, bytes);", "fs::write"),
    ):
        actual = generator.rust_pattern(line)
        if actual != expected:
            fail(f"scanner: {line!r} matched {actual!r}, expected {expected!r}")
    found = generator.scan()
    found_sites = {site["site"] for site in found}
    covered: dict[str, list[str]] = {}
    for entry in entries:
        for site in entry.get("call_sites", []):
            covered.setdefault(site, []).append(f"entry {entry.get('id')}")
    for exclusion in exclusions:
        for site in exclusion.get("call_sites", []):
            covered.setdefault(site, []).append(f"excluded ({exclusion.get('category')})")
    text_of = {site["site"]: site["text"] for site in found}
    for site in sorted(found_sites - set(covered)):
        fail(f"call site not covered by any entry: {site}  {text_of[site]}")
    for site in sorted(set(covered) - found_sites):
        fail(f"inventory cites a call site the scan no longer finds: {site} ({', '.join(covered[site])}); run scripts/gen-persisted-state-inventory.py --write to re-anchor moved lines")
    for site, owners in sorted(covered.items()):
        if len(owners) > 1:
            fail(f"call site covered more than once: {site} ({', '.join(owners)})")

    if checker.errors:
        print("\n".join(checker.errors), file=sys.stderr)
        print(f"{len(checker.errors)} problems", file=sys.stderr)
        return 1
    flagged = sum(1 for entry in entries if entry["writer_without_go_after_migration"]["flagged"])
    print(f"persisted-state inventory ok: {len(entries)} entries ({flagged} flagged), {len(found_sites)} call sites covered, {sum(len(x['call_sites']) for x in exclusions)} excluded")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
