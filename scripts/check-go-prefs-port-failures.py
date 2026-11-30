#!/usr/bin/env python3
"""Gate for a batch of ported preference tests: the tests that fail are exactly the ones its ledger diagnoses, and the batch really built and ran.

Usage: go test -json -run '^TestPortA' ./core/prefs/ | check-go-prefs-port-failures.py --prefix TestPortA core/prefs/testdata/port-failures/a.json
       check-go-prefs-port-failures.py --self-test

The ledger is a JSON array of objects with the string members test, rust, diagnosis, go_file_line and rust_file_line, all non-empty. test is a top-level Go test name that starts with the prefix (a failing subtest is counted as its top-level test failing, which the testing package reports anyway). An entry may carry "not_a_failure": true: a test ported against the nearest Go behaviour because the Rust one cannot be expressed against the Go API; such a test must run and pass. No test may appear twice.

Standard input is the event stream of go test -json. The gate fails (exit 1) when:

- the stream shows a build or setup failure: a build-output or build-fail event, output containing "[build failed]" or "[setup failed]", a package fail event with FailedBuild, or a package fail event (one without a Test field) for a package in which no test failed, which is how a crash outside any test, a TestMain exit or a timeout without a test name shows;
- a line of the stream is not a JSON object;
- no top-level test whose name starts with the prefix ran, so an empty -run, a wrong tag or a package that was never tested cannot pass as "no unexpected failures";
- a top-level test failed that the ledger does not list (whatever its prefix);
- a ledger entry's test passed or did not run, or a not_a_failure entry's test failed.

A package fail event alongside failing tests is expected and is not by itself a failure. Exit 2 is a usage or ledger error. Exit 0 prints how many tests ran, passed and failed as diagnosed.
"""
from __future__ import annotations

import argparse
import io
import json
import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from pathlib import Path

LEDGER_FIELDS = ("test", "rust", "diagnosis", "go_file_line", "rust_file_line")
BUILD_MARKERS = ("[build failed]", "[setup failed]")


class LedgerError(Exception):
    pass


@dataclass
class LedgerEntry:
    test: str
    not_a_failure: bool


@dataclass
class Stream:
    problems: list[str] = field(default_factory=list)
    ran: set[tuple[str, str]] = field(default_factory=set)
    result: dict[tuple[str, str], str] = field(default_factory=dict)  # top-level test -> pass, fail or skip
    package_failed: set[str] = field(default_factory=set)
    packages_with_failing_tests: set[str] = field(default_factory=set)


def load_ledger(text: str, prefix: str) -> list[LedgerEntry]:
    try:
        document = json.loads(text)
    except json.JSONDecodeError as error:
        raise LedgerError(f"not JSON: {error}") from None
    if not isinstance(document, list):
        raise LedgerError("not a JSON array")
    entries: list[LedgerEntry] = []
    seen: set[str] = set()
    for index, entry in enumerate(document):
        if not isinstance(entry, dict):
            raise LedgerError(f"entry {index} is not an object")
        for name in LEDGER_FIELDS:
            value = entry.get(name)
            if not isinstance(value, str) or not value.strip():
                raise LedgerError(f"entry {index}: {name} must be a non-empty string")
        unknown = set(entry) - set(LEDGER_FIELDS) - {"not_a_failure"}
        if unknown:
            raise LedgerError(f"entry {index}: unknown members {sorted(unknown)}")
        not_a_failure = entry.get("not_a_failure", False)
        if not isinstance(not_a_failure, bool):
            raise LedgerError(f"entry {index}: not_a_failure must be a boolean")
        test = entry["test"]
        if "/" in test:
            raise LedgerError(f"entry {index}: {test} is a subtest; list its top-level test")
        if not test.startswith(prefix):
            raise LedgerError(f"entry {index}: {test} does not start with {prefix}")
        if test in seen:
            raise LedgerError(f"entry {index}: {test} is listed twice")
        seen.add(test)
        entries.append(LedgerEntry(test, not_a_failure))
    return entries


def read_stream(lines: io.TextIOBase) -> Stream:
    stream = Stream()
    for number, raw in enumerate(lines, start=1):
        line = raw.strip()
        if not line:
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            stream.problems.append(f"stdin:{number}: not a go test -json event: {line[:120]!r}")
            continue
        if not isinstance(event, dict):
            stream.problems.append(f"stdin:{number}: not a go test -json event: {line[:120]!r}")
            continue
        action = event.get("Action")
        package = event.get("Package") or event.get("ImportPath") or ""
        test = event.get("Test")
        output = event.get("Output") or ""
        if action in ("build-output", "build-fail"):
            stream.problems.append(f"stdin:{number}: {action} for {package}: {output.strip() or 'the build failed'}")
            continue
        if any(marker in output for marker in BUILD_MARKERS):
            stream.problems.append(f"stdin:{number}: {output.strip()}")
        if action == "fail" and not test:
            stream.package_failed.add(package)
            if event.get("FailedBuild"):
                stream.problems.append(f"stdin:{number}: package {package} failed to build ({event['FailedBuild']})")
            continue
        if not test:
            continue
        top = test.split("/", 1)[0]
        if action == "run" and test == top:
            stream.ran.add((package, top))
        elif action in ("pass", "fail", "skip"):
            if action == "fail":
                stream.packages_with_failing_tests.add(package)
            if test == top:
                stream.result[(package, top)] = action
    for package in sorted(stream.package_failed - stream.packages_with_failing_tests):
        stream.problems.append(f"package {package or '(unnamed)'} failed without a failing test")
    return stream


def check(stream: Stream, ledger: list[LedgerEntry], prefix: str, out) -> int:
    problems = list(stream.problems)
    ran = {test for (_, test) in stream.ran if test.startswith(prefix)}
    if not ran:
        problems.append(f"no test starting with {prefix} ran")
    failed: dict[str, list[str]] = {}
    passed: set[str] = set()
    for (package, test), action in stream.result.items():
        if action == "fail":
            failed.setdefault(test, []).append(package)
        elif action == "pass":
            passed.add(test)
    listed = {entry.test: entry for entry in ledger}
    for test in sorted(failed):
        entry = listed.get(test)
        if entry is None:
            problems.append(f"{test} failed but the ledger does not list it")
        elif entry.not_a_failure:
            problems.append(f"{test} failed but the ledger records it as not a failure")
    all_ran = {test for (_, test) in stream.ran}
    for entry in ledger:
        if entry.test not in all_ran:
            problems.append(f"{entry.test} is in the ledger but did not run")
        elif not entry.not_a_failure and entry.test not in failed:
            problems.append(f"{entry.test} is in the ledger as a failure but did not fail")
    for problem in problems:
        print(problem, file=out)
    if problems:
        return 1
    diagnosed = sum(1 for test in failed if test in listed)
    print(f"check-go-prefs-port-failures: {len(ran)} {prefix} tests ran, {len(passed & ran)} passed, {diagnosed} failed as the ledger diagnoses", file=out)
    return 0


def run(stdin: io.TextIOBase, ledger_text: str, prefix: str, out) -> int:
    try:
        ledger = load_ledger(ledger_text, prefix)
    except LedgerError as error:
        print(f"check-go-prefs-port-failures: ledger: {error}", file=out)
        return 2
    return check(read_stream(stdin), ledger, prefix, out)


# ---- self-test ----


def event(action: str, test: str | None = None, output: str | None = None, package: str = "msime/core/prefs", **extra) -> str:
    record: dict = {"Time": "2026-11-16T23:15:24.942518023+09:00", "Action": action, "Package": package}
    if test is not None:
        record["Test"] = test
    if output is not None:
        record["Output"] = output
    record.update(extra)
    return json.dumps(record)


def build_event(action: str, output: str | None = None) -> str:
    record: dict = {"ImportPath": "msime/core/prefs [msime/core/prefs.test]", "Action": action}
    if output is not None:
        record["Output"] = output
    return json.dumps(record)


def passing(test: str) -> list[str]:
    return [event("run", test), event("output", test, f"--- PASS: {test} (0.00s)\n"), event("pass", test, Elapsed=0)]


def failing(test: str) -> list[str]:
    return [event("run", test), event("output", test, "    port_a_test.go:6: x\n"), event("output", test, f"--- FAIL: {test} (0.00s)\n"), event("fail", test, Elapsed=0)]


def package_end(failed: bool) -> list[str]:
    if failed:
        return [event("output", None, "FAIL\n"), event("output", None, "FAIL\tmsime/core/prefs\t0.003s\n"), event("fail", Elapsed=0.003)]
    return [event("output", None, "PASS\n"), event("output", None, "ok  \tmsime/core/prefs\t0.003s\n"), event("pass", Elapsed=0.003)]


def entry(test: str, **extra) -> dict:
    record = {"test": test, "rust": "preferences/tests.rs::x", "diagnosis": "d", "go_file_line": "core/prefs/port_a_test.go:6", "rust_file_line": "crates/client-core/src/preferences/tests.rs:9"}
    record.update(extra)
    return record


START = [event("start")]
SUBTEST_FAILURE = [
    event("run", "TestPortASub"),
    event("run", "TestPortASub/a"),
    event("output", "TestPortASub/a", "    port_a_test.go:7: y\n"),
    event("fail", "TestPortASub/a", Elapsed=0),
    event("output", "TestPortASub", "--- FAIL: TestPortASub (0.00s)\n"),
    event("fail", "TestPortASub", Elapsed=0),
]
# Recorded from go1.27.4: a syntax error, then what go test -json prints for it.
BUILD_FAILURE = [
    build_event("build-output", "# msime/core/prefs [msime/core/prefs.test]\n"),
    build_event("build-output", "./port_a_test.go:3:14: syntax error: unexpected {, expected )\n"),
    build_event("build-fail"),
    event("start"),
    event("output", None, "FAIL\tmsime/core/prefs [build failed]\n"),
    event("fail", Elapsed=0, FailedBuild="msime/core/prefs [msime/core/prefs.test]"),
]
NO_TESTS_TO_RUN = START + [event("output", None, "testing: warning: no tests to run\n"), event("output", None, "PASS\n"), event("output", None, "ok  \tmsime/core/prefs\t0.002s [no tests to run]\n"), event("pass", Elapsed=0.003)]


def self_test_cases() -> list[tuple[str, list[str], object, int, str]]:
    """(name, stream lines, ledger document, expected exit, text the output must contain)."""
    ok = START + passing("TestPortAOne") + passing("TestPortATwo") + package_end(False)
    one_failure = START + passing("TestPortAOne") + failing("TestPortABad") + package_end(True)
    return [
        ("all pass, empty ledger", ok, [], 0, "2 TestPortA tests ran, 2 passed, 0 failed"),
        ("the failure the ledger lists", one_failure, [entry("TestPortABad")], 0, "1 failed as the ledger diagnoses"),
        ("an unlisted failure", one_failure, [], 1, "TestPortABad failed but the ledger does not list it"),
        ("an unlisted failure of another prefix", START + passing("TestPortAOne") + failing("TestOther") + package_end(True), [], 1, "TestOther failed"),
        ("a listed test that passed", ok, [entry("TestPortAOne")], 1, "did not fail"),
        ("a listed test that did not run", ok, [entry("TestPortAMissing")], 1, "did not run"),
        ("a failing subtest counts as its parent", START + passing("TestPortAOne") + SUBTEST_FAILURE + package_end(True), [entry("TestPortASub")], 0, "1 failed"),
        ("a failing subtest not listed", START + SUBTEST_FAILURE + package_end(True), [], 1, "TestPortASub failed"),
        ("not a failure, passing", ok, [entry("TestPortAOne", not_a_failure=True)], 0, "2 passed"),
        ("not a failure, failing", one_failure, [entry("TestPortABad", not_a_failure=True)], 1, "records it as not a failure"),
        ("not a failure, not run", ok, [entry("TestPortAGone", not_a_failure=True)], 1, "did not run"),
        ("a build failure", BUILD_FAILURE, [], 1, "build-fail"),
        ("a build failure with a ledger", BUILD_FAILURE, [entry("TestPortABad")], 1, "[build failed]"),
        ("build output alone", [build_event("build-output", "# vet\n")] + ok, [], 1, "build-output"),
        ("a setup failure", START + [event("output", None, "FAIL\tmsime/core/prefs [setup failed]\n"), event("fail", Elapsed=0)], [], 1, "[setup failed]"),
        ("FailedBuild alone", ok[:-1] + [event("fail", Elapsed=0, FailedBuild="msime/core/prefs [msime/core/prefs.test]")], [], 1, "failed to build"),
        ("a package failure without a failing test", START + passing("TestPortAOne") + [event("output", None, "panic: boom\n"), event("fail", Elapsed=0.1)], [], 1, "failed without a failing test"),
        ("an empty run", NO_TESTS_TO_RUN, [], 1, "no test starting with TestPortA ran"),
        ("an empty stream", [], [], 1, "no test starting with TestPortA ran"),
        ("only other prefixes ran", START + passing("TestOther") + package_end(False), [], 1, "no test starting with TestPortA ran"),
        ("a subtest alone does not count as running", START + [event("run", "TestOther/TestPortA"), event("pass", "TestOther/TestPortA")] + package_end(False), [], 1, "no test starting with TestPortA ran"),
        ("a line that is not JSON", ["FAIL\tmsime/core/prefs [build failed]"] + ok, [], 1, "not a go test -json event"),
        ("a JSON value that is not an object", ["[1]"] + ok, [], 1, "not a go test -json event"),
        ("a ledger that is not an array", ok, {"test": "TestPortAOne"}, 2, "not a JSON array"),
        ("a ledger entry without a diagnosis", ok, [{key: value for key, value in entry("TestPortABad").items() if key != "diagnosis"}], 2, "diagnosis must be a non-empty string"),
        ("a ledger entry of another prefix", ok, [entry("TestPortBBad")], 2, "does not start with TestPortA"),
        ("a ledger entry for a subtest", ok, [entry("TestPortASub/a")], 2, "is a subtest"),
        ("a duplicate ledger entry", one_failure, [entry("TestPortABad"), entry("TestPortABad")], 2, "listed twice"),
        ("an unknown ledger member", ok, [entry("TestPortABad", note="x")], 2, "unknown members"),
        ("a non-boolean not_a_failure", ok, [entry("TestPortABad", not_a_failure="yes")], 2, "must be a boolean"),
    ]


def self_test() -> int:
    failures = 0
    cases = self_test_cases()
    for name, lines, ledger, expected, needle in cases:
        out = io.StringIO()
        got = run(io.StringIO("\n".join(lines) + "\n"), json.dumps(ledger), "TestPortA", out)
        if got != expected or needle not in out.getvalue():
            failures += 1
            print(f"self-test FAIL: {name}: expected exit {expected} with {needle!r}, got {got}:\n{out.getvalue()}")
    # The command line end to end, so the exit codes are what a verify pipe sees.
    script = str(Path(__file__).resolve())
    with tempfile.TemporaryDirectory(prefix="check-go-prefs-port-failures-") as tmp:
        ledger_path = Path(tmp) / "a.json"
        ledger_path.write_text(json.dumps([entry("TestPortABad")]), encoding="utf-8")
        stream = "\n".join(START + passing("TestPortAOne") + failing("TestPortABad") + package_end(True)) + "\n"
        cli_cases = (
            (["--prefix", "TestPortA", str(ledger_path)], stream, 0),
            (["--prefix", "TestPortA", str(ledger_path)], "\n".join(BUILD_FAILURE) + "\n", 1),
            (["--prefix", "TestPortA", str(Path(tmp) / "missing.json")], stream, 2),
            ([str(ledger_path)], stream, 2),
            (["--prefix", "", str(ledger_path)], stream, 2),
        )
        for arguments, stdin, expected in cli_cases:
            result = subprocess.run([sys.executable, "-I", script, *arguments], input=stdin, capture_output=True, text=True, timeout=30)
            if result.returncode != expected:
                failures += 1
                print(f"self-test FAIL: cli {arguments}: expected exit {expected}, got {result.returncode}: {result.stdout}{result.stderr}")
    total = len(cases) + len(cli_cases)
    if failures:
        print(f"self-test: {failures} of {total} case(s) failed")
        return 1
    print(f"self-test: {total} cases passed")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--self-test", action="store_true", help="run the gate on synthetic event streams")
    parser.add_argument("--prefix", help="the top-level test name prefix of the batch, for example TestPortA")
    parser.add_argument("ledger", nargs="?", type=Path, help="the batch's ledger, core/prefs/testdata/port-failures/<name>.json")
    args = parser.parse_args()
    if args.self_test:
        return self_test()
    if not args.prefix or args.ledger is None:
        parser.print_usage(sys.stderr)
        print("check-go-prefs-port-failures: --prefix and the ledger path are required", file=sys.stderr)
        return 2
    if not args.ledger.is_file():
        print(f"check-go-prefs-port-failures: ledger {args.ledger} is missing", file=sys.stderr)
        return 2
    return run(sys.stdin, args.ledger.read_text(encoding="utf-8"), args.prefix, sys.stdout)


if __name__ == "__main__":
    sys.exit(main())
