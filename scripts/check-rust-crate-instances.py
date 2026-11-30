#!/usr/bin/env python3
"""检查 Mach-O、ELF 或 archive 的文本符号是否带入多份引擎或 SQLite Rust crate。"""

from __future__ import annotations

import argparse
import importlib.util
import re
import subprocess
import sys
import tempfile
from pathlib import Path

CRATES = ("msime_engine", "msime_engine_runtime", "rusqlite", "libsqlite3_sys")
# v0 的 crate-root 是 C + identifier；identifier 带 s<base62>_ 消歧码和十进制字节长度，不能用 crate 名前缀匹配。
# 格式依据：https://doc.rust-lang.org/rustc/symbol-mangling/v0.html#path-crate-root
ROOT = re.compile(r"Cs([0-9A-Za-z]*)_([0-9]+)")
ARCHITECTURE = re.compile(r"\(for architecture ([A-Za-z0-9_]+)\):$")
TOOL_SECONDS = 90


class CheckError(Exception):
    pass


def llvm_nm() -> str:
    """沿用产物基线脚本的 LLVM 定位，不增加另一份机器路径清单。"""
    path = Path(__file__).with_name("check-platform-packages-unchanged.py")
    spec = importlib.util.spec_from_file_location("platform_packages", path)
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    try:
        return module.tool("llvm-nm")
    except module.ManifestError as error:
        raise CheckError(str(error)) from error


def crate_roots(symbol: str):
    """读取原始 v0 名字中的显式 crate 消歧码；不读取 demangled 名字和 vendor suffix。"""
    if symbol.startswith("__R"):
        symbol = symbol[1:]
    if not symbol.startswith("_R"):
        return
    symbol = symbol.split(".", 1)[0].split("$", 1)[0]
    for match in ROOT.finditer(symbol):
        size = match[2]
        if len(size) > 2 or size.startswith("0"):
            continue
        start = match.end()
        if symbol[start:start + 1] == "_":
            start += 1
        end = start + int(size)
        name = symbol[start:end]
        if name in CRATES and symbol[end:end + 1] != "_":
            yield name, "Cs" + match[1]


def instances(lines) -> dict[str, dict[str, set[str]]]:
    """只接收 nm 的 T/t 定义；同一实例的重复成员和符号只计一次，fat Mach-O 按架构独立检查。"""
    result: dict[str, dict[str, set[str]]] = {}
    architecture = "default"
    for line in lines:
        stripped = line.strip()
        header = ARCHITECTURE.search(stripped)
        if header:
            architecture = header[1]
            result.setdefault(architecture, {name: set() for name in CRATES})
            continue
        columns = stripped.split()
        if len(columns) < 3 or columns[-2] not in ("T", "t"):
            continue
        for crate, disambiguator in crate_roots(columns[-1]):
            result.setdefault(architecture, {name: set() for name in CRATES})[crate].add(disambiguator)
    return result


def problems(found: dict[str, dict[str, set[str]]], require_runtime: bool = False) -> list[str]:
    if not found:
        return ["没有可检查的 Rust v0 引擎文本符号（输入可能已剥离或格式不支持）"]
    errors = []
    for architecture, crates in sorted(found.items()):
        for crate in CRATES:
            values = crates[crate]
            if len(values) > 1:
                errors.append(f"{architecture}: {crate} 有 {len(values)} 份：{', '.join(sorted(values))}")
        if not crates["msime_engine"]:
            errors.append(f"{architecture}: 缺少 msime_engine 的 v0 文本符号证据")
        if not (crates["rusqlite"] or crates["libsqlite3_sys"]):
            errors.append(f"{architecture}: 缺少 SQLite Rust crate 的 v0 文本符号证据")
        # WP0-A 早于 runtime；当前 P1 宿主验收显式要求它，不能把缺失当作单实例通过。
        if require_runtime and not crates["msime_engine_runtime"]:
            errors.append(f"{architecture}: 缺少 msime_engine_runtime 的 v0 文本符号证据")
    return errors


def inspect(path: Path, tool: str) -> dict[str, dict[str, set[str]]]:
    if not path.is_file():
        raise CheckError(f"输入不是文件：{path}")
    # archive 的符号表可能很大，先写自动清理的临时文件，不把整张表读进内存。
    with tempfile.TemporaryFile(mode="w+t", encoding="utf-8", errors="replace") as output:
        try:
            completed = subprocess.run([tool, "--no-demangle", str(path.resolve())], stdout=output, stderr=subprocess.PIPE, text=True, errors="replace", timeout=TOOL_SECONDS, check=False)
        except (OSError, subprocess.TimeoutExpired) as error:
            raise CheckError(f"nm 失败：{path}: {error}") from error
        if completed.returncode:
            raise CheckError(f"nm 退出 {completed.returncode}：{path}: {completed.stderr.strip()[:1000]}")
        output.seek(0)
        return instances(output)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--require-runtime", action="store_true", help="P1 产物还必须有 engine-runtime 的符号证据")
    parser.add_argument("inputs", nargs="+", type=Path)
    arguments = parser.parse_args(argv)
    try:
        tool = llvm_nm()
    except CheckError as error:
        print(f"error: {error}", file=sys.stderr)
        return 1
    failed = False
    for path in arguments.inputs:
        try:
            found = inspect(path, tool)
            for architecture, crates in sorted(found.items()):
                counts = ", ".join(f"{name}={len(crates[name])} [{', '.join(sorted(crates[name]))}]" for name in CRATES)
                print(f"{path} ({architecture}): {counts}")
            errors = problems(found, arguments.require_runtime)
        except CheckError as error:
            errors = [str(error)]
        for error in errors:
            print(f"error: {path}: {error}", file=sys.stderr)
        failed = failed or bool(errors)
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
