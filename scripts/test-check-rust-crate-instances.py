#!/usr/bin/env python3
"""以真实 nm 输出形状的合成符号验证单实例门禁；不依赖 LLVM、Rust 或 Go。"""

import contextlib
import importlib.util
import io
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

SPEC = importlib.util.spec_from_file_location("crate_instances", Path(__file__).with_name("check-rust-crate-instances.py"))
CHECKER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(CHECKER)


def symbol(crate, instance, kind="T", macho=False):
    prefix = "__R" if macho else "_R"
    return f"0000000000000010 {kind} {prefix}NvCs{instance}_{len(crate)}{crate}3run\n"


def sample(engine="d4ozAVINPtd", sqlite="au2o3kIZdkY", runtime=None):
    lines = symbol("msime_engine", engine) + symbol("rusqlite", sqlite) + symbol("libsqlite3_sys", "sqliteSys")
    if runtime:
        lines += symbol("msime_engine_runtime", runtime)
    return lines


class CrateInstancesTests(unittest.TestCase):
    def found(self, text):
        return CHECKER.instances(text.splitlines())

    def test_wp0_link_a_has_one_engine_and_sqlite_before_runtime_existed(self):
        found = self.found(sample())
        self.assertEqual(CHECKER.problems(found), [])
        self.assertEqual(found["default"]["msime_engine"], {"Csd4ozAVINPtd"})
        self.assertEqual(found["default"]["rusqlite"], {"Csau2o3kIZdkY"})
        self.assertEqual(found["default"]["msime_engine_runtime"], set())
        self.assertTrue(CHECKER.problems(found, require_runtime=True))

    def test_wp0_link_b_detects_two_rust_instances_even_with_one_sqlite_c_symbol(self):
        text = sample() + symbol("msime_engine", "h4xIgDw9LMO") + symbol("rusqlite", "be0mWVSn3PR") + "00000010 T _sqlite3_open_v2\n"
        errors = CHECKER.problems(self.found(text))
        self.assertEqual(len(errors), 2)
        self.assertIn("msime_engine 有 2 份", errors[0])
        self.assertIn("rusqlite 有 2 份", errors[1])

    def test_current_host_requires_and_counts_one_of_each_watched_crate(self):
        found = self.found(sample(runtime="runtime"))
        self.assertEqual(CHECKER.problems(found, require_runtime=True), [])
        self.assertEqual({name: len(values) for name, values in found["default"].items()}, dict.fromkeys(CHECKER.CRATES, 1))

    def test_each_crate_independently_rejects_a_second_instance(self):
        for crate in CHECKER.CRATES:
            with self.subTest(crate=crate):
                errors = CHECKER.problems(self.found(sample(runtime="runtime") + symbol(crate, "another")))
                self.assertEqual(len(errors), 1)
                self.assertIn(f"{crate} 有 2 份", errors[0])

    def test_undefined_data_debug_and_legacy_symbols_do_not_count(self):
        noise = "".join(symbol(crate, "noise", kind) for crate in CHECKER.CRATES for kind in ["U", "D", "B", "S", "N", "R"])
        noise += "                 U __RNvCsextra_12msime_engine3run\n00000010 T _ZN12msime_engine3run17h1234567890abcdefE\n"
        self.assertEqual(CHECKER.problems(self.found(sample(runtime="runtime") + noise), True), [])

    def test_text_symbols_include_local_and_macho_leading_underscore(self):
        found = self.found(symbol("msime_engine", "engine", "t", True) + symbol("rusqlite", "sql", "T", True))
        self.assertEqual(CHECKER.problems(found), [])
        self.assertEqual(found["default"]["msime_engine"], {"Csengine"})

    def test_archive_members_and_duplicate_monomorphizations_are_one_instance(self):
        lines = "lib.a(member1.o):\n" + sample(runtime="runtime")
        lines += "lib.a(member2.o):\n" + sample(runtime="runtime")
        lines += "lib.a:member3.o: " + symbol("msime_engine", "d4ozAVINPtd")
        self.assertEqual(CHECKER.problems(self.found(lines), True), [])

    def test_crate_name_lengths_exclude_capi_and_prefix_lookalikes(self):
        extra = symbol("msime_engine_capi", "other") + symbol("msime_engine_runtime_extra", "other")
        extra += "00000010 T _RNvCsbad_012msime_engine3run\n00000010 T _RNvCsbad_12msime_engine_extra\n"
        self.assertEqual(CHECKER.problems(self.found(sample(runtime="runtime") + extra), True), [])

    def test_instantiating_crate_and_optional_identifier_separator_are_read(self):
        lines = sample(runtime="runtime") + "00000010 t _RNvCsa_5other3fooCssecond_12_msime_engine\n"
        errors = CHECKER.problems(self.found(lines), True)
        self.assertEqual(len(errors), 1)
        self.assertIn("msime_engine 有 2 份", errors[0])

    def test_vendor_suffix_is_not_another_crate_root(self):
        lines = sample(runtime="runtime") + "00000010 T _RNvCsabc_5other3foo.llvm.Cswrong_12msime_engine\n"
        self.assertEqual(CHECKER.problems(self.found(lines), True), [])

    def test_architecture_slices_are_checked_separately(self):
        lines = "fat (for architecture arm64):\n" + sample(runtime="arm")
        lines += "fat (for architecture x86_64):\n" + sample(engine="intel", sqlite="intelSql", runtime="intelRuntime")
        found = self.found(lines)
        self.assertEqual(set(found), {"arm64", "x86_64"})
        self.assertEqual(CHECKER.problems(found, True), [])
        lines += symbol("msime_engine", "otherIntel")
        self.assertIn("x86_64: msime_engine 有 2 份", CHECKER.problems(self.found(lines), True)[0])

    def test_empty_stripped_and_unrelated_inputs_fail_instead_of_passing_with_zero(self):
        for text in ["", "00000010 T _sqlite3_open_v2\n", symbol("msime_engine_runtime", "runtime"), symbol("msime_engine", "engine")]:
            with self.subTest(text=text):
                self.assertTrue(CHECKER.problems(self.found(text)))

    def test_a_stripped_architecture_cannot_hide_behind_another_valid_slice(self):
        lines = "fat (for architecture arm64):\n" + sample(runtime="runtime")
        lines += "fat (for architecture x86_64):\n00000010 T _main\n"
        errors = CHECKER.problems(self.found(lines), True)
        self.assertTrue(errors)
        self.assertTrue(all(error.startswith("x86_64:") for error in errors))

    def test_nm_output_is_read_and_nonzero_exit_and_timeout_are_fatal(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory, "host.a")
            path.touch()

            def output(command, **kwargs):
                kwargs["stdout"].write(sample(runtime="runtime"))
                return subprocess.CompletedProcess(command, 0, stderr="")

            with mock.patch.object(CHECKER.subprocess, "run", side_effect=output):
                self.assertEqual(CHECKER.problems(CHECKER.inspect(path, "nm"), True), [])
            with mock.patch.object(CHECKER.subprocess, "run", return_value=subprocess.CompletedProcess(["nm"], 1, stderr="bad archive")):
                with self.assertRaisesRegex(CHECKER.CheckError, "bad archive"):
                    CHECKER.inspect(path, "nm")
            with mock.patch.object(CHECKER.subprocess, "run", side_effect=subprocess.TimeoutExpired(["nm"], CHECKER.TOOL_SECONDS)):
                with self.assertRaises(CHECKER.CheckError):
                    CHECKER.inspect(path, "nm")
            with self.assertRaises(CHECKER.CheckError):
                CHECKER.inspect(Path(directory, "missing.a"), "nm")

    def test_cli_checks_inputs_independently_and_propagates_tool_failures(self):
        with tempfile.TemporaryDirectory() as directory:
            first, second = Path(directory, "first.a"), Path(directory, "second.a")
            first.touch()
            second.touch()
            found = self.found(sample(runtime="runtime"))
            with mock.patch.object(CHECKER, "llvm_nm", return_value="nm"), mock.patch.object(CHECKER, "inspect", side_effect=[found, CHECKER.CheckError("tool failed")]), contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(CHECKER.main(["--require-runtime", str(first), str(second)]), 1)
            with mock.patch.object(CHECKER, "llvm_nm", return_value="nm"), mock.patch.object(CHECKER, "inspect", return_value=found), contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(CHECKER.main(["--require-runtime", str(first), str(second)]), 0)


if __name__ == "__main__":
    unittest.main()
