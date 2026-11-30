#!/usr/bin/env python3
"""编译真实 C++ 客户端，与 Go 服务验证原生 Core 通道行为。"""

import os
from pathlib import Path
import shutil
import subprocess
import sys


def main():
    if sys.platform not in ("darwin", "linux"):
        print("skipped: native Unix Core IPC requires macOS or Linux")
        return
    compiler = shutil.which("c++")
    go = shutil.which("go")
    if not compiler or not go:
        print("skipped: native Core IPC requires a C++ compiler and Go")
        return
    version = subprocess.run([go, "version"], capture_output=True)
    if version.returncode:
        print("skipped: Go toolchain is not configured")
        return
    root = Path(__file__).resolve().parent.parent
    includes = []
    pkg = shutil.which("pkg-config")
    if pkg:
        flags = subprocess.run([pkg, "--cflags-only-I", "nlohmann_json"], capture_output=True, text=True)
        if flags.returncode == 0:
            import shlex
            includes += shlex.split(flags.stdout)
    for location in ("/opt/homebrew/include", "/usr/local/include"):
        if Path(location, "nlohmann/json.hpp").is_file():
            includes += ["-I", location]
    header = subprocess.run([compiler, "-std=c++17", *includes, "-x", "c++", "-fsyntax-only", "-"],
                            input="#include <nlohmann/json.hpp>\n", capture_output=True, text=True)
    if header.returncode:
        print("skipped: nlohmann/json.hpp or the C++ SDK is unavailable")
        return
    output = root / "target/native-core-ipc-probe"
    output.parent.mkdir(exist_ok=True)
    optimization = os.environ.get("MSIME_NATIVE_CORE_OPTIMIZATION", "0")
    if optimization not in ("0", "2"):
        raise SystemExit("unsupported MSIME_NATIVE_CORE_OPTIMIZATION")
    sanitizers = os.environ.get("MSIME_NATIVE_CORE_SANITIZERS", "")
    extra = []
    if sanitizers:
        if sanitizers not in ("address,undefined", "thread"):
            raise SystemExit("unsupported MSIME_NATIVE_CORE_SANITIZERS")
        extra = ["-fsanitize=" + sanitizers, "-g", "-fno-omit-frame-pointer"]
    subprocess.run([compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-pthread", "-O" + optimization, *extra,
                    *includes, "-I", "shared/core-ipc", "shared/core-ipc/UnixCoreClient.cpp",
                    "platforms/linux/src/providers/dictionary_core_request.cpp",
                    "platforms/linux/tests/core/native_core_client.cpp", "-o", str(output)],
                   cwd=root, check=True)
    environment = dict(os.environ, MSIME_NATIVE_CORE_PROBE=str(output))
    subprocess.run([go, "test", "-timeout", "2m", "./core/ipc", "-run", "^TestNativeUnixClient", "-count=1"],
                   cwd=root, env=environment, check=True)
    print("原生 Unix CoreClient：真实 Go 往返、并发、取消、推送、边界和路径身份通过")


if __name__ == "__main__":
    main()
