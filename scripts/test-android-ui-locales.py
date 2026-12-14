#!/usr/bin/env python3
"""核对 Android 繁体资源的生成、资源键与格式参数。"""

from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
GENERATOR = ROOT / "platforms/android/scripts/generate_ui_locales.py"

subprocess.run(
    [sys.executable, str(GENERATOR), "--check-structure"], cwd=ROOT, check=True,
)
