#!/usr/bin/env python3
"""publish-release.sh 在 tag/API 异常时的发布边界测试。"""

from __future__ import annotations

import os
from pathlib import Path
import stat
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts/publish-release.sh"
TARGET = "a" * 40
OTHER = "b" * 40


FAKE_GIT = r'''#!/bin/sh
if [ "$1" = ls-remote ]; then
  if [ "${FAKE_GIT_FAILURE:-}" = 1 ]; then
    echo "synthetic git transport failure" >&2
    exit 7
  fi
  case "${FAKE_TAG_STATE:-match}" in
    match) printf '%s\trefs/tags/android-v1.2.3\n' "$FAKE_TARGET" ;;
    annotated) printf '%s\trefs/tags/android-v1.2.3\n%s\trefs/tags/android-v1.2.3^{}\n' "${FAKE_TAG_OBJECT:-$FAKE_TARGET}" "$FAKE_TARGET" ;;
    mismatch) printf '%s\trefs/tags/android-v1.2.3\n' "$FAKE_OTHER" ;;
    missing) : ;;
  esac
  exit 0
fi
echo "unexpected git invocation" >&2
exit 9
'''


FAKE_GH = r'''#!/usr/bin/env python3
import os
import pathlib
import sys

args = sys.argv[1:]
pathlib.Path(os.environ["GH_LOG"]).open("a", encoding="utf-8").write(" ".join(args) + "\n")
if args[:1] != ["api"]:
    if args[:2] == ["release", "create"]:
        pathlib.Path(os.environ["GH_CREATED"]).write_text("created", encoding="utf-8")
        raise SystemExit(0)
    if args[:2] in (["release", "upload"], ["release", "view"], ["release", "edit"], ["release", "delete-asset"]):
        raise SystemExit(0)
    raise SystemExit(f"unexpected gh invocation: {args}")

status = os.environ.get("FAKE_RELEASE_STATUS", "200")
print(f"HTTP/2 {status} synthetic")
print("{}")
raise SystemExit(0 if status == "200" else 1)
'''


class PublishReleaseTests(unittest.TestCase):
    def setUp(self) -> None:
        self.work = Path(tempfile.mkdtemp(prefix="publish-release-"))
        self.bin = self.work / "bin"
        self.bin.mkdir()
        for name, body in (("git", FAKE_GIT), ("gh", FAKE_GH)):
            path = self.bin / name
            path.write_text(body, encoding="utf-8")
            path.chmod(path.stat().st_mode | stat.S_IXUSR)
        self.notes = self.work / "notes.md"
        self.notes.write_text("合成发布说明\n", encoding="utf-8")
        self.asset = self.work / "asset.bin"
        self.asset.write_bytes(b"synthetic asset")

    def run_publish(self, **extra: str) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        env.update(
            PATH=f"{self.bin}:{env['PATH']}",
            FAKE_TARGET=TARGET,
            FAKE_OTHER=OTHER,
            GH_LOG=str(self.work / "gh.log"),
            GH_CREATED=str(self.work / "created"),
            **extra,
        )
        return subprocess.run(
            [str(SCRIPT), "android-v1.2.3", TARGET, "Android 1.2.3", str(self.notes), str(self.asset)],
            cwd=self.work,
            env=env,
            capture_output=True,
            text=True,
        )

    def test_annotated_tag_uses_peeled_commit(self) -> None:
        result = self.run_publish(FAKE_TAG_STATE="annotated", FAKE_RELEASE_STATUS="404")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue((self.work / "created").exists())

    def test_tag_mismatch_is_rejected_before_release_api(self) -> None:
        result = self.run_publish(FAKE_TAG_STATE="mismatch", FAKE_RELEASE_STATUS="200")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(OTHER, result.stderr)
        log = self.work / "gh.log"
        self.assertFalse(log.exists(), "tag mismatch must stop before any GitHub API call")

    def test_missing_tag_is_rejected(self) -> None:
        result = self.run_publish(FAKE_TAG_STATE="missing")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("not found on origin", result.stderr)

    def test_remote_tag_failure_is_not_treated_as_missing_tag(self) -> None:
        result = self.run_publish(FAKE_GIT_FAILURE="1")
        self.assertEqual(result.returncode, 7)
        self.assertIn("synthetic git transport failure", result.stderr)

    def test_release_api_failure_is_reported_and_not_created(self) -> None:
        result = self.run_publish(FAKE_RELEASE_STATUS="403")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("403", result.stderr)
        self.assertFalse((self.work / "created").exists())


if __name__ == "__main__":
    unittest.main()
