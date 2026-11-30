#!/usr/bin/env python3
"""Record and compare what each platform package exposes, so P1 can show the products it ships did not change.

P1's exit condition 「各平台出包不变」 (design 2026-11-15-nsgo-go-core.md, section 8) is checked by building every product at the P1 base and again at the exit, writing a manifest for each with `--make`, and comparing the two with `--compare`. The baselines and the exact build commands are in docs/measurements/2026-11-go-core-p1/packages-baseline/.

A manifest names one product (one build command's output) and lists its files. For every binary file it records:

- format: elf, macho, pe, archive (a static library), zip (an APK, AAB or other zip) or data;
- exports: the defined global msime_client_*, msime_settings_host_* and msime_engine_* symbols (the Mach-O leading underscore removed, ELF symbol versions removed); for a PE file the export table, for an ELF file the dynamic symbol table, for Mach-O and static libraries the external defined symbols;
- needed: DT_NEEDED for ELF, LC_LOAD_DYLIB and its weak, re-export and lazy forms for Mach-O, the import and delay-import DLL names for PE;
- install_name: the ELF SONAME or the Mach-O LC_ID_DYLIB file name (the file name only: the recorded path is where the build ran);
- entries: for a zip, every entry name;
- size, which is only reported.

`--compare BASE CANDIDATE` fails (exit 1) when the products differ, when the file lists differ, when a file's format, needed list, install name or zip entry list differs, when msime_client_* or msime_settings_host_* exports differ in either direction, or when an msime_engine_* export of BASE is missing from CANDIDATE. msime_engine_* exports may be added (P1 dual-exports the engine ABI from host-api, design 2.4); additions and size changes are printed and do not fail. The `recorded` block (commit, command, machine, tool versions, source paths) is never compared.

The binary tools are LLVM's: llvm-nm, llvm-objdump, llvm-readelf and llvm-readobj, found through MSIME_LLVM_BIN, PATH, Homebrew's llvm, the Android NDK's toolchain or C:/Program Files/LLVM/bin. They read every format here on any host, so the same command makes a manifest on macOS, on Linux and on the user's Windows machine (where Windows MSVC products have to be built).

Usage:
  check-platform-packages-unchanged.py --make PRODUCT --out FILE [--command TEXT] [--commit SHA] [--machine TEXT] PATH...
  check-platform-packages-unchanged.py --compare BASE CANDIDATE
  check-platform-packages-unchanged.py --self-test

Each PATH is a file (recorded under its file name) or a directory (every regular file below it, recorded under its path relative to that directory). Exit 0 on success, 1 when a comparison fails, 2 on a usage, input or tool error.
"""
from __future__ import annotations

import argparse
import json
import os
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

SCHEMA = "msime-platform-package-manifest/v1"
GROUPS = ("msime_client", "msime_settings_host", "msime_engine")
EQUAL_GROUPS = ("msime_client", "msime_settings_host")
SYMBOL = re.compile(r"^(msime_(?:client|settings_host|engine)_[A-Za-z0-9_]*)$")
TOOL_SECONDS = 900
MACHO_MAGICS = {b"\xfe\xed\xfa\xce", b"\xfe\xed\xfa\xcf", b"\xce\xfa\xed\xfe", b"\xcf\xfa\xed\xfe", b"\xca\xfe\xba\xbe", b"\xca\xfe\xba\xbf"}
DYLIB_LOAD_COMMANDS = {"LC_LOAD_DYLIB", "LC_LOAD_WEAK_DYLIB", "LC_REEXPORT_DYLIB", "LC_LAZY_LOAD_DYLIB", "LC_LOAD_UPWARD_DYLIB"}


class ManifestError(Exception):
    pass


# ---- tools ----

def tool_dirs() -> list[Path]:
    dirs: list[Path] = []
    if os.environ.get("MSIME_LLVM_BIN"):
        dirs.append(Path(os.environ["MSIME_LLVM_BIN"]))
    dirs += [Path("/opt/homebrew/opt/llvm/bin"), Path("/usr/local/opt/llvm/bin"), Path("C:/Program Files/LLVM/bin")]
    ndk_roots = [os.environ.get(name) for name in ("MSIME_ANDROID_NDK", "ANDROID_NDK_HOME", "ANDROID_NDK_ROOT")]
    sdk = os.environ.get("ANDROID_SDK_ROOT") or os.environ.get("ANDROID_HOME") or str(Path.home() / "Library/Android/sdk")
    ndk_roots += [str(path) for path in sorted(Path(sdk, "ndk").glob("*"), reverse=True)] if Path(sdk, "ndk").is_dir() else []
    for root in filter(None, ndk_roots):
        dirs += sorted(Path(root, "toolchains/llvm/prebuilt").glob("*/bin"))
    return dirs


_TOOLS: dict[str, str] = {}


def tool(name: str) -> str:
    if name in _TOOLS:
        return _TOOLS[name]
    found = None
    if os.environ.get("MSIME_LLVM_BIN"):
        found = shutil.which(name, path=os.environ["MSIME_LLVM_BIN"])
    found = found or shutil.which(name)
    for directory in tool_dirs():
        if found:
            break
        found = shutil.which(name, path=str(directory))
    if not found:
        raise ManifestError(f"{name} not found; install LLVM or set MSIME_LLVM_BIN to the directory holding it")
    _TOOLS[name] = found
    return found


def run_tool(name: str, *args: str) -> str:
    command = [tool(name), *args]
    try:
        result = subprocess.run(command, capture_output=True, text=True, errors="replace", timeout=TOOL_SECONDS, check=False)
    except subprocess.TimeoutExpired as error:
        raise ManifestError(f"{' '.join(command)} did not finish within {TOOL_SECONDS}s") from error
    if result.returncode != 0:
        raise ManifestError(f"{' '.join(command)} exited {result.returncode}: {result.stderr.strip()[:400]}")
    return result.stdout


def tool_versions() -> dict[str, str]:
    versions = {}
    for name in sorted(_TOOLS):
        out = subprocess.run([_TOOLS[name], "--version"], capture_output=True, text=True, errors="replace", timeout=60, check=False).stdout
        line = next((line.strip() for line in out.splitlines() if "version" in line.lower()), out.strip().splitlines()[0] if out.strip() else "")
        versions[name] = line
    return versions


# ---- parsers (pure functions of tool output, exercised by --self-test) ----

def parse_nm_symbols(text: str, strip_underscore: bool) -> list[str]:
    """llvm-nm -j output (one name per line; archive member headers end with ':') -> sorted msime_* names."""
    names = set()
    for line in text.splitlines():
        name = line.strip()
        if not name or name.endswith(":"):
            continue
        name = name.split("@", 1)[0]
        if strip_underscore and name.startswith("_msime_"):
            name = name[1:]
        if SYMBOL.match(name):
            names.add(name)
    return sorted(names)


def parse_macho_load_commands(text: str) -> tuple[list[str], str | None]:
    """llvm-objdump --macho --private-headers -> (sorted dylib dependencies, LC_ID_DYLIB file name)."""
    needed = set()
    install_name = None
    command = None
    for line in text.splitlines():
        stripped = line.strip()
        match = re.match(r"^cmd (LC_\w+)$", stripped)
        if match:
            command = match.group(1)
            continue
        match = re.match(r"^name (.+) \(offset \d+\)$", stripped)
        if match and command:
            if command in DYLIB_LOAD_COMMANDS:
                needed.add(match.group(1))
            elif command == "LC_ID_DYLIB":
                install_name = match.group(1).rsplit("/", 1)[-1]
    return sorted(needed), install_name


def parse_elf_dynamic(text: str) -> tuple[list[str], str | None]:
    """llvm-readelf --dynamic-table -> (sorted DT_NEEDED, SONAME)."""
    needed = sorted(set(re.findall(r"Shared library: \[(.+?)\]", text)))
    soname = re.search(r"Library soname: \[(.+?)\]", text)
    return needed, soname.group(1) if soname else None


def parse_coff(text: str) -> tuple[list[str], list[str]]:
    """llvm-readobj --coff-exports --coff-imports -> (sorted msime_* exports, sorted imported DLL names)."""
    exports = set()
    imports = set()
    block = None
    seen_name = False
    for line in text.splitlines():
        stripped = line.strip()
        match = re.match(r"^(Export|Import|DelayImport) \{$", stripped)
        if match:
            block = match.group(1)
            seen_name = False
            continue
        if stripped == "}":
            block = None
            continue
        if block and not seen_name and stripped.startswith("Name: "):
            seen_name = True
            value = stripped[len("Name: "):].strip()
            if block == "Export":
                if SYMBOL.match(value):
                    exports.add(value)
            else:
                imports.add(value)
    return sorted(exports), sorted(imports)


# ---- making a manifest ----

def detect_format(path: Path) -> str:
    with path.open("rb") as handle:
        head = handle.read(8)
    if head[:4] == b"\x7fELF":
        return "elf"
    if head[:4] in MACHO_MAGICS:
        return "macho"
    if head[:2] == b"MZ":
        return "pe"
    if head[:8] == b"!<arch>\n":
        return "archive"
    if head[:4] == b"PK\x03\x04":
        return "zip"
    return "data"


def describe(path: Path) -> dict:
    kind = detect_format(path)
    entry: dict = {"format": kind, "size": path.stat().st_size}
    if kind == "data":
        return entry
    if kind == "zip":
        with zipfile.ZipFile(path) as archive:
            infos = [info for info in archive.infolist() if not info.is_dir()]
        entry["entries"] = sorted(info.filename for info in infos)
        entry["uncompressed_size"] = sum(info.file_size for info in infos)
        return entry
    exports: list[str]
    needed: list[str] = []
    install_name = None
    if kind == "elf":
        exports = parse_nm_symbols(run_tool("llvm-nm", "-D", "--defined-only", "-g", "-j", str(path)), strip_underscore=False)
        needed, install_name = parse_elf_dynamic(run_tool("llvm-readelf", "--dynamic-table", str(path)))
    elif kind == "macho":
        exports = parse_nm_symbols(run_tool("llvm-nm", "-g", "--defined-only", "-j", str(path)), strip_underscore=True)
        needed, install_name = parse_macho_load_commands(run_tool("llvm-objdump", "--macho", "--private-headers", str(path)))
    elif kind == "pe":
        exports, needed = parse_coff(run_tool("llvm-readobj", "--coff-exports", "--coff-imports", str(path)))
    else:
        exports = parse_nm_symbols(run_tool("llvm-nm", "-g", "--defined-only", "-j", str(path)), strip_underscore=True)
    entry["exports"] = {group: [name for name in exports if name.startswith(group + "_")] for group in GROUPS}
    entry["needed"] = needed
    entry["install_name"] = install_name
    return entry


def collect(paths: list[Path]) -> dict[str, Path]:
    files: dict[str, Path] = {}
    for given in paths:
        if given.is_dir():
            found = sorted(path for path in given.rglob("*") if path.is_file() and not path.is_symlink())
            if not found:
                raise ManifestError(f"{given}: directory holds no files")
            pairs = [(path.relative_to(given).as_posix(), path) for path in found]
        elif given.is_file():
            pairs = [(given.name, given)]
        else:
            raise ManifestError(f"{given}: no such file or directory")
        for name, path in pairs:
            if name in files:
                raise ManifestError(f"{name} is named by two inputs ({files[name]} and {path})")
            files[name] = path
    return files


def default_commit() -> str | None:
    try:
        result = subprocess.run(["git", "rev-parse", "HEAD"], capture_output=True, text=True, timeout=60, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return None
    return result.stdout.strip() or None


def default_machine() -> str:
    text = f"{platform.system()} {platform.release()} {platform.machine()}"
    if platform.system() == "Darwin":
        version = platform.mac_ver()[0]
        if version:
            text = f"macOS {version} {platform.machine()}"
    return text


def source_name(path: Path) -> str:
    """The input as given relative to the working directory, so a manifest does not record where the checkout lives."""
    resolved = path.resolve()
    try:
        return resolved.relative_to(Path.cwd().resolve()).as_posix()
    except ValueError:
        return path.as_posix()


def make(product: str, paths: list[Path], command: str | None, commit: str | None, machine: str | None) -> dict:
    files = collect(paths)
    described = {name: describe(path) for name, path in sorted(files.items())}
    return {
        "schema": SCHEMA,
        "product": product,
        "recorded": {
            "commit": commit or default_commit(),
            "command": command,
            "machine": machine or default_machine(),
            "tools": tool_versions(),
            "sources": [source_name(path) for path in paths],
        },
        "files": described,
    }


# ---- comparing ----

def compare(base: dict, candidate: dict) -> tuple[list[str], list[str]]:
    """Return (violations, notes)."""
    violations: list[str] = []
    notes: list[str] = []
    for label, manifest in (("base", base), ("candidate", candidate)):
        if manifest.get("schema") != SCHEMA:
            raise ManifestError(f"{label} manifest is not {SCHEMA}")
    if base["product"] != candidate["product"]:
        violations.append(f"product differs: {base['product']} vs {candidate['product']}")
    base_files, candidate_files = base["files"], candidate["files"]
    for name in sorted(set(base_files) - set(candidate_files)):
        violations.append(f"file missing from the candidate: {name}")
    for name in sorted(set(candidate_files) - set(base_files)):
        violations.append(f"file not in the base: {name}")
    total_before = total_after = 0
    for name in sorted(set(base_files) & set(candidate_files)):
        before, after = base_files[name], candidate_files[name]
        total_before += before["size"]
        total_after += after["size"]
        delta = after["size"] - before["size"]
        percent = f" ({delta * 100.0 / before['size']:+.2f}%)" if before["size"] else ""
        notes.append(f"{name}: size {before['size']} -> {after['size']}, {delta:+d} bytes{percent}")
        if before["format"] != after["format"]:
            violations.append(f"{name}: format {before['format']} -> {after['format']}")
            continue
        if "exports" in before:
            for group in GROUPS:
                old, new = set(before["exports"][group]), set(after["exports"][group])
                removed, added = sorted(old - new), sorted(new - old)
                if group in EQUAL_GROUPS:
                    if removed:
                        violations.append(f"{name}: {group}_* exports removed: {', '.join(removed)}")
                    if added:
                        violations.append(f"{name}: {group}_* exports added: {', '.join(added)}")
                else:
                    if removed:
                        violations.append(f"{name}: {group}_* exports removed: {', '.join(removed)}")
                    if added:
                        notes.append(f"{name}: {group}_* exports added ({len(added)}, allowed): {', '.join(added)}")
                notes.append(f"{name}: {group}_* exports {len(old)} -> {len(new)}")
            old_needed, new_needed = set(before["needed"]), set(after["needed"])
            if old_needed != new_needed:
                violations.append(f"{name}: needed libraries differ: removed {sorted(old_needed - new_needed)}, added {sorted(new_needed - old_needed)}")
            if before.get("install_name") != after.get("install_name"):
                violations.append(f"{name}: install name {before.get('install_name')} -> {after.get('install_name')}")
        if "entries" in before:
            old_entries, new_entries = set(before["entries"]), set(after["entries"])
            if old_entries != new_entries:
                violations.append(f"{name}: zip entries differ: removed {sorted(old_entries - new_entries)}, added {sorted(new_entries - old_entries)}")
            notes.append(f"{name}: {len(old_entries)} entries, uncompressed {before['uncompressed_size']} -> {after['uncompressed_size']}")
    delta = total_after - total_before
    notes.append(f"total size of the files in both: {total_before} -> {total_after}, {delta:+d} bytes")
    return violations, notes


def load(path: Path) -> dict:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise ManifestError(f"{path}: {error}") from error


def run_compare(base_path: Path, candidate_path: Path) -> int:
    base, candidate = load(base_path), load(candidate_path)
    violations, notes = compare(base, candidate)
    print(f"{base['product']}: {base_path} -> {candidate_path}")
    for note in notes:
        print(f"  {note}")
    if violations:
        print(f"FAIL {base['product']}: {len(violations)} difference(s) the rules do not allow:")
        for violation in violations:
            print(f"  {violation}")
        return 1
    print(f"ok {base['product']}: unchanged under the rules")
    return 0


# ---- self-test ----

NM_MACHO_ARCHIVE = """
libmsime_host_api-1.o:
_msime_client_fixture_one
_msime_client_fixture_two
_rust_eh_personality

libmsime_engine_capi-2.o:
_msime_engine_fixture_one
_msime_engine_fixture_two
_msime_client_fixture_two
"""
NM_ELF_DYNAMIC = "msime_client_fixture_one\nmsime_engine_fixture_one@@V1\nmsime_settings_host_call\nmalloc\n"
OBJDUMP_MACHO = """libmsime_host_api.dylib:
Load command 3
          cmd LC_ID_DYLIB
      cmdsize 120
         name /Volumes/Workspace/rbuild/m-1/target/release/deps/libmsime_host_api.dylib (offset 24)
Load command 12
          cmd LC_LOAD_DYLIB
      cmdsize 88
         name /System/Library/Frameworks/CoreText.framework/Versions/A/CoreText (offset 24)
Load command 13
          cmd LC_LOAD_WEAK_DYLIB
      cmdsize 56
         name /usr/lib/libSystem.B.dylib (offset 24)
Load command 14
          cmd LC_RPATH
      cmdsize 32
         path @loader_path (offset 12)
"""
READELF_DYNAMIC = """Dynamic section at offset 0x5f0 contains 30 entries:
  Tag                Type                 Name/Value
  0x0000000000000001 (NEEDED)             Shared library: [libc++_shared.so]
  0x0000000000000001 (NEEDED)             Shared library: [libc.so]
  0x000000000000000e (SONAME)             Library soname: [libmsime_android.so]
"""
READOBJ_COFF = """File: msime_host_api.dll
Format: COFF-x86-64
Export {
  Ordinal: 1
  Name: msime_client_fixture_one
  RVA: 0x1000
}
Export {
  Ordinal: 2
  Name: msime_engine_fixture_two
  RVA: 0x2000
}
Export {
  Ordinal: 3
  Name: rust_helper
  RVA: 0x3000
}
Import {
  Name: KERNEL32.dll
  ImportLookupTableRVA: 0x1
  ImportAddressTableRVA: 0x2
  Symbol: CreateFileW (0)
}
DelayImport {
  Name: bcrypt.dll
  Attributes: 0x1
}
"""


def synthetic(product: str = "p", **changes) -> dict:
    entry = {
        "format": "elf",
        "size": 1000,
        "exports": {"msime_client": ["msime_client_a", "msime_client_b"], "msime_settings_host": [], "msime_engine": ["msime_engine_x"]},
        "needed": ["libc.so"],
        "install_name": "libmsime_host_api.so",
    }
    files = {"libmsime_host_api.so": entry, "notice.txt": {"format": "data", "size": 10}}
    manifest = {"schema": SCHEMA, "product": product, "recorded": {"commit": "a"}, "files": files}
    for key, value in changes.items():
        if key == "files":
            manifest["files"] = value
        elif key in entry and key != "exports":
            entry[key] = value
        elif key in GROUPS:
            entry["exports"][key] = value
        else:
            raise KeyError(key)
    return manifest


def self_test() -> int:
    failures = 0

    def check(name: str, condition: bool, detail: object = "") -> None:
        nonlocal failures
        if condition:
            print(f"ok   {name}")
        else:
            failures += 1
            print(f"FAIL {name} {detail}")

    names = parse_nm_symbols(NM_MACHO_ARCHIVE, strip_underscore=True)
    check("nm on a Mach-O archive: member headers skipped, underscore removed, duplicates folded", names == ["msime_client_fixture_one", "msime_client_fixture_two", "msime_engine_fixture_one", "msime_engine_fixture_two"], names)
    names = parse_nm_symbols(NM_ELF_DYNAMIC, strip_underscore=False)
    check("nm on ELF dynamic symbols: versions removed, other symbols dropped", names == ["msime_client_fixture_one", "msime_engine_fixture_one", "msime_settings_host_call"], names)
    needed, install = parse_macho_load_commands(OBJDUMP_MACHO)
    check("Mach-O load commands: dylibs and weak dylibs needed, LC_ID_DYLIB kept apart as a file name", needed == ["/System/Library/Frameworks/CoreText.framework/Versions/A/CoreText", "/usr/lib/libSystem.B.dylib"] and install == "libmsime_host_api.dylib", (needed, install))
    needed, soname = parse_elf_dynamic(READELF_DYNAMIC)
    check("ELF dynamic table: NEEDED and SONAME", needed == ["libc++_shared.so", "libc.so"] and soname == "libmsime_android.so", (needed, soname))
    exports, imports = parse_coff(READOBJ_COFF)
    check("COFF: msime exports from the export table, imported and delay-imported DLLs", exports == ["msime_client_fixture_one", "msime_engine_fixture_two"] and imports == ["KERNEL32.dll", "bcrypt.dll"], (exports, imports))

    base = synthetic()
    cases = [
        ("identical manifests pass", synthetic(), True),
        ("a size change passes", synthetic(size=2000), True),
        ("an added msime_engine_* export passes", synthetic(msime_engine=["msime_engine_x", "msime_engine_y"]), True),
        ("a removed msime_engine_* export fails", synthetic(msime_engine=[]), False),
        ("a removed msime_client_* export fails", synthetic(msime_client=["msime_client_a"]), False),
        ("an added msime_client_* export fails", synthetic(msime_client=["msime_client_a", "msime_client_b", "msime_client_c"]), False),
        ("a changed msime_settings_host_* export fails", synthetic(msime_settings_host=["msime_settings_host_call"]), False),
        ("an added needed library fails", synthetic(needed=["libc.so", "libm.so"]), False),
        ("a changed install name fails", synthetic(install_name="libother.so"), False),
        ("a changed format fails", synthetic(format="pe"), False),
        ("a missing file fails", synthetic(files={"libmsime_host_api.so": base["files"]["libmsime_host_api.so"]}), False),
        ("an extra file fails", synthetic(files={**base["files"], "extra.so": {"format": "data", "size": 1}}), False),
        ("a different product fails", synthetic(product="q"), False),
    ]
    for name, candidate, should_pass in cases:
        violations, _ = compare(base, candidate)
        check(name, (not violations) == should_pass, violations)
    recorded = synthetic()
    recorded["recorded"] = {"commit": "b", "command": "other", "machine": "other"}
    violations, _ = compare(base, recorded)
    check("the recorded block is not compared", not violations, violations)
    try:
        compare(base, {**base, "schema": "other"})
    except ManifestError:
        check("another schema is an input error", True)
    else:
        check("another schema is an input error", False)

    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        package = root / "package"
        (package / "lib").mkdir(parents=True)
        (package / "lib" / "notice.txt").write_text("notice\n")
        apk = root / "app.apk"
        with zipfile.ZipFile(apk, "w") as archive:
            archive.writestr("classes.dex", b"dex\n")
            archive.writestr("lib/arm64-v8a/libmsime_android.so", b"\x00" * 16)
            archive.writestr("assets/", b"")
        manifest = make("fixture", [package, apk], "fixture command", "abc", "fixture machine")
        check("a directory and an APK: names relative to the directory, zip entries without directories", sorted(manifest["files"]) == ["app.apk", "lib/notice.txt"] and manifest["files"]["app.apk"]["entries"] == ["classes.dex", "lib/arm64-v8a/libmsime_android.so"] and manifest["files"]["lib/notice.txt"] == {"format": "data", "size": 7}, manifest["files"])
        out = root / "fixture.json"
        out.write_text(json.dumps(manifest, indent=1, sort_keys=True) + "\n")
        with zipfile.ZipFile(apk, "a") as archive:
            archive.writestr("res/raw/new.bin", b"x")
        changed = root / "changed.json"
        changed.write_text(json.dumps(make("fixture", [package, apk], None, None, None), indent=1, sort_keys=True) + "\n")
        print("---- --compare of the fixture with itself and with an APK that gained an entry ----")
        same = run_compare(out, out)
        differs = run_compare(out, changed)
        print("----")
        check("--compare of a written manifest with itself exits 0", same == 0, same)
        check("--compare with an APK that gained an entry exits 1", differs == 1, differs)
        try:
            collect([package, package])
        except ManifestError:
            check("the same file named twice is an input error", True)
        else:
            check("the same file named twice is an input error", False)

    if failures:
        print(f"self-test: {failures} case(s) failed")
        return 1
    print("self-test: every case passed")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0], formatter_class=argparse.RawDescriptionHelpFormatter)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--make", metavar="PRODUCT", help="write the manifest of PRODUCT from the files and directories given")
    mode.add_argument("--compare", nargs=2, metavar=("BASE", "CANDIDATE"), type=Path, help="compare a candidate manifest with a base")
    mode.add_argument("--self-test", action="store_true", help="run the parsers and the comparison on built-in fixtures")
    parser.add_argument("--out", type=Path, help="where --make writes the manifest")
    parser.add_argument("--command", help="the build command, recorded in the manifest")
    parser.add_argument("--commit", help="the commit built (default: git rev-parse HEAD here)")
    parser.add_argument("--machine", help="the machine that built it (default: this one's OS, version and architecture)")
    parser.add_argument("paths", nargs="*", type=Path)
    args = parser.parse_args()
    try:
        if args.self_test:
            return self_test()
        if args.compare:
            return run_compare(*args.compare)
        if not args.out or not args.paths:
            parser.error("--make needs --out and at least one PATH")
        manifest = make(args.make, args.paths, args.command, args.commit, args.machine)
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(json.dumps(manifest, indent=1, sort_keys=True, ensure_ascii=False) + "\n", encoding="utf-8")
        counts = {name: {group: len(entry["exports"][group]) for group in GROUPS} for name, entry in manifest["files"].items() if "exports" in entry}
        print(f"wrote {args.out}: {len(manifest['files'])} file(s); msime exports per file: {json.dumps(counts)}")
        return 0
    except ManifestError as error:
        print(f"check-platform-packages-unchanged: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
