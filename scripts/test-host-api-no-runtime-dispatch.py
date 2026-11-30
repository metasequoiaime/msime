#!/usr/bin/env python3
"""P1 exit gate: key dispatch no longer runs through host-api's own `runtime.dispatch`.

P1 moves the key and session layer into crates/engine-runtime, after which crates/host-api/src/lib.rs must not mention `runtime.dispatch` at all (design 2026-11-15-nsgo-go-core.md, section 8 P1 exit condition; section 10.3 names the two places it is today: the doc comment of `dispatch_call` and the call in `dispatch_value`). A dispatch moved out of lib.rs into another host-api source file would satisfy the letter of that and miss its point, so every other non-test `.rs` file under crates/host-api/src fails too when its code (comments and string literals removed) calls `runtime.dispatch(`.

Rules, exactly:

- lib.rs: any occurrence of `runtime` `.` `dispatch`, whitespace (line breaks included) allowed around the dot, in code, comments or strings.
- Every other `.rs` file under crates/host-api/src that is not a test file: `runtime.dispatch(` on one line, spaces allowed around the dot and before the parenthesis, after comments and string and character literals are blanked. A test file is one named tests.rs, ending in _tests.rs or _test.rs, or lying under a directory named tests.

The other-file rule is deliberately one line wide: crates/host-api/src/dictionary.rs looks a code up by typing it into its own `msime_input_runtime::Runtime` and writes that call as `runtime` and `.dispatch(` on two lines. That is not the session dispatch this gate is about, and widening the rule would make it a third hit.

The dispatch body moved to engine-runtime's InputSession::dispatch in work package P1C-24, which renamed this file from scripts/check-host-api-no-runtime-dispatch.py once it passed, so run-checks.sh (which runs every scripts/test-*.py bare) enforces it.

Usage: test-host-api-no-runtime-dispatch.py [--root DIR] | --self-test. Exit 0 when clean, 1 with one `path:line: text` per hit, 2 on a usage or input error.
"""
from __future__ import annotations

import argparse
import re
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE_DIR = Path("crates/host-api/src")
LIB = SOURCE_DIR / "lib.rs"
LIB_PATTERN = re.compile(r"runtime\s*\.\s*dispatch")
CALL_PATTERN = re.compile(r"\bruntime[ \t]*\.[ \t]*dispatch[ \t]*\(")


def is_test_file(relative: Path) -> bool:
    name = relative.name
    if name == "tests.rs" or name.endswith("_tests.rs") or name.endswith("_test.rs"):
        return True
    return "tests" in relative.parts[:-1]


def blank_comments_and_literals(text: str) -> str:
    """Replace comments and string/char literal contents with spaces, keeping every newline so line numbers stay put."""
    out: list[str] = []
    i = 0
    n = len(text)

    def blank(segment: str) -> str:
        return "".join("\n" if ch == "\n" else " " for ch in segment)

    while i < n:
        ch = text[i]
        nxt = text[i + 1] if i + 1 < n else ""
        if ch == "/" and nxt == "/":
            end = text.find("\n", i)
            end = n if end < 0 else end
            out.append(blank(text[i:end]))
            i = end
            continue
        if ch == "/" and nxt == "*":
            # Rust block comments nest.
            depth = 0
            j = i
            while j < n:
                if text.startswith("/*", j):
                    depth += 1
                    j += 2
                elif text.startswith("*/", j):
                    depth -= 1
                    j += 2
                    if depth == 0:
                        break
                else:
                    j += 1
            out.append(blank(text[i:j]))
            i = j
            continue
        # Raw strings: r"..", r#".."#, br#".."#, cr#".."#.
        raw = re.match(r'(?:b|c)?r(#*)"', text[i:i + 260]) if ch in "bcr" and (i == 0 or not (text[i - 1].isalnum() or text[i - 1] == "_")) else None
        if raw:
            hashes = raw.group(1)
            start = i + raw.end()
            close = text.find('"' + hashes, start)
            end = n if close < 0 else close + 1 + len(hashes)
            out.append(text[i:start] + blank(text[start:end]))
            i = end
            continue
        if ch == '"' or (ch in "bc" and nxt == '"' and (i == 0 or not (text[i - 1].isalnum() or text[i - 1] == "_"))):
            start = i + (1 if ch == '"' else 2)
            j = start
            while j < n and text[j] != '"':
                j += 2 if text[j] == "\\" else 1
            end = min(j + 1, n)
            out.append(text[i:start] + blank(text[start:end]))
            i = end
            continue
        if ch == "'":
            # A char literal is 'x' or '\..'; anything else after a quote is a lifetime or label.
            if nxt == "\\":
                close = text.find("'", i + 3)
                if close > 0 and close - i <= 12:
                    out.append(blank(text[i:close + 1]))
                    i = close + 1
                    continue
            elif i + 2 < n and text[i + 2] == "'" and nxt != "\n":
                out.append(blank(text[i:i + 3]))
                i += 3
                continue
        out.append(ch)
        i += 1
    return "".join(out)


def line_of(text: str, offset: int) -> int:
    return text.count("\n", 0, offset) + 1


def scan(root: Path) -> list[str]:
    source_dir = root / SOURCE_DIR
    lib = root / LIB
    if not lib.is_file():
        raise FileNotFoundError(f"{LIB} not found under {root}")
    hits: list[str] = []
    lib_text = lib.read_text(encoding="utf-8")
    lib_lines = lib_text.splitlines()
    for match in LIB_PATTERN.finditer(lib_text):
        line = line_of(lib_text, match.start())
        hits.append(f"{LIB.as_posix()}:{line}: {lib_lines[line - 1].strip()[:160]}")
    for path in sorted(source_dir.rglob("*.rs")):
        relative = path.relative_to(source_dir)
        if path == lib or is_test_file(relative):
            continue
        text = path.read_text(encoding="utf-8")
        code = blank_comments_and_literals(text)
        lines = text.splitlines()
        for match in CALL_PATTERN.finditer(code):
            line = line_of(code, match.start())
            hits.append(f"{(SOURCE_DIR / relative).as_posix()}:{line}: {lines[line - 1].strip()[:160]}")
    return hits


def report(hits: list[str]) -> int:
    if hits:
        print(f"host-api still dispatches keys itself ({len(hits)} hit{'s' if len(hits) != 1 else ''}):")
        for hit in hits:
            print(f"  {hit}")
        return 1
    print("host-api: no runtime.dispatch in lib.rs and no runtime.dispatch( call in its other non-test sources")
    return 0


SELF_TEST_CASES: list[tuple[str, dict[str, str], list[str]]] = [
    (
        "today's shape: the doc comment and the call in lib.rs",
        {
            "lib.rs": "/// 调用前采样 → `runtime.dispatch`（脚本）→ 统计\nfn dispatch_call() {}\n\nfn dispatch_value() {\n    let result = session.runtime.dispatch(action).map_err(|e| e.to_string());\n}\n",
        },
        ["lib.rs:1", "lib.rs:5"],
    ),
    (
        "lib.rs counts a call split across lines and a mention in a string",
        {"lib.rs": 'fn f() {\n    session\n        .runtime\n        .dispatch(action);\n    let s = "runtime.dispatch";\n}\n'},
        ["lib.rs:3", "lib.rs:5"],
    ),
    (
        "clean lib.rs, dispatch moved into another source file",
        {"lib.rs": "fn dispatch_value() { engine.input(action) }\n", "ffi/input.rs": "fn f() {\n    let t = session.runtime.dispatch(action)?;\n}\n"},
        ["ffi/input.rs:2"],
    ),
    (
        "spaces around the dot and before the parenthesis still count",
        {"lib.rs": "fn f() {}\n", "lifecycle.rs": "fn f() { self.runtime . dispatch (a); }\n"},
        ["lifecycle.rs:1"],
    ),
    (
        "comments, nested block comments, strings, raw strings and char literals do not count outside lib.rs",
        {
            "lib.rs": "fn f() {}\n",
            "a.rs": "// runtime.dispatch(action)\n/* outer /* runtime.dispatch(x) */ still runtime.dispatch(y) */\nconst A: &str = \"runtime.dispatch(\";\nconst B: &str = r#\"runtime.dispatch(\"#;\nconst C: char = '(';\nfn g<'a>(x: &'a str) -> &'a str { x }\n/// runtime.dispatch(doc)\nconst D: &[u8] = b\"runtime.dispatch(\";\n",
        },
        [],
    ),
    (
        "test files are exempt",
        {
            "lib.rs": "fn f() {}\n",
            "tests.rs": "fn t() { session.runtime.dispatch(a); }\n",
            "ffi/session_tests.rs": "fn t() { session.runtime.dispatch(a); }\n",
            "dispatch/tests/replay.rs": "fn t() { session.runtime.dispatch(a); }\n",
        },
        [],
    ),
    (
        "a call split across lines outside lib.rs is not this gate's business (dictionary.rs code lookup)",
        {"lib.rs": "fn f() {}\n", "dictionary.rs": "fn lookup() {\n    let t = runtime\n        .dispatch(action)\n        .unwrap();\n}\n"},
        [],
    ),
    (
        "a lifetime before the call does not hide it",
        {"lib.rs": "fn f() {}\n", "b.rs": "fn g<'a>(s: &'a mut S) { s.runtime.dispatch(x); }\n"},
        ["b.rs:1"],
    ),
    (
        "escaped quote characters and a string ending in a backslash do not swallow the code after them",
        {"lib.rs": "fn f() {}\n", "d.rs": "const Q: char = '\\''; const S: &str = \"\\\\\"; fn g(s: &mut S) { s.runtime.dispatch(x); }\n"},
        ["d.rs:1"],
    ),
    (
        "other identifiers ending in runtime are not the call",
        {"lib.rs": "fn f() {}\n", "c.rs": "fn g() { input_runtime.dispatch(x); script_runtime_dispatch(y); }\n"},
        [],
    ),
]


def self_test() -> int:
    failures = 0
    for name, files, expected in SELF_TEST_CASES:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for relative, content in files.items():
                path = root / SOURCE_DIR / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding="utf-8")
            hits = scan(root)
        got = [hit.split(": ", 1)[0].removeprefix(SOURCE_DIR.as_posix() + "/") for hit in hits]
        if got != expected:
            failures += 1
            print(f"FAIL {name}: expected {expected}, got {got}")
        else:
            print(f"ok   {name}")
    with tempfile.TemporaryDirectory() as directory:
        try:
            scan(Path(directory))
        except FileNotFoundError:
            print("ok   a tree without lib.rs is an input error, not a pass")
        else:
            failures += 1
            print("FAIL a tree without lib.rs passed")
    if failures:
        print(f"self-test: {failures} case(s) failed")
        return 1
    print(f"self-test: {len(SELF_TEST_CASES) + 1} cases passed")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--root", type=Path, default=ROOT, help="repository root to scan (default: this checkout)")
    parser.add_argument("--self-test", action="store_true", help="run the scanner on built-in fixtures")
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    try:
        hits = scan(args.root.resolve())
    except (FileNotFoundError, UnicodeDecodeError) as error:
        print(f"test-host-api-no-runtime-dispatch: {error}", file=sys.stderr)
        return 2
    return report(hits)


if __name__ == "__main__":
    sys.exit(main())
