#!/usr/bin/env python3
"""Generate shared/contracts/host-api-inventory/exports.json: every msime_client_* export of crates/host-api, its group and ABI 1.2 target, and the host processes that call it.

The facts (header declarations, #[no_mangle] exports, dispatcher rows, caller files and lines) are parsed from the tree on every run. The judgement (group, area, target, why) comes from classification.json next to the output and is never inferred. `--check` regenerates in memory and fails when exports.json is stale or when the classification does not cover exactly the exports found. How the caller processes are derived is described in the README next to the output.
"""
from __future__ import annotations

import argparse
import bisect
import fnmatch
import json
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
HEADER = "crates/host-api/include/msime_client.h"
RUST_SRC = "crates/host-api/src"
DISPATCH_TABLE = "crates/host-api/src/dispatch/table.rs"
TABLE_HEADER = "shared/backend/rust/MSIMERustClient.h"
TABLE_SWIFT = "shared/backend/account/BackendRustClient.swift"
JNI_SOURCE = "platforms/android/native/client_jni.cpp"
NATIVE_CLIENT_JAVA = "platforms/android/java/app/msime/android/core/NativeClient.java"
ANDROID_MANIFEST = "platforms/android/AndroidManifest.xml"
ANDROID_JAVA_ROOT = "platforms/android/java"
IOS_PROJECT = "platforms/ios/project.yml"
OUT_DIR = "shared/contracts/host-api-inventory"
OUT = OUT_DIR + "/exports.json"
CLASSIFICATION = OUT_DIR + "/classification.json"
SCHEMA = "host-api-inventory/v1"

SCAN_ROOTS = ("platforms", "shared", "apps", "packages", "tools", "scripts")
SKIP_DIRS = {"target", "node_modules", ".git", ".build", "build", "DerivedData", "oh_modules", ".gradle", ".cxx", ".hvigor", "dist", "Pods", ".swiftpm"}

PROCESSES = (
    "macos-imk", "macos-imk-swift-backend", "windows-tip", "windows-server", "windows-panels", "windows-settings",
    "linux-ibus", "linux-fcitx5", "linux-helpers", "linux-python-services", "ios-app", "ios-keyboard",
    "android-ime", "android-main", "android-app", "harmony", "nsgo-settings", "tauri",
)

C_EXT = {".c", ".cc", ".cpp", ".cxx", ".h", ".hh", ".hpp", ".hxx", ".m", ".mm", ".inc", ".ipp"}
C_SOURCE_EXT = {".c", ".cc", ".cpp", ".cxx", ".m", ".mm"}
LANG_BY_EXT = {
    **{ext: "c" for ext in C_EXT},
    ".swift": "swift", ".java": "c", ".kt": "c", ".rs": "rust", ".go": "go",
    ".ts": "js", ".tsx": "js", ".js": "js", ".mjs": "js", ".cjs": "js", ".ets": "js",
    ".py": "python", ".sh": "hash", ".ps1": "hash", ".psm1": "hash", ".cmake": "hash",
}
EXPORT_PREFIX = "msime_client_"
GROUPS = ("A", "B", "C", "D")
TARGET_KINDS = ("engine", "codec", "go", "native")
ABI_GROUPS = ("v1", "G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8")
CITATION = re.compile(r"([A-Za-z0-9_./+-]+\.[A-Za-z0-9]+|[A-Za-z0-9_./+-]*/[A-Za-z0-9_.+-]+):(\d+)")


def rel(path: Path) -> str:
    return path.resolve().relative_to(ROOT).as_posix()


def read(path: str | Path) -> str:
    return (ROOT / path).read_text(encoding="utf-8", errors="replace")


# ---- comment stripping (keeps offsets and line numbers) ----

_STRING_C = r'"(?:\\.|[^"\\\n])*"'
_CHAR_C = r"'(?:\\[^'\n]{1,10}|[^'\\\n])'"
_PATTERNS = {
    "c": re.compile(r"(//[^\n]*|/\*.*?\*/)|(" + _STRING_C + "|" + _CHAR_C + ")", re.S),
    "rust": re.compile(r"(//[^\n]*|/\*.*?\*/)|(r#+\".*?\"#+|" + _STRING_C + "|" + _CHAR_C + ")", re.S),
    "go": re.compile(r"(//[^\n]*|/\*.*?\*/)|(`[^`]*`|" + _STRING_C + "|" + _CHAR_C + ")", re.S),
    "swift": re.compile(r'(//[^\n]*|/\*.*?\*/)|("""(?:\\.|[^\\])*?"""|' + _STRING_C + ")", re.S),
    "js": re.compile(r"(//[^\n]*|/\*.*?\*/)|(`(?:\\.|[^`\\])*`|" + _STRING_C + r"|'(?:\\.|[^'\\\n])*')", re.S),
    "python": re.compile(r"(#[^\n]*|\"\"\"(?:\\.|[^\\])*?\"\"\"|'''(?:\\.|[^\\])*?''')|(" + _STRING_C + r"|'(?:\\.|[^'\\\n])*')", re.S),
    "hash": re.compile(r"(#[^\n]*)|(" + _STRING_C + r"|'[^'\n]*')", re.S),
}


def strip_comments(text: str, lang: str) -> str:
    """Blank comments (and Python triple-quoted strings) with spaces, keeping newlines, so offsets and line numbers stay valid."""

    def blank(match: re.Match) -> str:
        if match.group(1) is None:
            return match.group(0)
        return re.sub(r"[^\n]", " ", match.group(0))

    return _PATTERNS[lang].sub(blank, text)


def strip_strings(code: str, lang: str) -> str:
    """Blank string literals too; used where only identifiers in code matter."""

    def blank(match: re.Match) -> str:
        return re.sub(r"[^\n]", " ", match.group(0))

    return _PATTERNS[lang].sub(blank, code)


class Lines:
    def __init__(self, text: str):
        self.starts = [0] + [m.end() for m in re.finditer("\n", text)]

    def line(self, offset: int) -> int:
        return bisect.bisect_right(self.starts, offset)


def match_brace(text: str, open_at: int) -> int:
    """Offset just past the brace that closes the one at open_at (text must be comment- and string-free for braces to balance)."""
    depth = 0
    for i in range(open_at, len(text)):
        ch = text[i]
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return i + 1
    return len(text)


# ---- header ----

def parse_header(text: str) -> dict:
    code = strip_comments(text, "c")
    lines = Lines(code)
    code = re.sub(r"^[ \t]*#[^\n]*", lambda m: " " * len(m.group(0)), code, flags=re.M)
    functions, inlines, types = {}, {}, {}
    i, n = 0, len(code)
    start = 0
    depth = 0
    while i < n:
        ch = code[i]
        if ch == "{":
            if depth == 0 and "(" in code[start:i] and not re.match(r"\s*(typedef|struct|enum|union)\b", code[start:i]) and "extern" not in code[start:i]:
                end = match_brace(code, i)
                statement = code[start:end]
                name = re.search(r"\b(msime_client_\w+)\s*\(", statement)
                if name:
                    inlines[name.group(1)] = {"line": lines.line(start + name.start(1)), "signature": " ".join(statement[: statement.index("{")].split())}
                i = start = end
                continue
            if depth == 0 and re.search(r"\bextern\s+\"C\"\s*$", code[start:i]):
                start = i + 1
                i += 1
                continue
            depth += 1
        elif ch == "}":
            if depth == 0:
                start = i + 1
            else:
                depth -= 1
                if depth == 0 and not re.match(r"\s*typedef\b", code[start:i]):
                    pass
        elif ch == ";" and depth == 0:
            statement = code[start:i]
            stripped = statement.strip()
            if stripped.startswith("typedef"):
                for m in re.finditer(r"\b(msime_client_\w+)\b", statement):
                    types.setdefault(m.group(1), lines.line(start + m.start(1)))
            elif "(" in statement:
                m = re.search(r"\b(msime_client_\w+)\s*\(", statement)
                if m:
                    head = statement[: m.start(1)]
                    params = statement[m.end(0): statement.rindex(")")]
                    functions[m.group(1)] = {
                        "line": lines.line(start + m.start(1)),
                        "signature": " ".join(stripped.split()),
                        "returns": " ".join(head.split()),
                        "params": [" ".join(p.split()) for p in params.split(",") if p.strip() and p.strip() != "void"],
                    }
            start = i + 1
        i += 1
    # Struct and enum tags are type names too (`typedef struct msime_client_focus_lease {...} msime_client_focus_lease;`).
    for m in re.finditer(r"\b(?:struct|enum|union)\s+(msime_client_\w+)", code):
        types.setdefault(m.group(1), lines.line(m.start(1)))
    for name in list(types):
        if name in functions or name in inlines:
            del types[name]
    return {"functions": functions, "inlines": inlines, "types": types}


# ---- Rust exports ----

def rust_files() -> list[Path]:
    out = []
    for path in sorted((ROOT / RUST_SRC).rglob("*.rs")):
        parts = path.relative_to(ROOT / RUST_SRC).parts
        if path.name == "tests.rs" or path.name.endswith("_tests.rs") or "tests" in parts[:-1]:
            continue
        out.append(path)
    return out


def parse_rust_exports() -> dict:
    exports = {}
    for path in rust_files():
        text = path.read_text(encoding="utf-8")
        code = strip_comments(text, "rust")
        bare = strip_strings(code, "rust")
        lines = Lines(code)
        for m in re.finditer(r"#\[(?:unsafe\()?no_mangle\)?\]", code):
            fn = re.compile(r"\bfn\s+(msime_client_\w+)").search(code, m.end())
            if not fn:
                continue
            # Attributes on the item: walk back over attribute lines above #[no_mangle] and forward up to `fn`.
            before = code[: m.start()].rstrip().split("\n")
            attrs = []
            for line in reversed(before):
                s = line.strip()
                if s.startswith("#["):
                    attrs.append(s)
                elif s == "":
                    continue
                else:
                    break
            attrs += [s.strip() for s in code[m.end(): fn.start()].split("\n") if s.strip().startswith("#[")]
            cfg = sorted(a for a in attrs if a.startswith("#[cfg"))
            brace = bare.find("{", fn.end())
            body = code[brace: match_brace(bare, brace)] if brace >= 0 else ""
            name = fn.group(1)
            if name in exports:
                exports[name]["duplicates"].append(f"{rel(path)}:{lines.line(fn.start(1))}")
                continue
            exports[name] = {"file": rel(path), "line": lines.line(fn.start(1)), "cfg": cfg, "body": body, "duplicates": []}
    return exports


def parse_dispatch() -> dict:
    text = read(DISPATCH_TABLE)
    lines = Lines(text)
    rows = {}
    for m in re.finditer(r'Row \{ name: "([a-z0-9_]+)"', text):
        rows[m.group(1)] = {"row": True, "line": lines.line(m.start())}
    excluded = {}
    for m in re.finditer(r"pub\(crate\) const ([A-Z_]+_EXPORTS): &\[&str\] = &\[(.*?)\];", text, re.S):
        for item in re.finditer(r'"([a-z0-9_]+)"', m.group(2)):
            excluded[item.group(1)] = {"excluded": m.group(1), "line": lines.line(m.start(2) + item.start())}
    return {"rows": rows, "excluded": excluded}


# ---- file inventory ----

def walk_sources() -> list[Path]:
    out = []
    stack = [ROOT / r for r in SCAN_ROOTS]
    while stack:
        d = stack.pop()
        try:
            entries = sorted(d.iterdir())
        except (FileNotFoundError, NotADirectoryError):
            continue
        for e in entries:
            if e.is_symlink():
                continue
            if e.is_dir():
                if e.name not in SKIP_DIRS and rel(e) != OUT_DIR:
                    stack.append(e)
            elif e.is_file():
                out.append(e)
    return sorted(out)


def language(path: Path, head: str) -> str | None:
    lang = LANG_BY_EXT.get(path.suffix)
    if lang:
        return lang
    if path.name == "CMakeLists.txt":
        return "hash"
    if path.suffix == "" and head.startswith("#!"):
        first = head.split("\n", 1)[0]
        if "python" in first:
            return "python"
        if re.search(r"\b(ba|z|da)?sh\b", first):
            return "hash"
    return None


def is_test_path(p: str) -> bool:
    parts = p.split("/")
    name = parts[-1]
    if any(x in ("tests", "Tests", "test", "KeyboardTests", "ServiceTests", "UITests", "ohosTest", "androidTest", "testdata", "fixtures") or x.endswith("Tests") for x in parts[:-1]):
        return True
    stem = name.rsplit(".", 1)[0]
    return bool(
        re.match(r"(tests?$|test[-_]|.*[-_]tests?$|.*Tests?$|.*_test_)", stem)
        or name.endswith(("_test.go", ".test.ts", ".test.tsx", ".test.mjs", ".test.js"))
    )


class Tree:
    """Comment-stripped text of every scanned file, loaded lazily."""

    def __init__(self, files: list[Path]):
        self.files = {rel(p): p for p in files}
        self._code: dict[str, tuple[str, str] | None] = {}

    def code(self, p: str) -> tuple[str, str] | None:
        if p not in self._code:
            path = self.files.get(p) or (ROOT / p)
            try:
                text = path.read_text(encoding="utf-8", errors="replace")
            except (FileNotFoundError, IsADirectoryError):
                self._code[p] = None
                return None
            lang = language(path, text[:200])
            self._code[p] = (lang, strip_comments(text, lang)) if lang else None
        return self._code[p]


# ---- C-family build graphs ----

def cmake_commands(text: str):
    text = re.sub(r"#\[\[.*?\]\]|#[^\n]*", "", text, flags=re.S)
    i = 0
    for m in re.finditer(r"\b([A-Za-z_][A-Za-z0-9_]*)\s*\(", text):
        if m.start() < i:
            continue
        depth, j = 0, m.end() - 1
        while j < len(text):
            if text[j] == "(":
                depth += 1
            elif text[j] == ")":
                depth -= 1
                if depth == 0:
                    break
            elif text[j] == '"':
                k = text.find('"', j + 1)
                j = k if k > 0 else j
            j += 1
        args = re.findall(r'"([^"]*)"|([^\s()]+)', text[m.end(): j])
        i = j
        yield m.group(1).lower(), [a or b for a, b in args]


class CMakeUniverse:
    KEYWORDS = {"STATIC", "SHARED", "MODULE", "OBJECT", "INTERFACE", "WIN32", "MACOSX_BUNDLE", "EXCLUDE_FROM_ALL", "PRIVATE", "PUBLIC", "IMPORTED", "ALIAS", "SYSTEM", "BEFORE", "AFTER"}

    def __init__(self, files: list[str]):
        self.targets: dict[str, dict] = {}
        self.vars: dict[str, list[str]] = {}
        self.dir_includes: dict[str, list[str]] = {}
        self.files = files
        for f in files:
            self._parse(f)

    def _expand(self, token: str, here: Path) -> list[str]:
        base = {"CMAKE_CURRENT_SOURCE_DIR": str(here), "CMAKE_CURRENT_LIST_DIR": str(here), "CMAKE_SOURCE_DIR": str(here)}
        unresolved = False

        def sub(m: re.Match) -> str:
            nonlocal unresolved
            key = m.group(1)
            if key in base:
                return base[key]
            if key in self.vars and len(self.vars[key]) == 1:
                return self.vars[key][0]
            unresolved = True
            return ""

        if re.fullmatch(r"\$\{([A-Za-z0-9_]+)\}", token) and token[2:-1] in self.vars and token[2:-1] not in base:
            out = []
            for item in self.vars[token[2:-1]]:
                out += self._expand(item, here)
            return out
        value = re.sub(r"\$\{([A-Za-z0-9_]+)\}", sub, token)
        return [] if unresolved else [value]

    def _path(self, token: str, here: Path) -> str | None:
        if token.startswith("$<") or not token:
            return None
        p = Path(token) if Path(token).is_absolute() else here / token
        try:
            return rel(p)
        except ValueError:
            return None

    def _parse(self, f: str):
        here = (ROOT / f).parent
        for cmd, args in cmake_commands(read(f)):
            if cmd == "set" and args:
                values = [v for a in args[1:] if a not in ("CACHE", "PARENT_SCOPE") for v in self._expand(a, here)]
                if "CACHE" in args[1:]:
                    values = values[:1]
                self.vars.setdefault(args[0], values)
            elif cmd == "include_directories":
                for a in args:
                    for value in self._expand(a, here):
                        p = self._path(value, here)
                        if p and a not in self.KEYWORDS:
                            self.dir_includes.setdefault(rel(here), []).append(p)
            elif cmd == "list" and len(args) > 2 and args[0] == "APPEND":
                self.vars.setdefault(args[1], [])
                for a in args[2:]:
                    self.vars[args[1]] += self._expand(a, here)
            elif cmd == "file" and args and args[0] in ("GLOB", "GLOB_RECURSE") and len(args) > 2:
                found = []
                for pattern in args[2:]:
                    if pattern in ("CONFIGURE_DEPENDS", "LIST_DIRECTORIES", "true", "false", "RELATIVE"):
                        continue
                    for value in self._expand(pattern, here):
                        pat = Path(value) if Path(value).is_absolute() else here / value
                        parent, glob = pat.parent, pat.name
                        hits = parent.rglob(glob) if args[0] == "GLOB_RECURSE" else parent.glob(glob)
                        found += [str(h) for h in sorted(hits) if h.is_file()]
                self.vars.setdefault(args[1], found)
            elif cmd in ("add_executable", "add_library", "target_sources", "target_include_directories", "target_link_libraries") and args:
                names = self._expand(args[0], here)
                if not names:
                    continue
                t = self.targets.setdefault(names[0], {"sources": [], "include": [], "links": [], "kind": None, "defined": None})
                rest = args[1:]
                if cmd in ("add_executable", "add_library"):
                    t["defined"] = f
                    t["kind"] = next((a for a in rest if a in ("STATIC", "SHARED", "MODULE", "OBJECT", "INTERFACE")), "EXECUTABLE" if cmd == "add_executable" else "STATIC")
                for a in rest:
                    if a in self.KEYWORDS:
                        continue
                    for m in re.finditer(r"\$<TARGET_OBJECTS:([^>]+)>", a):
                        t["links"].append(m.group(1))
                    for value in self._expand(a, here):
                        if cmd == "target_link_libraries":
                            t["links"].append(value)
                        elif cmd == "target_include_directories":
                            p = self._path(value, here)
                            if p:
                                t["include"].append(p)
                        else:
                            p = self._path(value, here)
                            if p:
                                t["sources"].append(p)

    def closure(self, names: list[str]) -> tuple[list[str], list[str], dict[str, list[str]]]:
        """Own sources of the roots, include dirs of everything linked, and the sources of linked static libraries (pulled per object by the caller)."""
        own, include, libs = [], [], {}
        seen, stack = set(), [(n, True) for n in names]
        while stack:
            name, root = stack.pop()
            if name in seen or name not in self.targets:
                continue
            seen.add(name)
            t = self.targets[name]
            include += t["include"]
            if t["defined"]:
                d = Path(t["defined"]).parent
                for ancestor in [d, *d.parents]:
                    include += self.dir_includes.get(ancestor.as_posix(), [])
            if root or t["kind"] in ("OBJECT", "SHARED", "MODULE", "EXECUTABLE"):
                own += t["sources"]
            else:
                libs[name] = t["sources"]
            stack += [(link, False) for link in t["links"]]
        return own, include, libs


INCLUDE = re.compile(r'^[ \t]*#[ \t]*(?:include|import)[ \t]*([<"])([^>"\n]+)[>"]', re.M)


def include_closure(roots: list[str], include_dirs: list[str], libs: dict[str, list[str]]) -> set[str]:
    """Files reached from the roots through #include/#import; a linked static library contributes an object when its header is reached (the linker pulls archive members on demand)."""
    seen: set[str] = set()
    dirs = list(dict.fromkeys(include_dirs))
    pending = [r for r in roots if Path(r).suffix in C_EXT and (ROOT / r).is_file()]
    lib_members = {s for members in libs.values() for s in members if Path(s).suffix in C_SOURCE_EXT}
    while True:
        while pending:
            f = pending.pop()
            if f in seen:
                continue
            seen.add(f)
            text = (ROOT / f).read_text(encoding="utf-8", errors="replace")
            for kind, name in INCLUDE.findall(text):
                candidates = ([str(Path(f).parent / name)] if kind == '"' else []) + [str(Path(d) / name) for d in dirs]
                for c in candidates:
                    p = ROOT / c
                    if p.is_file():
                        r = rel(p)
                        if r not in seen:
                            pending.append(r)
                        break
        added = False
        for member in sorted(lib_members - seen):
            stem = Path(member).with_suffix("")
            if any(str(stem) + ext in seen for ext in (".h", ".hpp", ".hh")):
                pending.append(member)
                added = True
        if not added:
            return seen


def vcxproj_sources(path: str) -> list[str]:
    here = (ROOT / path).parent
    out = []
    for el in ET.parse(ROOT / path).getroot().iter():
        if el.tag.endswith("}ClCompile") or el.tag.endswith("}ClInclude"):
            inc = el.get("Include")
            if inc:
                out.append(rel(here / inc.replace("\\", "/")))
    return out


def project_yml_sources(target: str) -> list[str]:
    project = yaml.safe_load(read(IOS_PROJECT))
    here = (ROOT / IOS_PROJECT).parent
    out = []
    for entry in project["targets"][target].get("sources", []):
        entry = {"path": entry} if isinstance(entry, str) else entry
        if entry.get("buildPhase") == "resources":
            continue
        base = here / entry["path"]
        if base.is_file():
            out.append(rel(base))
            continue
        if not base.is_dir():
            continue
        includes = entry.get("includes")
        excludes = entry.get("excludes", [])
        for f in sorted(base.rglob("*")):
            if not f.is_file():
                continue
            r = f.relative_to(base).as_posix()
            if includes and not any(fnmatch.fnmatch(r, g) for g in includes):
                continue
            if any(fnmatch.fnmatch(r, g) or r.startswith(g.rstrip("*").rstrip("/") + "/") for g in excludes):
                continue
            out.append(rel(f))
    settings = project["targets"][target].get("settings", {})
    for cfg in [settings.get("base", {})] + list(settings.get("configs", {}).values()):
        bridge = (cfg or {}).get("SWIFT_OBJC_BRIDGING_HEADER")
        if bridge:
            out.append(rel(here / bridge.replace("$(SRCROOT)/", "")))
    return out


# ---- process membership ----

def cmake_files(*dirs: str) -> list[str]:
    out = []
    for d in dirs:
        for p in sorted((ROOT / d).rglob("*")):
            if p.name == "CMakeLists.txt" or p.suffix == ".cmake":
                if not any(part in SKIP_DIRS for part in p.relative_to(ROOT).parts) and not is_test_path(rel(p)):
                    out.append(rel(p))
    return out


# Each process's binaries: (universe, CMake targets). Line references are in the README.
CMAKE_PROCESSES = {
    "macos-imk": ("macos", ["MSIMEClientInputMethod"]),
    "windows-tip": ("windows", ["msime-tsf"]),
    "windows-server": ("windows", ["msime-client-server", "msime-client-prepare", "msime-client-watchdog"]),
    "windows-panels": ("windows", ["msime-client-panels", "msime-client-panels-win7"]),
    "windows-settings": ("windows", ["msime-client-settings-win7"]),
    "linux-ibus": ("linux", ["msime-linux-ibus"]),
    "linux-fcitx5": ("linux", ["msime-fcitx5"]),
    "linux-helpers": ("linux", [
        "msime-linux-dictionary", "msime-linux-prepare", "msime-linux-cloud-dictionary", "msime-linux-cloud-clipboard",
        "msime-linux-online", "msime-linux-translation", "msime-linux-clipboard", "msime-linux-clipboard-capture",
        "msime-linux-handwriting", "msime-linux-voice", "msime-voice-local", "msime-linux-emoji", "msime-linux-clipboard-watch-x11"]),
    "linux-python-services": ("linux", ["msime-python-crash"]),
}
CMAKE_UNIVERSES = {
    "macos": ["platforms/macos"],
    "windows": ["platforms/windows", "shared/voice"],
    "linux": ["platforms/linux"],
}
# Sources that CMake foreach loops add to every target compiling a given file (platforms/macos/CMakeLists.txt:1653-1673); a loop body is not something the parser above evaluates.
COMPANION_SOURCES = {
    "platforms/macos/src/candidate/CandidateSkin.cpp": ["platforms/macos/src/candidate/SkinManifestBridge.mm", "platforms/macos/src/candidate/CandidateCanvas.mm"],
    "platforms/macos/src/core/FloatingToolbarPanel.mm": ["platforms/macos/src/core/ToolbarImageCanvas.mm"],
}
WINDOWS_SETTINGS_VCXPROJ = "platforms/windows/settings/MSIME.Settings.vcxproj"
MACOS_SWIFT_BACKEND_GLOBS = (
    "shared/backend/account/*.swift", "shared/backend/clients/*.swift", "shared/backend/content/*.swift",
    "shared/backend/storage/*.swift", "shared/backend-ui/**/*.swift", "platforms/macos/src/backend/**/*.swift",
)
# Native libraries built by shell scripts rather than CMake: roots and -I directories as the scripts pass them.
ANDROID_JNI_LIBRARY = {  # platforms/android/build-native.sh:76-80, libmsime_android.so, loaded by every process that calls NativeClient
    "roots": [JNI_SOURCE, "platforms/android/native/JniCallbacks.cpp", "platforms/common/CrashRecorder.cpp", "shared/voice/LocalAsr.cpp"],
    "include": ["crates/host-api/include", "shared", "shared/voice/third_party"],
}
HARMONY_NAPI_LIBRARY = {  # platforms/harmony/build-native.sh:68-75
    "roots": ["platforms/harmony/native/client_napi.cpp", "platforms/harmony/native/key_sound_render.cpp", "platforms/common/CrashRecorder.cpp"],
    "include": ["crates/host-api/include"],
}
IOS_KEYBOARD_PRINCIPAL_CLASS = "KeyboardViewController"
IOS_KEYBOARD_PRINCIPAL_LINE = 293
KEYBOARD_REACHABLE: set[str] = set()
IOS_TARGETS = {"ios-app": "MSIMEApp", "ios-keyboard": "MSIMEKeyboardExtension"}


def glob_files(pattern: str) -> list[str]:
    return [rel(p) for p in sorted(ROOT.glob(pattern)) if p.is_file()]


def build_memberships() -> tuple[dict[str, set[str]], dict[str, dict]]:
    """File -> processes for C-family and Swift sources reached from each process's build definition."""
    members: dict[str, set[str]] = {p: set() for p in PROCESSES}
    roots_info: dict[str, dict] = {}
    universes = {name: CMakeUniverse(cmake_files(*dirs)) for name, dirs in CMAKE_UNIVERSES.items()}
    for process, (uni, targets) in CMAKE_PROCESSES.items():
        u = universes[uni]
        found = [t for t in targets if t in u.targets]
        own, inc, libs = u.closure(found)
        own = [s for s in own if not is_test_path(s)]
        own += [c for s in own for c in COMPANION_SOURCES.get(s, [])]
        files = include_closure(own, inc, libs)
        members[process] |= files
        roots_info[process] = {"cmake_targets": sorted(found), "defined_in": sorted({u.targets[t]["defined"] for t in found if u.targets[t]["defined"]})}
    # The modern Windows settings app is an MSBuild project next to the Win7 CMake one.
    v = vcxproj_sources(WINDOWS_SETTINGS_VCXPROJ)
    members["windows-settings"] |= include_closure(v, [str(Path(WINDOWS_SETTINGS_VCXPROJ).parent)], {})
    roots_info["windows-settings"]["vcxproj"] = WINDOWS_SETTINGS_VCXPROJ
    # The Swift backend that runs inside the IMK process (platforms/macos/CMakeLists.txt GLOB_RECURSE MSIME_BACKEND_SWIFT).
    for g in MACOS_SWIFT_BACKEND_GLOBS:
        members["macos-imk-swift-backend"] |= {f for f in glob_files(g) if not is_test_path(f)}
    roots_info["macos-imk-swift-backend"] = {"globs": list(MACOS_SWIFT_BACKEND_GLOBS), "defined_in": ["platforms/macos/CMakeLists.txt"]}
    members["harmony"] |= include_closure(HARMONY_NAPI_LIBRARY["roots"], HARMONY_NAPI_LIBRARY["include"], {})
    roots_info["harmony"] = {"native_library": HARMONY_NAPI_LIBRARY["roots"], "defined_in": ["platforms/harmony/build-native.sh"]}
    for process, target in IOS_TARGETS.items():
        sources = project_yml_sources(target)
        swift = {s for s in sources if s.endswith(".swift")}
        native = include_closure([s for s in sources if Path(s).suffix in C_EXT], [], {})
        members[process] |= swift | native
        roots_info[process] = {"xcodegen_target": target, "defined_in": [IOS_PROJECT]}
        if process == "ios-keyboard":
            reach = swift_reachable(sorted(swift), IOS_KEYBOARD_PRINCIPAL_CLASS)
            roots_info[process]["principal_class"] = f"{IOS_KEYBOARD_PRINCIPAL_CLASS} ({IOS_PROJECT}:{IOS_KEYBOARD_PRINCIPAL_LINE})"
            roots_info[process]["swift_files"] = len(swift)
            roots_info[process]["swift_files_reachable"] = len(reach)
            KEYBOARD_REACHABLE.clear()
            KEYBOARD_REACHABLE.update(reach | native)
    return members, roots_info


# ---- Android: JNI entries and Java reachability ----

JAVA_REFLECTIVE_REGISTRIES = {"/home/PageId.java": "/home/SettingsNavigator.java"}
JAVA_PACKAGE = re.compile(r"^\s*package\s+([\w.]+)\s*;", re.M)
JAVA_IMPORT = re.compile(r"^\s*import\s+(static\s+)?([\w.]+?)(\.\*)?\s*;", re.M)


class JavaGraph:
    def __init__(self):
        self.by_fqn: dict[str, str] = {}
        self.package: dict[str, str] = {}
        self.code: dict[str, str] = {}
        for p in sorted((ROOT / ANDROID_JAVA_ROOT).rglob("*.java")):
            r = rel(p)
            text = p.read_text(encoding="utf-8", errors="replace")
            code = strip_comments(text, "c")
            pkg = JAVA_PACKAGE.search(code)
            pkg = pkg.group(1) if pkg else ""
            self.package[r] = pkg
            self.code[r] = code
            self.by_fqn[f"{pkg}.{p.stem}" if pkg else p.stem] = r
        self.by_package: dict[str, dict[str, str]] = {}
        for fqn, r in self.by_fqn.items():
            pkg, _, simple = fqn.rpartition(".")
            self.by_package.setdefault(pkg, {})[simple] = r
        self.edges = {r: self._edges(r) for r in self.code}

    def _edges(self, r: str) -> set[str]:
        code = self.code[r]
        visible = dict(self.by_package.get(self.package[r], {}))
        for static, name, star in JAVA_IMPORT.findall(code):
            if star:
                visible.update(self.by_package.get(name, {}))
            elif name in self.by_fqn and not static:
                visible[name.rpartition(".")[2]] = self.by_fqn[name]
            elif static and name.rpartition(".")[0] in self.by_fqn:
                cls = name.rpartition(".")[0]
                visible[cls.rpartition(".")[2]] = self.by_fqn[cls]
        idents = set(re.findall(r"\b[A-Z][A-Za-z0-9_]*\b", strip_strings(code, "c")))
        out = {visible[i] for i in idents if i in visible}
        for fqn in re.findall(r"\b(app\.msime\.[\w.]+)", strip_strings(code, "c")):
            while fqn and fqn not in self.by_fqn:
                fqn = fqn.rpartition(".")[0]
            if fqn:
                out.add(self.by_fqn[fqn])
        # Classes named by string literal are instantiated reflectively. A registry's literals belong to the class that instantiates them: PageId lists the detail pages by class name and only SettingsNavigator creates them (platforms/android/java/app/msime/android/home/SettingsNavigator.java:62), so naming a PageId does not reach every page.
        registries = [reg for reg, inst in JAVA_REFLECTIVE_REGISTRIES.items() if r.endswith(inst)]
        if not any(r.endswith(reg) for reg in JAVA_REFLECTIVE_REGISTRIES):
            for source in [code] + [self.code[f] for f in self.code if any(f.endswith(reg) for reg in registries)]:
                for literal in re.findall(r'"([A-Za-z_][\w.$]*)"', source):
                    if literal in visible:
                        out.add(visible[literal])
                    elif literal in self.by_fqn:
                        out.add(self.by_fqn[literal])
        out.discard(r)
        return out

    def reach(self, roots: list[str], boundary: set[str]) -> set[str]:
        """Classes reachable from roots without entering another manifest component (a component runs in the process the manifest gives it)."""
        seen, stack = set(), list(roots)
        while stack:
            r = stack.pop()
            if r in seen:
                continue
            seen.add(r)
            stack += [e for e in self.edges[r] if e not in boundary or e in roots]
        return seen


def android_components() -> list[dict]:
    text = read(ANDROID_MANIFEST)
    lines = Lines(text)
    out = []
    for m in re.finditer(r"<(activity|service|provider|receiver)\b([^>]*)>", text, re.S):
        attrs = dict(re.findall(r'android:(\w+)="([^"]*)"', m.group(2)))
        name = attrs.get("name", "")
        if not name.startswith("app.msime.android"):
            continue
        out.append({"kind": m.group(1), "class": name, "process": attrs.get("process", ""), "line": lines.line(m.start())})
    return out


def android_memberships(graph: JavaGraph) -> tuple[dict[str, set[str]], list[dict]]:
    comps = android_components()
    boundary = {graph.by_fqn[c["class"]] for c in comps if c["class"] in graph.by_fqn}
    roots = {"android-ime": [], "android-main": [], "android-app": []}
    for c in comps:
        f = graph.by_fqn.get(c["class"])
        if not f:
            continue
        if c["process"] == ":ime":
            roots["android-ime"].append(f)
        elif c["class"].endswith(".NsgoSettingsActivity"):
            roots["android-app"].append(f)
        else:
            roots["android-main"].append(f)
    return {p: graph.reach(r, boundary) for p, r in roots.items()}, comps


def parse_jni(exports: set[str]) -> list[dict]:
    text = read(JNI_SOURCE)
    code = strip_comments(text, "c")
    bare = strip_strings(code, "c")
    lines = Lines(code)
    entries = []
    # Static helpers in the file that themselves call exports (called from several entries).
    helpers = {}
    for m in re.finditer(r"^(?:static|inline|[\w:<>]+)[^\n;{}]*?\b(\w+)\s*\([^;{}]*\)\s*\{", bare, re.M):
        if m.group(1).startswith("Java_") or m.group(1) == "JNI_OnLoad":
            continue
        brace = bare.find("{", m.end() - 1)
        body = bare[brace: match_brace(bare, brace)]
        helpers[m.group(1)] = body
    def reached(body: str, seen: set[str]) -> set[str]:
        out = set(re.findall(r"\bmsime_client_\w+", body))
        for h, hbody in helpers.items():
            if h not in seen and re.search(r"\b" + re.escape(h) + r"\s*\(", body):
                seen.add(h)
                out |= reached(hbody, seen)
        return out

    for m in re.finditer(r"JNIEXPORT\s+[\w*\s]+?JNICALL\s+(\w+)\s*\(", bare):
        brace = bare.find("{", m.end())
        body = bare[brace: match_brace(bare, brace)]
        called = reached(body, set())
        name = m.group(1)
        java = re.sub(r"^Java_app_msime_android_\w*?NativeClient_", "", name) if name.startswith("Java_") else None
        entries.append({"entry": name, "line": lines.line(m.start(1)), "java_method": java, "exports": sorted(called & exports)})
    return entries


def native_client_wrappers() -> dict[str, set[str]]:
    """NativeClient method -> native methods it reaches, through other NativeClient methods it calls."""
    code = strip_comments(read(NATIVE_CLIENT_JAVA), "c")
    bare = strip_strings(code, "c")
    natives = set(re.findall(r"\bnative\s+[\w<>\[\],\s]+?\s(\w+)\s*\(", bare))
    calls: dict[str, set[str]] = {n: set() for n in natives}
    for m in re.finditer(r"\b(?:public|static|private|protected)[\w<>\[\],\s]*?\s(\w+)\s*\([^;{)]*\)[^;{]*\{", bare):
        brace = bare.find("{", m.end() - 1)
        body = bare[brace: match_brace(bare, brace)]
        calls.setdefault(m.group(1), set()).update(re.findall(r"\b(\w+)\s*(?:\(|::)", body))
    reached: dict[str, set[str]] = {}
    for name in calls:
        seen, stack = set(), [name]
        while stack:
            x = stack.pop()
            if x in seen or x not in calls:
                continue
            seen.add(x)
            stack += [y for y in calls[x] if y in calls]
        reached[name] = (seen | {name}) & natives
    return reached


# ---- Swift reachability inside one target ----

SWIFT_DECL = re.compile(r"^(?:(?:public|private|fileprivate|internal|open|final|@\w+(?:\([^)]*\))?)\s+)*(?:class|struct|enum|protocol|actor|typealias|func|let|var)\s+([A-Za-z_]\w*)", re.M)
SWIFT_NESTED_TYPE = re.compile(r"^\s+(?:(?:public|private|fileprivate|internal|open|final|indirect)\s+)*(?:class|struct|enum|protocol|actor)\s+([A-Z]\w*)", re.M)
SWIFT_EXTENSION = re.compile(r"^(?:(?:public|private|fileprivate|internal)\s+)*extension\s+([A-Za-z_][\w.]*)", re.M)


def swift_reachable(files: list[str], root_type: str) -> set[str]:
    """Files of one target reachable from its principal class: a file is reached when code already reached names something it declares at top level (types, functions, globals) or a type nested in it, and every extension of a reached type comes along."""
    decls: dict[str, set[str]] = {}
    extensions: dict[str, set[str]] = {}
    idents: dict[str, set[str]] = {}
    for f in files:
        code = strip_strings(strip_comments(read(f), "swift"), "swift")
        for name in SWIFT_DECL.findall(code) + SWIFT_NESTED_TYPE.findall(code):
            decls.setdefault(name, set()).add(f)
        for name in SWIFT_EXTENSION.findall(code):
            extensions.setdefault(name.split(".")[-1], set()).add(f)
        idents[f] = set(re.findall(r"\b[A-Za-z_]\w*\b", code))
    seen: set[str] = set()
    stack = sorted(decls.get(root_type, ()))
    while stack:
        f = stack.pop()
        if f in seen:
            continue
        seen.add(f)
        for ident in idents[f]:
            stack += [g for g in decls.get(ident, ()) if g not in seen]
            if ident in decls:
                stack += [g for g in extensions.get(ident, ()) if g not in seen]
    return seen


# ---- Swift function table (shared/backend/rust/MSIMERustClient.h) ----

def table_entries() -> dict[str, set[str]]:
    """Swift-visible names that reach a table entry -> exports. Enum cases of BackendRustClient.Entry and its wrapper methods."""
    code = strip_comments(read(TABLE_SWIFT), "swift")
    out: dict[str, set[str]] = {}
    for case, field in re.findall(r"case \.(\w+):\s*return table\.(\w+)", code):
        out["." + case] = {EXPORT_PREFIX + field}
    bare = strip_strings(code, "swift")
    for m in re.finditer(r"\bfunc\s+(\w+)\s*(?:<[^>]*>)?\s*\(", bare):
        brace = bare.find("{", m.end())
        body = bare[brace: match_brace(bare, brace)]
        fields = {EXPORT_PREFIX + f for f in re.findall(r"\btable\.(\w+)", body) if f not in ("version", "size")}
        for case in re.findall(r"\(\s*\.(\w+)\b", body):
            if "." + case in out:
                fields |= out["." + case]
        if fields and m.group(1) not in ("function", "take", "callBlocking", "call"):
            out["func:" + m.group(1)] = fields
    out["install"] = {EXPORT_PREFIX + "string_free"}
    return out


def table_fill_exports() -> list[str]:
    code = strip_comments(read(TABLE_HEADER), "c")
    m = re.search(r"msime_rust_client_linked\s*\(void\)\s*\{(.*?)\}", code, re.S)
    return sorted(set(re.findall(r"\bmsime_client_\w+", m.group(1))))


# ---- reference scan ----

def scan_references(tree: Tree, exports: set[str], skip: set[str]) -> dict[str, list[tuple[str, int]]]:
    """File -> (export, line) for every code reference (comments removed, strings kept)."""
    refs: dict[str, list[tuple[str, int]]] = {}
    for p, path in tree.files.items():
        if p in skip:
            continue
        raw = path.read_bytes()
        if EXPORT_PREFIX.encode() not in raw:
            continue
        got = tree.code(p)
        if not got:
            continue
        _, code = got
        lines = Lines(code)
        hits = []
        for m in re.finditer(r"\bmsime_client_[a-z0-9_]+\b", code):
            if m.group(0) in exports:
                hits.append((m.group(0), lines.line(m.start())))
        if hits:
            refs[p] = hits
    return refs


def go_dispatch_references(tree: Tree, methods: set[str]) -> dict[str, list[tuple[str, int]]]:
    """NSGo settings calls host-api through msime_client_call with the dispatcher method name as a Go string literal."""
    out = {}
    # A method name is a literal passed straight to the client, a constant named for a method or cancel target, or the Name of a method spec. Other literals with the same spelling (page ids, capability keys) are not calls.
    context = re.compile(r"(?:\.(?:Call|Start|Has|call|callRaw|Job)\(\s*(?:ctx\s*,\s*)?|\b\w*(?:Method|method|Target|target)\w*\s*:?=\s*|\bName:\s*)$")
    for p in sorted(tree.files):
        if not (p.startswith("apps/settings-nsgo/") and p.endswith(".go")) or is_test_path(p) or re.search(r"/[a-z]*test/", p):
            continue
        got = tree.code(p)
        if not got:
            continue
        code = got[1]
        lines = Lines(code)
        hits = []
        for m in re.finditer(r'"([a-z][a-z0-9_]*)"', code):
            if m.group(1) not in methods:
                continue
            line_start = code.rfind("\n", 0, m.start()) + 1
            if context.search(code[line_start: m.start()]):
                hits.append((EXPORT_PREFIX + m.group(1), lines.line(m.start())))
        if hits:
            out[p] = hits
    return out


def tauri_rust_api(tree: Tree, rust: dict) -> dict[str, list[tuple[str, int, str]]]:
    """Tauri links msime-host-api as a Rust crate (apps/desktop/src-tauri/Cargo.toml) and calls the functions behind the exports, not the C symbols. An export counts when its body calls the same function."""
    uses: dict[str, list[tuple[str, int]]] = {}
    for p in sorted(tree.files):
        if not (p.startswith("apps/desktop/src-tauri/") and p.endswith(".rs")) or is_test_path(p):
            continue
        got = tree.code(p)
        if not got:
            continue
        code = strip_strings(got[1], "rust")
        lines = Lines(code)
        for m in re.finditer(r"\bmsime_host_api((?:::\w+)+)", code):
            segs = m.group(1).strip(":").split("::")
            uses.setdefault("::".join(segs[-2:]) if len(segs) > 1 else segs[0], []).append((p, lines.line(m.start())))
    out: dict[str, list[tuple[str, int, str]]] = {}
    for name, info in rust.items():
        body = strip_strings(info["body"], "rust")
        for tail, places in uses.items():
            last = tail.split("::")[-1]
            if last[:1].isupper():
                continue
            if re.search(r"\b" + re.escape(tail) + r"\s*\(", body) or (tail == last and re.search(r"(?<!\w)" + re.escape(last) + r"\s*\(", body)):
                for p, line in places:
                    out.setdefault(p, []).append((name, line, tail))
    return out


def classify_reference(p: str) -> str:
    if is_test_path(p):
        return "tests"
    if p.startswith("tools/"):
        return "tools"
    if p.startswith("scripts/") or p.endswith((".sh", ".ps1", ".cmake")) or Path(p).name == "CMakeLists.txt":
        return "build"
    return "unattributed"


# ---- assembly ----

def ref_str(p: str, line: int) -> str:
    return f"{p}:{line}"


def load_classification() -> dict:
    return json.loads(read(CLASSIFICATION))


def citations_ok(why: str) -> list[str]:
    bad = []
    found = CITATION.findall(why)
    if not found:
        return ["no file:line citation"]
    for path, line in found:
        f = ROOT / path
        if not f.is_file():
            bad.append(f"{path}:{line} does not exist")
            continue
        with f.open("rb") as handle:
            count = sum(1 for _ in handle)
        if not 1 <= int(line) <= count:
            bad.append(f"{path}:{line} is past the end ({count} lines)")
    return bad


def build() -> tuple[dict, list[str]]:
    problems: list[str] = []
    header = parse_header(read(HEADER))
    rust = parse_rust_exports()
    dispatch = parse_dispatch()
    names = sorted(set(header["functions"]) | set(rust))
    export_set = set(names)
    for n, info in rust.items():
        if info["duplicates"]:
            problems.append(f"{n} exported more than once: {info['file']}:{info['line']} {info['duplicates']}")

    files = walk_sources()
    tree = Tree(files)
    members, roots_info = build_memberships()
    graph = JavaGraph()
    android, components = android_memberships(graph)
    for p, fs in android.items():
        members[p] |= fs
        roots_info[p] = {"manifest": ANDROID_MANIFEST, "components": sorted(f"{c['class']}{' ' + c['process'] if c['process'] else ''} ({ANDROID_MANIFEST}:{c['line']})" for c in components if graph.by_fqn.get(c["class"]) in fs)}
    file_procs: dict[str, set[str]] = {}
    for proc, fs in members.items():
        for f in fs:
            file_procs.setdefault(f, set()).add(proc)

    def path_processes(p: str) -> set[str]:
        if p in file_procs:
            return file_procs[p]
        if is_test_path(p):
            return set()
        if p.startswith("platforms/linux/scripts/") and (tree.code(p) or ("",))[0] == "python":
            return {"linux-python-services"}
        if p.startswith(("platforms/harmony/", "apps/harmony/")):
            return {"harmony"}
        if p.startswith("apps/settings-nsgo/") and p.endswith(".go"):
            return {"nsgo-settings"}
        if p.startswith("apps/desktop/"):
            return {"tauri"}
        return set()

    skip = {HEADER, TABLE_HEADER, JNI_SOURCE}
    refs = scan_references(tree, export_set, skip)

    callers: dict[str, dict[str, set[str]]] = {n: {} for n in names}
    other: dict[str, dict[str, set[str]]] = {n: {} for n in names}

    def add(name: str, proc: str, evidence: str):
        callers[name].setdefault(proc, set()).add(evidence)

    for p, hits in sorted(refs.items()):
        procs = path_processes(p)
        for name, line in hits:
            if procs:
                for proc in procs:
                    add(name, proc, ref_str(p, line))
            else:
                other[name].setdefault(classify_reference(p), set()).add(ref_str(p, line))

    # NSGo settings: method names through msime_client_call.
    for p, hits in go_dispatch_references(tree, set(dispatch["rows"])).items():
        for name, line in hits:
            if name in export_set:
                add(name, "nsgo-settings", ref_str(p, line) + " (msime_client_call method)")

    # Tauri: same Rust function as the export.
    for p, hits in tauri_rust_api(tree, rust).items():
        for name, line, function in hits:
            add(name, "tauri", ref_str(p, line) + f" (msime_host_api::{function}, which the export's body also calls)")

    # Swift function table: callers are the Swift processes that compile BackendRustClient.swift and name the entry.
    entries = table_entries()
    table_procs = sorted(proc for proc, fs in members.items() if TABLE_SWIFT in fs)
    fill = table_fill_exports()
    for proc in table_procs:
        for f in sorted(members[proc]):
            if not f.endswith(".swift") or f == TABLE_SWIFT:
                continue
            got = tree.code(f)
            if not got:
                continue
            code = got[1]
            lines = Lines(code)
            for key, exps in entries.items():
                if key.startswith("."):
                    pattern = r"(?:call|callBlocking|cancel)\(\s*\." + re.escape(key[1:]) + r"\b"
                elif key.startswith("func:"):
                    pattern = r"\bclient\s*\.\s*" + re.escape(key[5:]) + r"\s*\(" if key[5:] in ("register", "unregister") else r"\." + re.escape(key[5:]) + r"\s*\("
                else:
                    pattern = r"\bBackendRustClient\s*\.\s*install\s*\("
                for m in re.finditer(pattern, code):
                    for e in exps:
                        if e in export_set:
                            add(e, proc, ref_str(f, lines.line(m.start())) + f" (via {TABLE_HEADER})")
        # Inside BackendRustClient.swift itself: wrappers that reach entries the wrapper always uses (string_free, cancel).
        got = tree.code(TABLE_SWIFT)
        lines = Lines(got[1])
        for m in re.finditer(r"\bcancel\(\s*\.(\w+)", got[1]):
            for e in entries.get("." + m.group(1), ()):
                add(e, proc, ref_str(TABLE_SWIFT, lines.line(m.start())) + " (wrapper cancel)")
        for m in re.finditer(r"\btable\.string_free\b", got[1]):
            add(EXPORT_PREFIX + "string_free", proc, ref_str(TABLE_SWIFT, lines.line(m.start())))

    # Android: Java callers of NativeClient reach JNI entries.
    jni = parse_jni(export_set)
    wrappers = native_client_wrappers()
    jni_by_java = {e["java_method"]: e for e in jni if e["java_method"]}
    java_callers: dict[str, dict[str, set[str]]] = {e["entry"]: {} for e in jni}
    for f, code in sorted(graph.code.items()):
        if f == NATIVE_CLIENT_JAVA:
            continue
        procs = {p for p in ("android-ime", "android-main", "android-app") if f in members[p]}
        if not procs:
            continue
        lines = Lines(code)
        bare = strip_strings(code, "c")
        for m in re.finditer(r"\bNativeClient\s*(?:\.\s*(\w+)\s*\(|::\s*(\w+))", bare):
            for native in wrappers.get(m.group(1) or m.group(2), ()):
                entry = jni_by_java.get(native)
                if not entry:
                    continue
                for proc in procs:
                    java_callers[entry["entry"]].setdefault(proc, set()).add(ref_str(f, lines.line(m.start())))
    android_files = members["android-ime"] | members["android-main"] | members["android-app"]
    for f, code in sorted(graph.code.items()):
        if f != NATIVE_CLIENT_JAVA and f not in android_files and re.search(r"\bNativeClient\s*(?:\.|::)", strip_strings(code, "c")):
            problems.append(f"{f} calls NativeClient but no manifest component reaches it")
    onload = next((e for e in jni if e["entry"] == "JNI_OnLoad"), None)
    loaders = set()
    for entry in jni:
        for proc in java_callers[entry["entry"]]:
            loaders.add(proc)
    if onload:
        for proc in sorted(loaders):
            java_callers["JNI_OnLoad"].setdefault(proc, set()).add(f"{JNI_SOURCE}:{onload['line']} (runs when the process loads the JNI library)")
    # Exports the JNI library reaches outside client_jni.cpp itself (HostApiString.h's string_free and similar headers) run in every process that loads it.
    jni_library = include_closure(ANDROID_JNI_LIBRARY["roots"], ANDROID_JNI_LIBRARY["include"], {}) - {JNI_SOURCE}
    for f in sorted(jni_library):
        for name, line in refs.get(f, []):
            for proc in sorted(loaders):
                add(name, proc, ref_str(f, line) + f" (in libmsime_android.so with {JNI_SOURCE})")
    for entry in jni:
        for proc, places in java_callers[entry["entry"]].items():
            for name in entry["exports"]:
                for place in sorted(places):
                    add(name, proc, f"{place} -> {JNI_SOURCE}:{entry['line']}")

    # ---- classification ----
    cls = load_classification()
    table = cls["exports"]
    missing = [n for n in names if n[len(EXPORT_PREFIX):] not in table]
    extra = [k for k in table if EXPORT_PREFIX + k not in export_set]
    if missing:
        problems.append("not classified: " + ", ".join(missing))
    if extra:
        problems.append("classified but not an export: " + ", ".join(sorted(extra)))

    out_exports = []
    for n in names:
        short = n[len(EXPORT_PREFIX):]
        c = table.get(short, {})
        h = header["functions"].get(n)
        r = rust.get(n)
        signal = mechanical_group(short, h, dispatch)
        group = c.get("group")
        why = c.get("why", "")
        if group not in GROUPS:
            problems.append(f"{n}: group {group!r}")
        if c.get("target_kind") not in TARGET_KINDS:
            problems.append(f"{n}: target_kind {c.get('target_kind')!r}")
        if c.get("abi_group") not in ABI_GROUPS + (None,):
            problems.append(f"{n}: abi_group {c.get('abi_group')!r}")
        if not c.get("target"):
            problems.append(f"{n}: no target")
        # An export is ambiguous when the code alone does not decide it: its group differs from the mechanical signal, or the classification had to explain it. Either way the explanation must cite file:line.
        if signal is not None and signal != group and not why:
            problems.append(f"{n}: group {group} differs from the signal {signal} and has no why")
        for b in citations_ok(why) if why else []:
            problems.append(f"{n}: why {b}")
        for b in citations_ok(c["gap"]) if c.get("gap") else []:
            problems.append(f"{n}: gap {b}")
        ambiguous = bool(why) or (signal is not None and signal != group)
        procs = {p: sorted(ev) for p, ev in sorted(callers[n].items())}
        disp = dispatch["rows"].get(short) or dispatch["excluded"].get(short)
        item = {
            "name": n,
            "group": group,
            "area": c.get("area"),
            "target": c.get("target"),
            "target_kind": c.get("target_kind"),
            "abi_group": c.get("abi_group"),
            "ambiguous": ambiguous,
            "why": why or None,
            "signal_group": signal,
            "gap": c.get("gap"),
            "declared_in_header": h is not None,
            "header_line": h["line"] if h else None,
            "signature": h["signature"] if h else None,
            "exported_by_rust": r is not None,
            "rust": {"file": r["file"], "line": r["line"], "cfg": r["cfg"]} if r else None,
            "dispatch": ({"method": short, "line": disp["line"]} if disp and disp.get("row") else {"excluded": disp["excluded"], "line": disp["line"]} if disp else None),
            "caller_processes": sorted(procs),
            "no_caller": not procs,
            "callers": procs,
            "other_references": {k: sorted(v) for k, v in sorted(other[n].items())},
        }
        out_exports.append(item)

    by_name = {e["name"]: e for e in out_exports}
    sets = {}
    for proc in PROCESSES:
        sets[proc] = sorted(e["name"] for e in out_exports if proc in e["caller_processes"])
    keyboard = {}
    for name in sets["ios-keyboard"]:
        keyboard.setdefault(by_name[name]["area"], []).append(name)
    reachable_keyboard = {}
    for name in sets["ios-keyboard"]:
        places = [ev for ev in by_name[name]["callers"]["ios-keyboard"] if ev.split(" ", 1)[0].rsplit(":", 1)[0] in KEYBOARD_REACHABLE]
        if places:
            reachable_keyboard.setdefault(by_name[name]["area"], []).append(name)
    # What the keyboard extension calls today that has no libmsime_engine target: it needs a resolved or spool path, or stays an open question.
    keyboard_without_engine = sorted(n for n in sets["ios-keyboard"] if by_name[n]["target_kind"] not in ("engine", "codec"))

    android_jni = []
    for entry in jni:
        exps = entry["exports"]
        targets = [by_name[x] for x in exps]
        # In process through the engine JNI shim: the per-key groups, and v1 primitives that act on the engine state of the calling process (flush, cache release). Cold paths go to :core, where Go holds the lease.
        hot = bool(targets) and all(t["abi_group"] in ("v1", "G1", "G2", "G3", "G4", "G5") and t["target_kind"] == "engine" for t in targets)
        if not exps:
            maps = "native-only"
        elif hot:
            maps = "engine-jni-shim"
        else:
            maps = "core:" + ",".join(sorted({x[len(EXPORT_PREFIX):] for x in exps}))
        android_jni.append({
            "entry": entry["entry"],
            "line": entry["line"],
            "java_method": entry["java_method"],
            "exports": exps,
            "targets": sorted({t["target"] for t in targets}),
            "maps_to": maps,
            "java_callers": {p: sorted(v) for p, v in sorted(java_callers[entry["entry"]].items())},
        })

    totals = {
        "header_functions": len(header["functions"]),
        "header_inline_helpers": len(header["inlines"]),
        "header_types": len(header["types"]),
        "rust_no_mangle_exports": len(rust),
        "exports": len(names),
        "declared_not_exported": sorted(n for n in header["functions"] if n not in rust),
        "exported_not_declared": sorted(n for n in rust if n not in header["functions"]),
        "by_group": {g: sum(1 for e in out_exports if e["group"] == g) for g in GROUPS},
        "by_target_kind": {k: sum(1 for e in out_exports if e["target_kind"] == k) for k in TARGET_KINDS},
        "no_caller": sum(1 for e in out_exports if e["no_caller"]),
        "per_process": {p: len(sets[p]) for p in PROCESSES},
        "android_jni_entries": len(jni),
        "android_jni_maps": {k: sum(1 for j in android_jni if j["maps_to"] == k or (k == "core" and j["maps_to"].startswith("core:"))) for k in ("engine-jni-shim", "core", "native-only")},
    }
    doc = {
        "schema": SCHEMA,
        "generated_by": "scripts/gen-host-api-inventory.py",
        "classification": CLASSIFICATION,
        "sources": {"header": HEADER, "rust": RUST_SRC, "dispatch": DISPATCH_TABLE, "scan_roots": list(SCAN_ROOTS), "skipped_dirs": sorted(SKIP_DIRS)},
        "totals": totals,
        "processes": {p: roots_info.get(p, {"rule": PATH_RULES.get(p, "")}) | ({"rule": PATH_RULES[p]} if p in PATH_RULES else {}) for p in PROCESSES},
        "exports": out_exports,
        "inline_helpers": [{"name": k, "header_line": v["line"], "signature": v["signature"]} for k, v in sorted(header["inlines"].items())],
        "header_types": [{"name": k, "header_line": v} for k, v in sorted(header["types"].items())],
        "swift_function_table": {"header": TABLE_HEADER, "filled_by_msime_rust_client_linked": fill, "processes": table_procs},
        "sets": {
            "windows-tip": sets["windows-tip"],
            "windows-tip-targets": {n: by_name[n]["target"] for n in sets["windows-tip"]},
            "ios-keyboard": {k: sorted(v) for k, v in sorted(keyboard.items())},
            "ios-keyboard-without-engine-target": keyboard_without_engine,
            "ios-keyboard-reachable": {k: sorted(v) for k, v in sorted(reachable_keyboard.items())},
            "per_process": sets,
        },
        "android_jni": android_jni,
    }
    return doc, problems


PATH_RULES = {
    "linux-python-services": "Python under platforms/linux/scripts (ctypes CDLL of the host library), plus the msime-python-crash CMake target",
    "harmony": "everything under platforms/harmony and apps/harmony outside tests (client_napi.cpp is the NAPI caller)",
    "nsgo-settings": "Go under apps/settings-nsgo outside tests: direct names and dispatcher method names passed to msime_client_call",
    "tauri": "apps/desktop: direct names, plus Rust functions of msime_host_api that an export's body calls",
}


def mechanical_group(short: str, header_fn: dict | None, dispatch: dict) -> str | None:
    """What the code alone says: a session handle parameter or the dispatcher's SESSION_EXPORTS list means group A. Everything else needs judgement, so there is no signal."""
    excluded = dispatch["excluded"].get(short)
    if excluded and excluded["excluded"] == "SESSION_EXPORTS":
        return "A"
    if header_fn and header_fn["params"] and re.match(r"uint64_t\s+session\b", header_fn["params"][0]):
        return "A"
    return None


def render(doc: dict) -> str:
    return json.dumps(doc, ensure_ascii=False, indent=1, sort_keys=False) + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--check", action="store_true", help="fail when exports.json differs from a fresh generation")
    args = parser.parse_args()
    doc, problems = build()
    t = doc["totals"]
    print(f"header: {t['header_functions']} functions + {t['header_inline_helpers']} static inline helpers + {t['header_types']} type names")
    print(f"rust: {t['rust_no_mangle_exports']} #[no_mangle] exports")
    print(f"exports listed: {t['exports']} (declared but not exported: {t['declared_not_exported'] or 'none'}; exported but not declared: {t['exported_not_declared'] or 'none'})")
    print("groups: " + ", ".join(f"{g} {n}" for g, n in t["by_group"].items()) + "; targets: " + ", ".join(f"{k} {n}" for k, n in t["by_target_kind"].items()))
    print(f"no caller: {t['no_caller']}; windows-tip set: {len(doc['sets']['windows-tip'])}; ios-keyboard set: {t['per_process']['ios-keyboard']}")
    print(f"android JNI entries: {t['android_jni_entries']} ({', '.join(f'{k} {n}' for k, n in t['android_jni_maps'].items())})")
    print("per process: " + ", ".join(f"{p} {n}" for p, n in t["per_process"].items()))
    for p in problems:
        print("problem: " + p, file=sys.stderr)
    text = render(doc)
    out = ROOT / OUT
    if args.check:
        current = out.read_text(encoding="utf-8") if out.is_file() else ""
        if current != text:
            print(f"{OUT} is stale; run scripts/gen-host-api-inventory.py", file=sys.stderr)
            return 1
        return 1 if problems else 0
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(text, encoding="utf-8")
    print(f"wrote {OUT}")
    return 1 if problems else 0


if __name__ == "__main__":
    raise SystemExit(main())
