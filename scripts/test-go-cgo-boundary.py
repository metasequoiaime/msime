#!/usr/bin/env python3
"""Gate: cgo appears only at the boundary the design allows.

Design 2026-11-15-nsgo-go-core.md section 3.2: core/cabi and engine-go's cgo variant are the only places allowed to `import "C"`; every other package must build with CGO_ENABLED=0 and with cgo alike.

Rules, exactly:

- Under core/, cmd/ and apps/settings-nsgo/: a .go file fails when it imports "C" or carries a `//export` directive (a line comment that starts its line and reads `//export` followed by a space, a tab or the end of the line), unless it lies under core/cabi/.
- Under crates/engine-capi/go/ (engine-go, module msime/engine-go): a .go file fails when it imports "C" or carries a `//export` directive, unless its name matches load_cgo*.go, the cgo variant (load_cgo.go and its test file).
- Every .go file counts, test files included; directories named testdata or vendor are skipped; build constraints are not evaluated, so an import under any build tag counts.
- Imports are read from the Go source: the package clause, then every import declaration, single or grouped, with or without a package name, with interpreted or raw string paths, with comments anywhere. `import "C"` inside a comment or a string literal does not count, and neither does `//export` inside a block comment (the cgo preamble) or a string.
- ALLOWLIST names the files that may import "C" outside those places for a recorded reason. An allowlisted file that no longer imports "C", or no longer exists, fails the gate too, so the entry leaves with the code. The allowlist covers import "C" only, never `//export`.
- The four scanned roots must exist, so a renamed root cannot make the gate pass by scanning nothing.

The Go import parser is shared with scripts/test-go-no-sqlite.py by copy, because each gate runs as one file under python3 -I; both self-tests exercise it.

Usage: test-go-cgo-boundary.py [--root DIR] | --self-test. Exit 0 when clean, 1 with one `path:line: ...` per hit, 2 on a usage or input error (a missing root or a .go file that cannot be parsed).
"""
from __future__ import annotations

import argparse
import fnmatch
import os
import re
import subprocess
import sys
import tempfile
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BOUNDARY_ROOTS = ("core", "cmd", "apps/settings-nsgo")
BOUNDARY_ALLOWED_PREFIX = "core/cabi/"
ENGINE_GO_ROOT = "crates/engine-capi/go"
ENGINE_GO_CGO_PATTERN = "load_cgo*.go"
SKIPPED_DIRS = frozenset({"testdata", "vendor"})
EXPORT_DIRECTIVE = re.compile(r"//export(?:[ \t]|$)")

# path -> reason. Each entry may import "C" until the reason is gone; the gate fails once the file stops importing it.
ALLOWLIST = {
    "apps/settings-nsgo/internal/rust/transport_ios.go": 'the iOS transport calls msime_client_call through cgo (its import "C" at line 14) until design section 6 step S3 replaces it with the in-process core',
}


# ---- Go source reading (kept identical in test-go-no-sqlite.py) ----


class GoParseError(Exception):
    def __init__(self, line: int, message: str) -> None:
        super().__init__(message)
        self.line = line
        self.message = message


@dataclass
class Token:
    kind: str  # "ident", "string", "punct"
    value: str
    line: int


@dataclass
class LineComment:
    text: str
    line: int
    starts_line: bool  # only whitespace precedes it on its line


@dataclass
class GoFile:
    imports: list[tuple[str, int]]  # (path, line)
    line_comments: list[LineComment]


SIMPLE_ESCAPES = {"a": "\a", "b": "\b", "f": "\f", "n": "\n", "r": "\r", "t": "\t", "v": "\v", "\\": "\\", "'": "'", '"': '"'}


def decode_interpreted(body: str, line: int) -> str:
    out: list[str] = []
    i = 0
    while i < len(body):
        ch = body[i]
        if ch != "\\":
            out.append(ch)
            i += 1
            continue
        if i + 1 >= len(body):
            raise GoParseError(line, "dangling backslash in string literal")
        esc = body[i + 1]
        if esc in SIMPLE_ESCAPES:
            out.append(SIMPLE_ESCAPES[esc])
            i += 2
        elif esc in "xuU":
            width = {"x": 2, "u": 4, "U": 8}[esc]
            digits = body[i + 2 : i + 2 + width]
            if len(digits) != width or any(c not in "0123456789abcdefABCDEF" for c in digits):
                raise GoParseError(line, f"bad \\{esc} escape in string literal")
            out.append(chr(int(digits, 16)))
            i += 2 + width
        elif esc in "01234567":
            digits = body[i + 1 : i + 4]
            if len(digits) != 3 or any(c not in "01234567" for c in digits):
                raise GoParseError(line, "bad octal escape in string literal")
            out.append(chr(int(digits, 8)))
            i += 4
        else:
            raise GoParseError(line, f"unknown escape \\{esc} in string literal")
    return "".join(out)


def is_ident_char(ch: str) -> bool:
    return ch == "_" or ch.isalnum() or ord(ch) > 127


def tokenize(text: str) -> tuple[list[Token], list[LineComment]]:
    tokens: list[Token] = []
    comments: list[LineComment] = []
    i = 0
    n = len(text)
    line = 1
    line_has_code = False
    while i < n:
        ch = text[i]
        nxt = text[i + 1] if i + 1 < n else ""
        if ch == "\n":
            line += 1
            line_has_code = False
            i += 1
        elif ch in " \t\r\ufeff":
            i += 1
        elif ch == "/" and nxt == "/":
            end = text.find("\n", i)
            end = n if end < 0 else end
            comments.append(LineComment(text[i:end], line, not line_has_code))
            i = end
        elif ch == "/" and nxt == "*":
            end = text.find("*/", i + 2)
            if end < 0:
                raise GoParseError(line, "unterminated block comment")
            line += text.count("\n", i, end)
            line_has_code = True
            i = end + 2
        elif ch == '"':
            j = i + 1
            while j < n and text[j] != '"':
                if text[j] == "\n":
                    raise GoParseError(line, "newline in string literal")
                j += 2 if text[j] == "\\" else 1
            if j >= n:
                raise GoParseError(line, "unterminated string literal")
            tokens.append(Token("string", decode_interpreted(text[i + 1 : j], line), line))
            line_has_code = True
            i = j + 1
        elif ch == "`":
            end = text.find("`", i + 1)
            if end < 0:
                raise GoParseError(line, "unterminated raw string literal")
            # Carriage returns are discarded from raw string values (Go spec, string literals).
            tokens.append(Token("string", text[i + 1 : end].replace("\r", ""), line))
            line += text.count("\n", i, end)
            line_has_code = True
            i = end + 1
        elif ch == "'":
            j = i + 1
            while j < n and text[j] != "'":
                if text[j] == "\n":
                    raise GoParseError(line, "newline in rune literal")
                j += 2 if text[j] == "\\" else 1
            if j >= n:
                raise GoParseError(line, "unterminated rune literal")
            tokens.append(Token("punct", "rune", line))
            line_has_code = True
            i = j + 1
        elif is_ident_char(ch):
            j = i + 1
            while j < n and is_ident_char(text[j]):
                j += 1
            tokens.append(Token("ident", text[i:j], line))
            line_has_code = True
            i = j
        else:
            tokens.append(Token("punct", ch, line))
            line_has_code = True
            i += 1
    return tokens, comments


def parse_go(text: str) -> GoFile:
    """Read the package clause and every import declaration of a Go source file."""
    tokens, comments = tokenize(text)
    pos = 0

    def peek() -> Token | None:
        return tokens[pos] if pos < len(tokens) else None

    def skip_semicolons() -> None:
        nonlocal pos
        while pos < len(tokens) and tokens[pos].kind == "punct" and tokens[pos].value == ";":
            pos += 1

    first = peek()
    if first is None or first.kind != "ident" or first.value != "package":
        raise GoParseError(first.line if first else 1, "missing package clause")
    name = tokens[pos + 1] if pos + 1 < len(tokens) else None
    if name is None or name.kind != "ident":
        raise GoParseError(first.line, "missing package name")
    pos += 2

    imports: list[tuple[str, int]] = []

    def import_spec() -> None:
        nonlocal pos
        tok = peek()
        if tok is not None and (tok.kind == "ident" or (tok.kind == "punct" and tok.value == ".")):
            pos += 1
            tok = peek()
        if tok is None or tok.kind != "string":
            raise GoParseError(tok.line if tok else tokens[-1].line, "import spec without a path")
        imports.append((tok.value, tok.line))
        pos += 1

    while True:
        skip_semicolons()
        tok = peek()
        if tok is None or tok.kind != "ident" or tok.value != "import":
            break
        pos += 1
        tok = peek()
        if tok is not None and tok.kind == "punct" and tok.value == "(":
            pos += 1
            while True:
                skip_semicolons()
                tok = peek()
                if tok is None:
                    raise GoParseError(tokens[-1].line, "unterminated import group")
                if tok.kind == "punct" and tok.value == ")":
                    pos += 1
                    break
                import_spec()
        else:
            import_spec()
    return GoFile(imports, comments)


def go_files(root: Path, top: str) -> list[str]:
    """Relative posix paths of the .go files under root/top, skipping testdata and vendor directories."""
    found: list[str] = []
    for dirpath, dirnames, filenames in os.walk(root / top):
        dirnames[:] = sorted(d for d in dirnames if d not in SKIPPED_DIRS)
        for filename in sorted(filenames):
            if filename.endswith(".go"):
                found.append((Path(dirpath) / filename).relative_to(root).as_posix())
    return found


# ---- the gate ----


def cgo_findings(rel: str, parsed: GoFile) -> list[tuple[int, str]]:
    findings = [(line, 'imports "C"') for path, line in parsed.imports if path == "C"]
    findings += [(c.line, "carries a //export directive") for c in parsed.line_comments if c.starts_line and EXPORT_DIRECTIVE.match(c.text)]
    return findings


def scan(root: Path) -> tuple[list[str], list[str]]:
    """Return (violations, errors), each a list of `path:line: message` strings."""
    violations: list[str] = []
    errors: list[str] = []
    imports_c: set[str] = set()
    for top in BOUNDARY_ROOTS + (ENGINE_GO_ROOT,):
        if not (root / top).is_dir():
            errors.append(f"{top}: scanned root directory is missing")
            continue
        for rel in go_files(root, top):
            try:
                parsed = parse_go((root / rel).read_text(encoding="utf-8"))
            except UnicodeDecodeError:
                errors.append(f"{rel}:1: cannot parse: not UTF-8")
                continue
            except GoParseError as err:
                errors.append(f"{rel}:{err.line}: cannot parse: {err.message}")
                continue
            if top == ENGINE_GO_ROOT:
                if fnmatch.fnmatchcase(Path(rel).name, ENGINE_GO_CGO_PATTERN):
                    continue
                where = f"engine-go allows cgo only in its cgo variant {ENGINE_GO_ROOT}/{ENGINE_GO_CGO_PATTERN}"
            else:
                if rel.startswith(BOUNDARY_ALLOWED_PREFIX):
                    continue
                where = f"cgo is allowed only under {BOUNDARY_ALLOWED_PREFIX} and in engine-go's cgo variant (design section 3.2)"
            for line, what in cgo_findings(rel, parsed):
                if what == 'imports "C"' and rel in ALLOWLIST:
                    imports_c.add(rel)
                    continue
                violations.append(f"{rel}:{line}: {what}; {where}")
    for rel, reason in sorted(ALLOWLIST.items()):
        if rel not in imports_c and not any(e.startswith(f"{rel}:") for e in errors):
            state = "no longer imports \"C\"" if (root / rel).is_file() else "no longer exists"
            violations.append(f"{rel}:1: allowlisted for cgo ({reason}) but {state}; remove its entry from ALLOWLIST in scripts/test-go-cgo-boundary.py")
    return violations, errors


def report(violations: list[str], errors: list[str]) -> int:
    for line in errors + violations:
        print(line)
    if errors:
        return 2
    if violations:
        print(f"test-go-cgo-boundary: {len(violations)} violation(s)")
        return 1
    print("test-go-cgo-boundary: ok")
    return 0


# ---- self-test ----

CLEAN = 'package x\n\nimport "fmt"\n\nfunc F() { fmt.Println() }\n'
CGO = 'package x\n\n/*\n#include <stdlib.h>\n*/\nimport "C"\n\n//export F\nfunc F() {}\n'
TRANSPORT = "apps/settings-nsgo/internal/rust/transport_ios.go"

# (name, files, expected exit). A value of None removes a file from the base tree.
SELF_TEST_CASES: list[tuple[str, dict[str, str | None], int]] = [
    ("clean tree with the allowlisted transport", {}, 0),
    ("core/cabi may import C and export", {"core/cabi/cabi.go": CGO, "core/cabi/sub/x_test.go": CGO}, 0),
    ("engine-go cgo variant", {f"{ENGINE_GO_ROOT}/load_cgo.go": CGO, f"{ENGINE_GO_ROOT}/load_cgo_test.go": CGO}, 0),
    ("C and //export only in comments and strings", {"core/a/a.go": 'package a\n\n// import "C"\n/*\n//export F\nimport "C"\n*/\nimport "fmt"\n\nvar s = "C"\nvar r = `\n//export G\n`\n\nfunc F() { fmt.Println(s, r) } //export F\n// //export H\n//exported is a word\n'}, 0),
    ("testdata and vendor are skipped", {"core/a/testdata/x.go": CGO, "apps/settings-nsgo/vendor/m/x.go": CGO, f"{ENGINE_GO_ROOT}/testdata/x.go": CGO}, 0),
    ("outside the scanned roots", {"apps/other/x.go": CGO, "crates/other/go/x.go": CGO}, 0),
    ("import C in core", {"core/a/a.go": 'package a\n\nimport "C"\n'}, 1),
    ("import C in cmd, grouped and named", {"cmd/tool/main.go": 'package main\n\nimport (\n\t"fmt" // print\n\tc "C"\n)\n'}, 1),
    ("import C in settings-nsgo", {"apps/settings-nsgo/internal/x/x.go": "package x\nimport `C`\n"}, 1),
    ("import C under a build tag", {"core/a/a_ios.go": '//go:build ios && cgo\n\npackage a\n\nimport "C"\n'}, 1),
    ("import C in a test file", {"cmd/tool/main_test.go": 'package main\n\nimport (\n\t"testing"\n\t"C"\n)\n'}, 1),
    ("//export without import C", {"core/a/a.go": "package a\n\n//export F\nfunc F() {}\n"}, 1),
    ("indented //export", {"apps/settings-nsgo/x.go": "package x\n\n\t//export\tF\nfunc F() {}\n"}, 1),
    ("look-alike of core/cabi", {"core/cabix/x.go": CGO}, 1),
    ("cabi outside core", {"cmd/cabi/x.go": CGO}, 1),
    ("engine-go outside the cgo variant", {f"{ENGINE_GO_ROOT}/library.go": 'package msimeengine\n\nimport "C"\n'}, 1),
    ("engine-go //export outside the cgo variant", {f"{ENGINE_GO_ROOT}/session.go": "package msimeengine\n\n//export F\nfunc F() {}\n"}, 1),
    ("engine-go cgo-like name in a subdirectory still matches by name only", {f"{ENGINE_GO_ROOT}/internal/load_cgo_extra.go": CGO}, 0),
    ("engine-go name that is not load_cgo*", {f"{ENGINE_GO_ROOT}/xload_cgo.go": CGO}, 1),
    ("allowlisted file exports", {TRANSPORT: CGO.replace("package x", "package rust")}, 1),
    ("stale allowlist entry: no import C", {TRANSPORT: 'package rust\n\n// import "C" was here\nimport "context"\n'}, 1),
    ("stale allowlist entry: file gone", {TRANSPORT: None}, 1),
    ("unterminated raw string", {"core/a/a.go": "package a\nimport `C\n"}, 2),
    ("bad escape", {"core/a/a.go": 'package a\nimport "\\q"\n'}, 2),
]


def build_tree(base: Path, files: dict[str, str | None]) -> None:
    tree: dict[str, str | None] = {
        "core/ok.go": CLEAN,
        "cmd/tool/main.go": CLEAN.replace("package x", "package main"),
        "apps/settings-nsgo/main.go": CLEAN.replace("package x", "package main"),
        f"{ENGINE_GO_ROOT}/library.go": CLEAN.replace("package x", "package msimeengine"),
        TRANSPORT: '//go:build ios\n\npackage rust\n\n/*\n#include <stdlib.h>\n*/\nimport "C"\n\nimport "context"\n',
    }
    tree.update(files)
    for rel, content in tree.items():
        if content is None:
            continue
        path = base / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")


def self_test() -> int:
    failures = 0
    with tempfile.TemporaryDirectory(prefix="test-go-cgo-boundary-") as tmp:
        for index, (name, files, expected) in enumerate(SELF_TEST_CASES):
            base = Path(tmp) / f"case{index}"
            build_tree(base, files)
            violations, errors = scan(base)
            got = 2 if errors else (1 if violations else 0)
            if got != expected:
                failures += 1
                print(f"self-test FAIL: {name}: expected exit {expected}, got {got}: {errors + violations}")
        for root_dir in BOUNDARY_ROOTS + (ENGINE_GO_ROOT,):
            base = Path(tmp) / ("missing-" + root_dir.replace("/", "-"))
            build_tree(base, {})
            for rel in list(base.rglob("*.go")):
                if rel.relative_to(base).as_posix().startswith(root_dir + "/"):
                    rel.unlink()
            # Remove the root directory itself, deepest first.
            for path in sorted((base / root_dir).rglob("*"), key=lambda p: len(p.parts), reverse=True):
                path.rmdir()
            (base / root_dir).rmdir()
            _, errors = scan(base)
            if not errors:
                failures += 1
                print(f"self-test FAIL: a missing {root_dir}/ root was not reported")
        # The command line end to end, so the exit codes are the ones run-checks.sh sees.
        for name, files, expected in (("cli clean", {}, 0), ("cli violation", {"core/a/a.go": 'package a\nimport "C"\n'}, 1), ("cli stale allowlist", {TRANSPORT: "package rust\n"}, 1)):
            base = Path(tmp) / name.replace(" ", "-")
            build_tree(base, files)
            result = subprocess.run([sys.executable, "-I", str(Path(__file__).resolve()), "--root", str(base)], capture_output=True, text=True, timeout=30)
            if result.returncode != expected:
                failures += 1
                print(f"self-test FAIL: {name}: expected exit {expected}, got {result.returncode}: {result.stdout}{result.stderr}")
    total = len(SELF_TEST_CASES) + len(BOUNDARY_ROOTS) + 1 + 3
    if failures:
        print(f"self-test: {failures} of {total} case(s) failed")
        return 1
    print(f"self-test: {total} cases passed")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", type=Path, default=ROOT, help="repository root to scan (default: this checkout)")
    parser.add_argument("--self-test", action="store_true", help="run the gate on synthetic trees")
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    if not args.root.is_dir():
        print(f"test-go-cgo-boundary: --root {args.root} is not a directory")
        return 2
    return report(*scan(args.root.resolve()))


if __name__ == "__main__":
    sys.exit(main())
