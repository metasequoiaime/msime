#!/usr/bin/env python3
"""核对 Linux 可缩放 SVG 图标的 MIME 嗅探契约，以及 CPack 生成的 RPM 图标缓存刷新脚本。"""
import ctypes
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET


def verify_scalable_svg_icons(repo: Path) -> None:
    """确认 hicolor 可缩放图标不会被 shared-mime-info 按内容误判为 text/html。"""
    svg_dir = repo / "platforms" / "linux" / "data" / "icons" / "hicolor" / "scalable" / "apps"
    svgs = sorted(svg_dir.glob("*.svg"))
    if not svgs:
        raise AssertionError(f"未找到 Linux 可缩放 SVG 图标：{svg_dir}")
    gio = None
    glib = None
    if sys.platform.startswith("linux"):
        try:
            gio = ctypes.CDLL("libgio-2.0.so.0")
            glib = ctypes.CDLL("libglib-2.0.so.0")
            gio.g_content_type_guess.argtypes = [
                ctypes.c_char_p,
                ctypes.c_char_p,
                ctypes.c_size_t,
                ctypes.POINTER(ctypes.c_int),
            ]
            gio.g_content_type_guess.restype = ctypes.c_void_p
            glib.g_free.argtypes = [ctypes.c_void_p]
        except OSError:
            gio = None
            glib = None
    for svg in svgs:
        data = svg.read_bytes()
        root = ET.fromstring(data)
        if not root.tag.endswith("svg"):
            raise AssertionError(f"{svg} 根节点不是 svg：{root.tag!r}")
        stripped = data.lstrip()
        if stripped.startswith(b"<!--"):
            raise AssertionError(f"{svg} 不能以 XML 注释开头，否则 shared-mime-info 会按内容误判为 text/html")
        offset = data.find(b"<svg")
        if offset < 0 or offset >= 256:
            raise AssertionError(f"{svg} 的 <svg 起始偏移为 {offset}，超出 shared-mime-info 256 字节嗅探窗口")
        if gio is not None and glib is not None:
            unsure = ctypes.c_int()
            ptr = gio.g_content_type_guess(None, data, len(data), ctypes.byref(unsure))
            if not ptr:
                raise AssertionError(f"{svg} 的 g_content_type_guess 返回空指针")
            try:
                guessed = ctypes.string_at(ptr).decode("utf-8")
            finally:
                glib.g_free(ptr)
            if guessed != "image/svg+xml":
                raise AssertionError(f"{svg} 按内容嗅探得到 {guessed!r}（unsure={unsure.value}），期望 'image/svg+xml'")


def main() -> int:
    repo = Path(__file__).resolve().parents[1]
    verify_scalable_svg_icons(repo)
    cmake = shutil.which("cmake")
    if os.name != "posix" or not cmake:
        print("skipped: RPM 维护脚本测试需要 POSIX 和 CMake（SVG MIME 检查已通过）")
        return 0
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
    print("Linux 可缩放 SVG MIME 嗅探与 RPM 安装、升级、卸载缓存刷新及无 GTK 工具回退均通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
