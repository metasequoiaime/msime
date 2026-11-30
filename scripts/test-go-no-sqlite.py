#!/usr/bin/env python3
"""Gate: no Go code under core/ or cmd/ links a SQLite driver or database/sql.

Design 2026-11-15-nsgo-go-core.md section 3.3: a Go process never opens the engine's SQLite or .dat files itself, all engine data goes through G8. Two SQLite copies in one process do not coordinate their POSIX locks, which the SQLite documentation names as a corruption risk. The one exception is cmd/msime-clipboard-relay/, a separate process that owns its own database (section 3.4 approves modernc.org/sqlite for it alone).

Rules, exactly:

- Scanned: every .go file (test files included) under core/ and cmd/, except under cmd/msime-clipboard-relay/ and except under any directory named testdata or vendor.
- A file fails when one of its import declarations names modernc.org/sqlite, github.com/mattn/go-sqlite3 or database/sql, or a package below one of them (for example database/sql/driver or modernc.org/sqlite/lib).
- Imports are read from the Go source: the package clause, then every import declaration, single or grouped, with or without a package name, with interpreted or raw string paths, with comments anywhere. A path that only appears in a comment or a string literal does not count.
- Build constraints are not evaluated: an import counts under any build tag, because the gate is about what any build of the tree may link.
- core/ and cmd/ must exist, so a renamed root cannot make the gate pass by scanning nothing.

The Go import parser is shared with scripts/test-go-cgo-boundary.py by copy, because each gate runs as one file under python3 -I; both self-tests exercise it.

Usage: test-go-no-sqlite.py [--root DIR] | --self-test. Exit 0 when clean, 1 with one `path:line: ...` per hit, 2 on a usage or input error (a missing root or a .go file that cannot be parsed).
"""
from __future__ import annotations

import argparse
import os
import subprocess
import sys
import tempfile
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCAN_ROOTS = ("core", "cmd")
EXEMPT_PREFIXES = ("cmd/msime-clipboard-relay/",)
SKIPPED_DIRS = frozenset({"testdata", "vendor"})
BANNED_IMPORTS = ("modernc.org/sqlite", "github.com/mattn/go-sqlite3", "database/sql")


# ---- Go source reading (kept identical in test-go-cgo-boundary.py) ----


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


def banned(path: str) -> bool:
    return any(path == b or path.startswith(b + "/") for b in BANNED_IMPORTS)


def scan(root: Path) -> tuple[list[str], list[str]]:
    """Return (violations, errors), each a list of `path:line: message` strings."""
    violations: list[str] = []
    errors: list[str] = []
    for top in SCAN_ROOTS:
        if not (root / top).is_dir():
            errors.append(f"{top}: scanned root directory is missing")
            continue
        for rel in go_files(root, top):
            if any(rel.startswith(prefix) for prefix in EXEMPT_PREFIXES):
                continue
            try:
                parsed = parse_go((root / rel).read_text(encoding="utf-8"))
            except UnicodeDecodeError:
                errors.append(f"{rel}:1: cannot parse: not UTF-8")
                continue
            except GoParseError as err:
                errors.append(f"{rel}:{err.line}: cannot parse: {err.message}")
                continue
            for path, line in parsed.imports:
                if banned(path):
                    violations.append(f'{rel}:{line}: imports "{path}"; Go code reaches engine data through G8, never through SQLite (design section 3.3)')
    return violations, errors


def report(violations: list[str], errors: list[str]) -> int:
    for line in errors + violations:
        print(line)
    if errors:
        return 2
    if violations:
        print(f"test-go-no-sqlite: {len(violations)} forbidden import(s)")
        return 1
    print("test-go-no-sqlite: ok")
    return 0


# ---- self-test ----

CLEAN = 'package x\n\nimport "fmt"\n\nfunc F() { fmt.Println() }\n'

# (name, files, expected exit). Every tree also gets core/ok.go and cmd/tool/main.go from CLEAN unless the case overrides them.
SELF_TEST_CASES: list[tuple[str, dict[str, str], int]] = [
    ("clean tree", {}, 0),
    ("paths only in comments and strings", {"core/a/a.go": 'package a\n\n// import "database/sql"\n/* import (\n\t_ "modernc.org/sqlite"\n) */\nimport "fmt"\n\nvar s = "database/sql"\nvar r = `github.com/mattn/go-sqlite3`\nvar c = \'"\'\n\nfunc F() { fmt.Println(s, r, c) }\n'}, 0),
    ("look-alike paths", {"core/a/a.go": 'package a\n\nimport (\n\t"database/sqlx"\n\t"example.com/database/sql"\n\t"modernc.org/sqlite3"\n)\n'}, 0),
    ("clipboard relay is exempt", {"cmd/msime-clipboard-relay/store.go": 'package main\n\nimport (\n\t"database/sql"\n\n\t_ "modernc.org/sqlite"\n)\n'}, 0),
    ("testdata and vendor are skipped", {"core/a/testdata/x.go": 'package x\nimport "database/sql"\n', "cmd/t/vendor/m/x.go": 'package m\nimport "modernc.org/sqlite"\n'}, 0),
    ("imports after the import block are code, not imports", {"core/a/a.go": 'package a\n\nimport "fmt"\n\nfunc F() { fmt.Println("import \\"database/sql\\"") }\n'}, 0),
    ("outside core and cmd", {"apps/x/x.go": 'package x\nimport "database/sql"\n'}, 0),
    ("single import database/sql", {"core/a/a.go": 'package a\n\nimport "database/sql"\n'}, 1),
    ("grouped named import with comments", {"cmd/tool/db.go": 'package main\n\nimport (\n\t"fmt" // printing\n\t/* the driver */ _ "github.com/mattn/go-sqlite3"\n)\n'}, 1),
    ("subpackage", {"core/a/a.go": 'package a\nimport lib "modernc.org/sqlite/lib"\n'}, 1),
    ("database/sql/driver", {"core/a/a.go": 'package a\nimport "database/sql/driver"\n'}, 1),
    ("raw string path", {"core/a/a.go": "package a\nimport . `database/sql`\n"}, 1),
    ("under a build tag", {"core/a/a_other.go": '//go:build ignore\n\npackage a\n\nimport "database/sql"\n'}, 1),
    ("test file", {"core/a/a_test.go": 'package a\n\nimport (\n\t"testing"\n\t"database/sql"\n)\n'}, 1),
    ("second import declaration", {"core/a/a.go": 'package a\n\nimport "fmt"\nimport "database/sql"\n'}, 1),
    ("semicolons on one line", {"core/a/a.go": 'package a; import "fmt"; import ("os"; "database/sql")\n'}, 1),
    ("escape in path", {"core/a/a.go": 'package a\nimport "database\\x2fsql"\n'}, 1),
    ("relay-like name is not exempt", {"cmd/msime-clipboard-relayx/main.go": 'package main\nimport "database/sql"\n'}, 1),
    ("relay outside cmd is not exempt", {"core/msime-clipboard-relay/a.go": 'package a\nimport "database/sql"\n'}, 1),
    ("unterminated string", {"core/a/a.go": 'package a\nimport "fmt\n'}, 2),
    ("unterminated comment", {"core/a/a.go": 'package a\n/* import "fmt"\n'}, 2),
    ("missing package clause", {"core/a/a.go": 'import "fmt"\n'}, 2),
]


def build_tree(base: Path, files: dict[str, str]) -> None:
    tree = {"core/ok.go": CLEAN, "cmd/tool/main.go": CLEAN.replace("package x", "package main")}
    tree.update(files)
    for rel, content in tree.items():
        path = base / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")


def self_test() -> int:
    failures = 0
    with tempfile.TemporaryDirectory(prefix="test-go-no-sqlite-") as tmp:
        for index, (name, files, expected) in enumerate(SELF_TEST_CASES):
            base = Path(tmp) / f"case{index}"
            build_tree(base, files)
            violations, errors = scan(base)
            got = 2 if errors else (1 if violations else 0)
            if got != expected:
                failures += 1
                print(f"self-test FAIL: {name}: expected exit {expected}, got {got}: {errors + violations}")
        missing = Path(tmp) / "missing-root"
        (missing / "core").mkdir(parents=True)
        violations, errors = scan(missing)
        if not errors:
            failures += 1
            print("self-test FAIL: a missing cmd/ root was not reported")
        # The command line end to end, so the exit codes are the ones run-checks.sh sees.
        for name, files, expected in (("cli clean", {}, 0), ("cli violation", {"core/a/a.go": 'package a\nimport "database/sql"\n'}, 1)):
            base = Path(tmp) / name.replace(" ", "-")
            build_tree(base, files)
            result = subprocess.run([sys.executable, "-I", str(Path(__file__).resolve()), "--root", str(base)], capture_output=True, text=True, timeout=30)
            if result.returncode != expected:
                failures += 1
                print(f"self-test FAIL: {name}: expected exit {expected}, got {result.returncode}: {result.stdout}{result.stderr}")
    total = len(SELF_TEST_CASES) + 3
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
        print(f"test-go-no-sqlite: --root {args.root} is not a directory")
        return 2
    return report(*scan(args.root.resolve()))


if __name__ == "__main__":
    sys.exit(main())
