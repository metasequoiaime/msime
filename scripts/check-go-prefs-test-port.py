#!/usr/bin/env python3
"""Coverage of the Go port of the client-core preference tests: which Rust #[test] functions have a Go test that says it ports them.

The Rust side is a fixed inventory, every #[test] fn of these files (paths relative to crates/client-core/src):

- preferences/tests.rs, preferences/patch_tests.rs, preferences/spelling_editor_tests.rs, preferences/reporting_authority.rs;
- preferences.rs, only inside its `mod quick_symbols_tests { ... }` block;
- ../tests/candidate_english_font.rs, ../tests/candidate_font_weight.rs, ../tests/candidate_page_number.rs, ../tests/editable_shift_focus.rs, ../tests/next_word_prediction.rs, ../tests/voice_toggle_hotkey.rs (the integration tests beside src, so their paths start with ../tests/).

A Rust test is a line that is exactly `#[test]` (after indentation), followed by any further attribute lines (#[...]), comments or blank lines, and then its `fn name(` line; the test's line is the fn line. A #[test] not followed by a fn, a function name that occurs twice in one file, a missing file or a missing quick_symbols_tests module is an input error, so a renamed file or module can never make the inventory silently smaller.

The Go side is every marker line in core/prefs/**/*_test.go (build tags are not evaluated, so markers under the prefsport tag count): a line that is exactly `// rust: <file>::<fn>` after indentation, with <file> one of the inventory files as written above. A marker naming a file or function that is not in the inventory is always a failure, in every mode; so is a `// rust:` line that is not of that form.

Modes:

- --report lists, per file, the Rust tests and how many markers each has, then the totals. It fails only on bad markers.
- --range <file>:<start>-<end> fails unless every Rust test of <file> whose fn line is within start..end (inclusive) has exactly one marker.
- --full fails unless every Rust test of the inventory has exactly one marker.
- --self-test runs all of this on synthetic trees.

--root DIR checks another checkout (default: this one). Exit 0 when the check passes, 1 when it fails (one line per finding), 2 on a usage or input error.
"""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
RUST_SRC = Path("crates/client-core/src")
GO_ROOT = Path("core/prefs")
WHOLE_FILES = (
    "preferences/tests.rs",
    "preferences/patch_tests.rs",
    "preferences/spelling_editor_tests.rs",
    "preferences/reporting_authority.rs",
    "../tests/candidate_english_font.rs",
    "../tests/candidate_font_weight.rs",
    "../tests/candidate_page_number.rs",
    "../tests/editable_shift_focus.rs",
    "../tests/next_word_prediction.rs",
    "../tests/voice_toggle_hotkey.rs",
)
MODULE_FILE = "preferences.rs"
MODULE_NAME = "quick_symbols_tests"
INVENTORY_FILES = (MODULE_FILE,) + WHOLE_FILES

TEST_ATTRIBUTE = re.compile(r"^\s*#\[test\]\s*$")
FN_LINE = re.compile(r"^\s*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?fn\s+([A-Za-z_][A-Za-z0-9_]*)\s*[(<]")
SKIPPABLE = re.compile(r"^\s*(?:#\[.*\]\s*|//.*|)$")
MODULE_LINE = re.compile(r"^\s*(?:pub(?:\([^)]*\))?\s+)?mod\s+" + MODULE_NAME + r"\s*\{")
MARKER_START = re.compile(r"^\s*// rust:")
MARKER = re.compile(r"^\s*// rust: (\S+)::([A-Za-z_][A-Za-z0-9_]*)\s*$")


class InputError(Exception):
    pass


@dataclass
class RustTest:
    file: str
    name: str
    line: int


@dataclass
class Marker:
    path: str  # relative to the root
    line: int
    file: str
    name: str


@dataclass
class Findings:
    failures: list[str] = field(default_factory=list)


def module_span(lines: list[str], path: str) -> tuple[int, int]:
    """Returns the 0-based line range [start, end] of `mod quick_symbols_tests { ... }`, matching braces outside comments, strings and character literals."""
    start = next((i for i, line in enumerate(lines) if MODULE_LINE.match(line)), None)
    if start is None:
        raise InputError(f"{path}: no `mod {MODULE_NAME} {{` block")
    depth = 0
    in_block_comment = 0
    for index in range(start, len(lines)):
        text = lines[index]
        i = 0
        while i < len(text):
            ch = text[i]
            two = text[i : i + 2]
            if in_block_comment:
                if two == "*/":
                    in_block_comment -= 1
                    i += 2
                elif two == "/*":
                    in_block_comment += 1
                    i += 2
                else:
                    i += 1
                continue
            if two == "//":
                break
            if two == "/*":
                in_block_comment += 1
                i += 2
                continue
            if ch == '"':
                i += 1
                while i < len(text) and text[i] != '"':
                    i += 2 if text[i] == "\\" else 1
                i += 1
                continue
            if ch == "'":
                # A character literal ('{', '\n', '\u{7b}'); a lifetime ('a) has no closing quote right after.
                literal = re.match(r"'(?:\\u\{[0-9A-Fa-f]+\}|\\.|[^\\'])'", text[i:])
                if literal:
                    i += literal.end()
                    continue
            if ch == "{":
                depth += 1
            elif ch == "}":
                depth -= 1
                if depth == 0:
                    return start, index
            i += 1
    raise InputError(f"{path}: `mod {MODULE_NAME}` is not closed")


def rust_tests_in(lines: list[str], path: str, file: str, first: int, last: int) -> list[RustTest]:
    tests: list[RustTest] = []
    index = first
    while index <= last:
        if not TEST_ATTRIBUTE.match(lines[index]):
            index += 1
            continue
        attribute_line = index
        index += 1
        while index <= last and not FN_LINE.match(lines[index]):
            if not SKIPPABLE.match(lines[index]):
                raise InputError(f"{path}:{attribute_line + 1}: #[test] is not followed by a fn")
            index += 1
        if index > last:
            raise InputError(f"{path}:{attribute_line + 1}: #[test] is not followed by a fn")
        tests.append(RustTest(file, FN_LINE.match(lines[index]).group(1), index + 1))
        index += 1
    return tests


def rust_inventory(root: Path) -> list[RustTest]:
    tests: list[RustTest] = []
    for file in INVENTORY_FILES:
        path = root / RUST_SRC / file
        display = str(RUST_SRC / file)
        if not path.is_file():
            raise InputError(f"{display}: missing")
        lines = path.read_text(encoding="utf-8").split("\n")
        if file == MODULE_FILE:
            first, last = module_span(lines, display)
        else:
            first, last = 0, len(lines) - 1
        found = rust_tests_in(lines, display, file, first, last)
        seen: dict[str, int] = {}
        for test in found:
            if test.name in seen:
                raise InputError(f"{display}:{test.line}: fn {test.name} also at line {seen[test.name]}, so a marker would be ambiguous")
            seen[test.name] = test.line
        tests.extend(found)
    return tests


def go_markers(root: Path, findings: Findings) -> list[Marker]:
    go_root = root / GO_ROOT
    if not go_root.is_dir():
        raise InputError(f"{GO_ROOT}: missing")
    markers: list[Marker] = []
    for path in sorted(go_root.rglob("*_test.go")):
        relative = path.relative_to(root).as_posix()
        for number, line in enumerate(path.read_text(encoding="utf-8").split("\n"), start=1):
            if not MARKER_START.match(line):
                continue
            match = MARKER.match(line)
            if not match:
                findings.failures.append(f"{relative}:{number}: malformed marker {line.strip()!r}, want `// rust: <file>::<fn>`")
                continue
            markers.append(Marker(relative, number, match.group(1), match.group(2)))
    return markers


def count_markers(tests: list[RustTest], markers: list[Marker], findings: Findings) -> dict[tuple[str, str], list[Marker]]:
    by_test: dict[tuple[str, str], list[Marker]] = {(test.file, test.name): [] for test in tests}
    for marker in markers:
        key = (marker.file, marker.name)
        if key not in by_test:
            if marker.file not in INVENTORY_FILES:
                findings.failures.append(f"{marker.path}:{marker.line}: marker names {marker.file}, which is not an inventory file")
            else:
                findings.failures.append(f"{marker.path}:{marker.line}: marker names {marker.file}::{marker.name}, which is no Rust test")
            continue
        by_test[key].append(marker)
    return by_test


def require_exactly_once(tests: list[RustTest], by_test: dict[tuple[str, str], list[Marker]], findings: Findings) -> None:
    for test in tests:
        found = by_test[(test.file, test.name)]
        if not found:
            findings.failures.append(f"{RUST_SRC / test.file}:{test.line}: {test.name} has no marker")
        elif len(found) > 1:
            places = ", ".join(f"{marker.path}:{marker.line}" for marker in found)
            findings.failures.append(f"{RUST_SRC / test.file}:{test.line}: {test.name} has {len(found)} markers ({places})")


def parse_range(text: str) -> tuple[str, int, int]:
    match = re.fullmatch(r"(.+):(\d+)-(\d+)", text)
    if not match:
        raise InputError(f"--range {text!r}: want <file>:<start>-<end>")
    file, start, end = match.group(1), int(match.group(2)), int(match.group(3))
    if file not in INVENTORY_FILES:
        raise InputError(f"--range {text!r}: {file} is not an inventory file ({', '.join(INVENTORY_FILES)})")
    if start < 1 or end < start:
        raise InputError(f"--range {text!r}: want 1 <= start <= end")
    return file, start, end


def run(root: Path, mode: str, range_spec: str | None, out) -> int:
    """Runs one mode and returns the exit code; findings go to out."""
    try:
        tests = rust_inventory(root)
        findings = Findings()
        markers = go_markers(root, findings)
        selected = tests
        if mode == "range":
            file, start, end = parse_range(range_spec or "")
            selected = [test for test in tests if test.file == file and start <= test.line <= end]
    except InputError as error:
        print(f"check-go-prefs-test-port: {error}", file=out)
        return 2
    by_test = count_markers(tests, markers, findings)
    if mode == "report":
        for file in INVENTORY_FILES:
            in_file = [test for test in tests if test.file == file]
            marked = sum(1 for test in in_file if by_test[(test.file, test.name)])
            print(f"{RUST_SRC / file}: {marked} of {len(in_file)} ported", file=out)
            for test in in_file:
                count = len(by_test[(test.file, test.name)])
                state = "ported" if count == 1 else ("unported" if count == 0 else f"{count} markers")
                print(f"  {test.line}: {test.name}: {state}", file=out)
        ported = sum(1 for test in tests if by_test[(test.file, test.name)])
        print(f"total: {ported} of {len(tests)} Rust tests ported, {len(markers)} markers", file=out)
    elif mode in ("range", "full"):
        require_exactly_once(selected, by_test, findings)
        if not findings.failures:
            print(f"check-go-prefs-test-port: {len(selected)} Rust tests, each with exactly one marker", file=out)
    for failure in findings.failures:
        print(failure, file=out)
    return 1 if findings.failures else 0


# ---- self-test ----


SELF_TEST_RUST = {
    "preferences/tests.rs": "use super::*;\n\n#[test]\nfn alpha() {}\n\n#[test]\n#[cfg(unix)]\n// a comment\nfn beta() {\n    let brace = '{';\n}\n\n#[test]\npub fn gamma() {}\n",
    "preferences/patch_tests.rs": "#[test]\nfn patch_one() {}\n",
    "preferences/spelling_editor_tests.rs": "#[test]\nfn spelling() {}\n",
    "preferences/reporting_authority.rs": "fn helper() {}\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn authority() {}\n}\n",
    "preferences.rs": "#[cfg(test)]\nmod tests;\n#[test]\nfn outside_the_module() {}\n#[cfg(test)]\nmod quick_symbols_tests {\n    const OPEN: char = '{';\n    // } in a comment\n    const TEXT: &str = \"}}\";\n    #[test]\n    fn symbols() {}\n}\n#[test]\nfn after_the_module() {}\n",
    "../tests/candidate_english_font.rs": "#[test]\nfn english_font() {}\n",
    "../tests/candidate_font_weight.rs": "#[test]\nfn font_weight() {}\n",
    "../tests/candidate_page_number.rs": "#[test]\nfn page_number() {}\n",
    "../tests/editable_shift_focus.rs": "#[test]\nfn shift_focus() {}\n",
    "../tests/next_word_prediction.rs": "#[test]\nfn prediction() {}\n",
    "../tests/voice_toggle_hotkey.rs": "#[test]\nfn voice_hotkey() {}\n",
}

ALL_MARKERS = "\n".join(
    [
        "// rust: preferences/tests.rs::alpha",
        "// rust: preferences/tests.rs::beta",
        "// rust: preferences/tests.rs::gamma",
        "// rust: preferences/patch_tests.rs::patch_one",
        "// rust: preferences/spelling_editor_tests.rs::spelling",
        "// rust: preferences/reporting_authority.rs::authority",
        "// rust: preferences.rs::symbols",
        "// rust: ../tests/candidate_english_font.rs::english_font",
        "// rust: ../tests/candidate_font_weight.rs::font_weight",
        "// rust: ../tests/candidate_page_number.rs::page_number",
        "// rust: ../tests/editable_shift_focus.rs::shift_focus",
        "// rust: ../tests/next_word_prediction.rs::prediction",
        "// rust: ../tests/voice_toggle_hotkey.rs::voice_hotkey",
    ]
)


def build_tree(base: Path, rust: dict[str, str], go: dict[str, str]) -> None:
    for file, text in rust.items():
        path = (base / RUST_SRC / file).resolve()
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
    (base / GO_ROOT).mkdir(parents=True, exist_ok=True)
    for file, text in go.items():
        path = base / GO_ROOT / file
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")


def go_file(markers: str) -> str:
    return "//go:build prefsport\n\npackage prefs\n\nimport \"testing\"\n\n" + markers + "\nfunc TestPortX(t *testing.T) {}\n"


def self_test_cases() -> list[tuple[str, dict[str, str], dict[str, str], str, str | None, int, str]]:
    """(name, rust overrides, go files, mode, range, expected exit, text the output must contain)."""
    rust = dict(SELF_TEST_RUST)
    without_module = dict(rust, **{"preferences.rs": "#[test]\nfn symbols() {}\n"})
    dangling_attribute = dict(rust, **{"preferences/patch_tests.rs": "#[test]\nconst X: u8 = 1;\n"})
    duplicate_names = dict(rust, **{"preferences/patch_tests.rs": "mod a {\n#[test]\nfn same() {}\n}\nmod b {\n#[test]\nfn same() {}\n}\n"})
    missing_file = {key: value for key, value in rust.items() if key != "../tests/voice_toggle_hotkey.rs"}
    return [
        ("report, no markers", rust, {}, "report", None, 0, "total: 0 of 13 Rust tests ported, 0 markers"),
        ("report counts the module test only", rust, {"a_test.go": go_file("// rust: preferences.rs::symbols")}, "report", None, 0, "crates/client-core/src/preferences.rs: 1 of 1 ported"),
        ("report fails on a marker naming no test", rust, {"a_test.go": go_file("// rust: preferences/tests.rs::delta")}, "report", None, 1, "which is no Rust test"),
        ("a test outside the module is not in the inventory", rust, {"a_test.go": go_file("// rust: preferences.rs::outside_the_module")}, "report", None, 1, "which is no Rust test"),
        ("report fails on a file outside the inventory", rust, {"a_test.go": go_file("// rust: preferences/candidate_color.rs::x")}, "report", None, 1, "not an inventory file"),
        ("report fails on a malformed marker", rust, {"a_test.go": go_file("// rust: preferences/tests.rs alpha")}, "report", None, 1, "malformed marker"),
        ("full passes with one marker each", rust, {"a_test.go": go_file(ALL_MARKERS)}, "full", None, 0, "13 Rust tests, each with exactly one marker"),
        ("markers in nested directories count", rust, {"sub/dir/a_test.go": go_file(ALL_MARKERS)}, "full", None, 0, "exactly one marker"),
        ("non-test files do not count", rust, {"a.go": go_file(ALL_MARKERS)}, "full", None, 1, "alpha has no marker"),
        ("full fails on a missing marker", rust, {"a_test.go": go_file(ALL_MARKERS.replace("// rust: preferences/tests.rs::gamma\n", ""))}, "full", None, 1, "gamma has no marker"),
        ("full fails on a duplicate marker", rust, {"a_test.go": go_file(ALL_MARKERS), "b_test.go": go_file("// rust: preferences/tests.rs::beta")}, "full", None, 1, "beta has 2 markers"),
        ("range covers fn lines only", rust, {"a_test.go": go_file("// rust: preferences/tests.rs::alpha")}, "range", "preferences/tests.rs:1-8", 0, "1 Rust tests"),
        ("range includes the fn line of beta", rust, {"a_test.go": go_file("// rust: preferences/tests.rs::alpha")}, "range", "preferences/tests.rs:1-9", 1, "beta has no marker"),
        ("range ignores other files", rust, {"a_test.go": go_file("// rust: preferences/tests.rs::gamma")}, "range", "preferences/tests.rs:10-14", 0, "1 Rust tests"),
        ("range still fails on a bad marker", rust, {"a_test.go": go_file("// rust: preferences/tests.rs::gamma\n// rust: preferences/tests.rs::nothing")}, "range", "preferences/tests.rs:10-14", 1, "which is no Rust test"),
        ("range on an unknown file", rust, {}, "range", "preferences/other.rs:1-9", 2, "not an inventory file"),
        ("range with a bad span", rust, {}, "range", "preferences/tests.rs:9-1", 2, "start <= end"),
        ("range on the module file", rust, {"a_test.go": go_file("// rust: preferences.rs::symbols")}, "range", "preferences.rs:1-100", 0, "1 Rust tests"),
        ("the module must exist", without_module, {}, "report", None, 2, "no `mod quick_symbols_tests {` block"),
        ("a #[test] without fn", dangling_attribute, {}, "report", None, 2, "is not followed by a fn"),
        ("duplicate fn names", duplicate_names, {}, "report", None, 2, "would be ambiguous"),
        ("a missing inventory file", missing_file, {}, "report", None, 2, "voice_toggle_hotkey.rs: missing"),
    ]


def self_test() -> int:
    failures = 0
    cases = self_test_cases()
    with tempfile.TemporaryDirectory(prefix="check-go-prefs-test-port-") as tmp:
        for index, (name, rust, go, mode, range_spec, expected, needle) in enumerate(cases):
            base = Path(tmp) / f"case{index}" / "repo"
            build_tree(base, rust, go)

            class Capture:
                def __init__(self) -> None:
                    self.text = ""

                def write(self, value: str) -> None:
                    self.text += value

            capture = Capture()
            got = run(base, mode, range_spec, capture)
            if got != expected or needle not in capture.text:
                failures += 1
                print(f"self-test FAIL: {name}: expected exit {expected} with {needle!r}, got {got}:\n{capture.text}")
        # The command line end to end, so the exit codes are what a verify list sees.
        base = Path(tmp) / "cli" / "repo"
        build_tree(base, SELF_TEST_RUST, {"a_test.go": go_file(ALL_MARKERS)})
        script = str(Path(__file__).resolve())
        for arguments, expected in ((["--full"], 0), (["--report"], 0), (["--range", "preferences/tests.rs:1-100"], 0), (["--range", "nonsense"], 2), ([], 2), (["--full", "--report"], 2)):
            result = subprocess.run([sys.executable, "-I", script, "--root", str(base), *arguments], capture_output=True, text=True, timeout=30)
            if result.returncode != expected:
                failures += 1
                print(f"self-test FAIL: cli {arguments}: expected exit {expected}, got {result.returncode}: {result.stdout}{result.stderr}")
    total = len(cases) + 6
    if failures:
        print(f"self-test: {failures} of {total} case(s) failed")
        return 1
    print(f"self-test: {total} cases passed")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", type=Path, default=ROOT, help="repository root (default: this checkout)")
    modes = parser.add_mutually_exclusive_group(required=True)
    modes.add_argument("--report", action="store_true", help="list every Rust test and its markers")
    modes.add_argument("--range", metavar="FILE:START-END", help="every Rust test of FILE whose fn line is in START..END has exactly one marker")
    modes.add_argument("--full", action="store_true", help="every Rust test has exactly one marker")
    modes.add_argument("--self-test", action="store_true", help="run the checks on synthetic trees")
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    if not args.root.is_dir():
        print(f"check-go-prefs-test-port: --root {args.root} is not a directory")
        return 2
    mode = "report" if args.report else ("full" if args.full else "range")
    return run(args.root.resolve(), mode, args.range, sys.stdout)


if __name__ == "__main__":
    sys.exit(main())
