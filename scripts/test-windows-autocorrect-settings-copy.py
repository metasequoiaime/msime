#!/usr/bin/env python3
"""双拼仍与共享页使用同样的名称和说明。全拼有单独的原生行为测试。"""

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def section(path: str, start: str, end: str) -> str:
    source = (ROOT / path).read_text(encoding="utf-8")
    begin = source.index(start)
    return source[begin : source.index(end, begin)]


def chinese(literals: list[str]) -> list[str]:
    # 只比较带中文的字面量：组名、标题和说明；方案名、字段名和英文报错另外核对或不比较。
    return [text for text in literals if any(ord(c) > 0x7F for c in text)]


tsx = section(
    "packages/ui/src/settings/pages/input-page.tsx",
    '(draft.scheme === "quanpin" || draft.scheme === "shuangpin") && (',
    "</GroupList>",
)
cpp = section(
    "platforms/windows/settings/main.cpp",
    "  void build_autocorrect_group(StackPanel const &page) {",
    "\n  }\n",
)
ps1 = section(
    "platforms/windows/tests/tools/settings_ui.ps1",
    "function Assert-PinyinAutocorrect(",
    "\n}\n",
)
ps1 = "\n".join(line for line in ps1.splitlines() if not line.lstrip().startswith("#"))

shared = chinese(re.findall(r'"([^"\\\n]*)"', tsx))
windows = chinese(re.findall(r'L"([^"\\\n]*)"', cpp))
probes = chinese(re.findall(r"'([^'\n]*)'", ps1[ps1.index("$titles = @{") : ps1.index("Select-PageTab")]))

# 共享页按双拼、全拼交错；Windows 的双拼行定义在全拼原生组之前。
expected = shared[::2]
assert len(expected) == 5, f"共享页的双拼纠错组应有五句，找到 {len(expected)} 句"
assert windows[:5] == expected, "Windows 与共享设置页的双拼纠错名称或说明不同"
for text in (expected[0], expected[1], expected[3], expected[4]):
    assert text in probes, f"Windows UI 测试未核对「{text}」"

for field in ("autocorrect_neighbor", "autocorrect_transposition"):
    assert f"quanpin?.{field}" in tsx, f"共享页的纠错组不再读 quanpin.{field}"
    assert f'L"quanpin.{field}", true' in cpp, f"Windows 双拼纠错组没有以默认开写 quanpin.{field}"
    assert f"'{field}'" in ps1, f"settings_ui.ps1 没有核对 quanpin.{field}"

print("Windows 和共享设置页的双拼纠错文案一致")
