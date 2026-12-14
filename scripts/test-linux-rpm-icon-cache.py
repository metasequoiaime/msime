#!/usr/bin/env python3
"""运行 CPack 生成的 RPM 脚本，核对图标缓存刷新的时机和路径。"""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


def main() -> int:
    cmake = shutil.which("cmake")
    if os.name != "posix" or not cmake:
        print("skipped: RPM 维护脚本测试需要 POSIX 和 CMake")
        return 0
    repo = Path(__file__).resolve().parents[1]
    with tempfile.TemporaryDirectory(prefix="msime-rpm-icons-") as scratch:
        root = Path(scratch)
        source = root / "platforms" / "linux"
        source.mkdir(parents=True)
        (source / "cmake").symlink_to(repo / "platforms" / "linux" / "cmake", target_is_directory=True)
        (source / "README.md").touch()
        (root / "LICENSE").touch()
        (source / "CMakeLists.txt").write_text("""
cmake_minimum_required(VERSION 3.25)
project(MSIMERPMIcons NONE)
set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_INSTALL_PREFIX /opt/msime-linux-pinyin)
set(MSIME_EDITION pinyin)
set(MSIME_EDITION_INSTALL_PREFIX "${CMAKE_INSTALL_PREFIX}")
set(MSIME_SYSTEM_FULL_DATADIR /usr/share)
set(MSIME_LINUX_VERSION 1.0.0)
set(MSIME_EDITION_PACKAGE msime-linux-pinyin)
set(MSIME_XDG_AUTOSTART_DIR /etc/xdg/autostart)
configure_file(cmake/deb-postinst.in debian/postinst @ONLY)
configure_file(cmake/deb-prerm.in debian/prerm @ONLY)
include(cmake/packaging.cmake)
""", encoding="utf-8")
        build = root / "build"
        subprocess.run([cmake, "-S", str(source), "-B", str(build)], check=True, stdout=subprocess.DEVNULL)
        tools = root / "bin"
        tools.mkdir()
        calls = root / "calls"
        for script, count, available in [
            ("post", "1", ["gtk-update-icon-cache", "gtk4-update-icon-cache"]),
            ("post", "2", ["gtk4-update-icon-cache"]),
            ("postun", "0", ["gtk-update-icon-cache"]),
            ("post", "1", []),
        ]:
            calls.write_text("", encoding="utf-8")
            for tool in tools.iterdir():
                tool.unlink()
            for tool in available:
                executable = tools / tool
                executable.write_text(
                    f'#!/bin/sh\nprintf "%s %s\\n" "{tool}" "$*" >> "$MSIME_TEST_CALLS"\nexit 1\n',
                    encoding="utf-8",
                )
                executable.chmod(0o755)
            subprocess.run(
                ["/bin/sh", str(build / "rpm" / script), count],
                check=True,
                env={"PATH": str(tools), "MSIME_TEST_CALLS": str(calls)},
            )
            expected = [f"{available[0]} -f -t /usr/share/icons/hicolor"] if available else []
            actual = calls.read_text(encoding="utf-8").splitlines()
            if actual != expected:
                raise AssertionError(f"RPM {script} {count}: {actual!r} != {expected!r}")
    print("RPM 安装、升级和卸载缓存刷新及无 GTK 工具回退均通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
