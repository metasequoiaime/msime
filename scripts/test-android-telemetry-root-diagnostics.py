#!/usr/bin/env python3
"""运行真实遥测夹具，确认 adb 提权失败时保留诊断并停止设备修改。"""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
DEVICE = ROOT / "platforms/android/tests/device"
SCRIPTS = ("telemetry-watch.py", "telemetry-consent.py", "telemetry-anr.py")
FAKE_ADB = '''#!{python}
import os
from pathlib import Path
import sys

args = sys.argv[3:]
with Path(os.environ["FAKE_ADB_CALLS"]).open("a") as calls:
    calls.write(" ".join(args) + "\\n")
if args == ["emu", "avd", "name"]:
    print(os.environ["FAKE_AVD_NAME"] + "\\nOK")
elif args == ["shell", "getprop ro.build.version.sdk"]:
    print(os.environ["FAKE_AVD_API"])
elif args == ["root"]:
    print("synthetic root stdout", flush=True)
    print("synthetic root stderr", file=sys.stderr, flush=True)
    sys.exit(7)
else:
    sys.exit("unexpected command after failed root")
'''


@unittest.skipIf(os.name == "nt", "合成 ADB 夹具需要 POSIX 可执行脚本")
class RootDiagnosticsTests(unittest.TestCase):
    def run_suite(self, script, serial, name, api):
        with tempfile.TemporaryDirectory() as temp:
            base = Path(temp)
            adb = base / "platform-tools/adb"
            adb.parent.mkdir()
            adb.write_text(FAKE_ADB.format(python=sys.executable), encoding="utf-8")
            adb.chmod(0o755)
            calls = base / "calls"
            env = dict(os.environ, ANDROID_SDK_ROOT=temp, FAKE_ADB_CALLS=str(calls),
                       FAKE_AVD_NAME=name, FAKE_AVD_API=api)
            result = subprocess.run(
                [sys.executable, str(DEVICE / script), serial],
                env=env, capture_output=True, text=True, timeout=10,
            )
            recorded = calls.read_text(encoding="utf-8").splitlines() if calls.exists() else []
            return result, recorded

    def test_failed_root_preserves_both_streams_and_stops(self):
        devices = (("emulator-5580", "msime-client-test", "35"),
                   ("emulator-5584", "msime-client-test-api37", "37"))
        for script in SCRIPTS:
            supported = devices
            if script == "telemetry-watch.py":
                supported += (("emulator-5566", "msime-client-test-api28", "28"),)
            for serial, name, api in supported:
                with self.subTest(script=script, serial=serial):
                    result, recorded = self.run_suite(script, serial, name, api)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("synthetic root stdout", result.stdout)
                    self.assertIn("synthetic root stderr", result.stderr)
                    self.assertIn("exit status 7", result.stderr)
                    self.assertEqual(recorded, ["emu avd name", "shell getprop ro.build.version.sdk", "root"])

    def test_wrong_device_identity_stops_before_root(self):
        devices = (("emulator-5554", "msime-client-test-api37", "37"),
                   ("emulator-5584", "msime-client-test", "37"),
                   ("emulator-5584", "msime-client-test-api37", "35"))
        for script in SCRIPTS:
            for serial, name, api in devices:
                with self.subTest(script=script, serial=serial, name=name, api=api):
                    result, recorded = self.run_suite(script, serial, name, api)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("requires", result.stderr)
                    self.assertNotIn("root", recorded)

    def test_system_exit_checks_reject_api_28(self):
        for script in ("telemetry-consent.py", "telemetry-anr.py"):
            with self.subTest(script=script):
                result, recorded = self.run_suite(script, "emulator-5566", "msime-client-test-api28", "28")
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("requires", result.stderr)
                self.assertEqual(recorded, [])


if __name__ == "__main__":
    unittest.main()
