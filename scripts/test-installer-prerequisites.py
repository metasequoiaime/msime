#!/usr/bin/env python3
"""核对原生 Windows 包的启动条件和已移除运行时的打包契约。"""

from __future__ import annotations

import json
import pathlib
import re
import xml.etree.ElementTree as ET

ROOT = pathlib.Path(__file__).resolve().parent.parent
WINDOWS = ROOT / "platforms/windows"


def main() -> None:
    setup = (WINDOWS / "installer/msime_setup.iss").read_text(encoding="utf-8-sig")
    initialize = re.search(r"(?ms)^function InitializeSetup: Boolean;\n(.*?)^end;", setup)
    assert initialize, "安装器缺少 InitializeSetup"
    startup = initialize[1].lower()
    for obsolete in ("webview2", "vcruntime", "vc_redist", "msvcp140"):
        assert obsolete not in startup, f"安装器仍探测已移除的依赖 {obsolete}"
    assert "if isarm64 then" in startup and "result := false;" in startup
    assert "#ifndef hasarm64tip" in startup and "#ifndef windows7architecture" in startup
    install_delete = setup.partition("[InstallDelete]")[2].partition("[Icons]")[0]
    assert re.search(r'^Type: files; Name: ".*\\server\\MSIME\.exe"$', install_delete, re.M)
    winget = (WINDOWS / "packaging/winget/Metasequoia.MetasequoiaIME.installer.yaml").read_text()
    scoop = json.loads((WINDOWS / "packaging/scoop/msime.json").read_text())
    chocolatey = ET.parse(WINDOWS / "packaging/chocolatey/msime.nuspec")
    assert "Microsoft.EdgeWebView2Runtime" not in winget
    assert all("WebView2" not in note for note in scoop["notes"])
    assert all(
        dependency.get("id", "").lower() != "webview2-runtime"
        for dependency in chocolatey.findall(".//{*}dependency")
    )
    print("Windows 安装契约通过：启动保留 ARM64 检查，升级移除旧面板，包管理器没有 WebView2 依赖。")


if __name__ == "__main__":
    main()
