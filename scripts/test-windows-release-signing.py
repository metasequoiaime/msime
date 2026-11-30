#!/usr/bin/env python3
"""执行发布签名策略，验证无凭据构建、只认 windows-v tag 或 main 上的手动发版，以及显式配置失败。"""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "platforms/windows/scripts/select-release-signing.sh"
WORKFLOW = ROOT / ".github/workflows/release-windows.yml"


class SigningPolicyTests(unittest.TestCase):
    def select(self, success=True, **overrides):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "outputs"
            env = {**os.environ, "PROVIDER": "simplysign", "PUBLISH": "true", "TEST": "false", "GITHUB_REF_NAME": "windows-v1.2.3-beta.1", "GITHUB_REF_TYPE": "tag", "RELEASE_TAG": "windows-v1.2.3-beta.1", "GITHUB_REPOSITORY": "metasequoiaime/msime", "SSIGN_SHA256": "a" * 64, "CERTIFICATE_THUMBPRINT": "b" * 40, "TOKEN_SET": "true", "ORGANIZATION": "synthetic-org", "PROJECT": "synthetic-project", "POLICY": "release-signing", "GITHUB_OUTPUT": str(output), **overrides}
            result = subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=10)
            self.assertEqual(result.returncode == 0, success, result.stdout + result.stderr)
            values = dict(line.split("=", 1) for line in output.read_text().splitlines()) if output.exists() else {}
            if not success:
                self.assertEqual(values, {}, "配置错误不能产生可继续发布的输出")
            return values

    def test_simplysign_release_tags(self):
        for tag in ("windows-v1.2.3", "windows-v1.2.3-beta.1"):
            with self.subTest(tag=tag):
                self.assertEqual(self.select(GITHUB_REF_NAME=tag, RELEASE_TAG=tag), {"simplysign": "true", "signpath": "false", "policy": ""})

    def test_simplysign_release_dispatched_on_main(self):
        # 在 main 上手动发版：ref 是 main，要发的 tag 由 release-ref.py 算出，发布前才打。
        for tag in ("windows-v1.2.3", "windows-v1.2.3-beta"):
            with self.subTest(tag=tag):
                self.assertEqual(self.select(GITHUB_REF_NAME="main", GITHUB_REF_TYPE="branch", RELEASE_TAG=tag), {"simplysign": "true", "signpath": "false", "policy": ""})

    def test_simplysign_rejects_untrusted_source(self):
        for change in ({"GITHUB_REF_NAME": "main", "GITHUB_REF_TYPE": "branch", "RELEASE_TAG": ""}, {"GITHUB_REF_NAME": "feature/test", "GITHUB_REF_TYPE": "branch"},
                       {"GITHUB_REF_NAME": "windows7-v1.2.3", "RELEASE_TAG": "windows7-v1.2.3"}, {"GITHUB_REF_NAME": "linux-v1.2.3", "RELEASE_TAG": "linux-v1.2.3"},
                       {"GITHUB_REF_NAME": "windows-v1.2.4"}, {"GITHUB_REF_NAME": "main", "GITHUB_REF_TYPE": "branch", "RELEASE_TAG": "linux-v1.2.3"},
                       {"GITHUB_REPOSITORY": "synthetic/fork"}):
            with self.subTest(change=change):
                self.select(success=False, **change)

    def test_simplysign_requires_pins(self):
        for change in ({"SSIGN_SHA256": ""}, {"SSIGN_SHA256": "not-a-hash"}, {"CERTIFICATE_THUMBPRINT": ""}, {"CERTIFICATE_THUMBPRINT": "bad"}):
            with self.subTest(change=change):
                self.select(success=False, **change)

    def test_unsigned_build_needs_no_signing_configuration(self):
        self.assertEqual(self.select(PUBLISH="false", SSIGN_SHA256="", CERTIFICATE_THUMBPRINT="", TOKEN_SET="false", GITHUB_REF_NAME="feature/test"), {"simplysign": "false", "signpath": "false", "policy": ""})

    def test_unconfigured_provider_preserves_unsigned_release(self):
        self.assertEqual(self.select(PROVIDER="")["simplysign"], "false")

    def test_signpath_signs_release_tags_only(self):
        self.assertEqual(self.select(PROVIDER="signpath"), {"simplysign": "false", "signpath": "true", "policy": "release-signing"})
        self.assertEqual(self.select(PROVIDER="signpath", GITHUB_REF_NAME="feature/test", GITHUB_REF_TYPE="branch")["signpath"], "false")
        self.assertEqual(self.select(PROVIDER="signpath", GITHUB_REF_NAME="main", GITHUB_REF_TYPE="branch", RELEASE_TAG="")["signpath"], "false")
        self.assertEqual(self.select(PROVIDER="signpath", GITHUB_REF_NAME="main", GITHUB_REF_TYPE="branch", RELEASE_TAG="windows-v1.2.3"), {"simplysign": "false", "signpath": "true", "policy": "release-signing"})
        for change in ({"TOKEN_SET": "false"}, {"ORGANIZATION": ""}, {"PROJECT": ""}, {"POLICY": ""}):
            with self.subTest(change=change):
                self.select(success=False, PROVIDER="signpath", **change)

    def test_signpath_test_overrides_provider_and_publish(self):
        self.assertEqual(self.select(TEST="true", PUBLISH="false", GITHUB_REF_NAME="feature/test", SSIGN_SHA256=""), {"simplysign": "false", "signpath": "true", "policy": "test-signing"})

    def test_unknown_provider_fails(self):
        self.select(success=False, PROVIDER="unknown")


class SimplySignArtifactTests(unittest.TestCase):
    def test_signed_artifact_has_a_unique_name_and_is_selected_explicitly(self):
        workflow = WORKFLOW.read_text(encoding="utf-8")
        package_simplysign = workflow.split("  package-simplysign:\n", 1)[1].split("  package:\n", 1)[0]
        self.assertIn(
            "name: msime-simplysign-windows-${{ matrix.edition }}-${{ needs.release.outputs.version }}",
            package_simplysign,
        )
        self.assertNotIn(
            "name: msime-windows-${{ matrix.edition }}-${{ needs.release.outputs.version }}",
            package_simplysign,
        )
        package = workflow.split("  package:\n", 1)[1].split("  # 所选版本的安装包合成一次 SignPath", 1)[0]
        self.assertIn(
            "name: msime-simplysign-windows-${{ matrix.edition }}-${{ needs.release.outputs.version }}",
            package,
        )
        coexistence = workflow.split("  coexistence:\n", 1)[1].split("  # 同一个安装包", 1)[0]
        self.assertIn("pattern: msime-simplysign-windows-*-${{ needs.release.outputs.version }}", coexistence)
        self.assertIn("needs.source.outputs.simplysign == 'true'", coexistence)
        arm64 = workflow.split("  arm64:\n", 1)[1].split("  publish:\n", 1)[0]
        self.assertIn(
            "name: msime-simplysign-windows-${{ matrix.edition }}-${{ needs.release.outputs.version }}",
            arm64,
        )
        publish = workflow.split("  publish:\n", 1)[1]
        self.assertIn("pattern: msime-simplysign-windows-*-${{ needs.release.outputs.version }}", publish)


if __name__ == "__main__":
    unittest.main()
