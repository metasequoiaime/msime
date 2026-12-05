#!/usr/bin/env python3
"""scripts/test-android-zh-tw-i18n.py 的回歸測試。

每個案例都在暫存工作樹上跑真正的 CLI（subprocess），以 exit code 判定：
  --help                  -> 0
  乾淨                    -> 0
  edition 缺鍵 / 多鍵     -> 1
  主檔缺鍵                -> 1
  注入簡體字              -> 1
  還原                    -> 0
"""
import importlib.util
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT = REPO_ROOT / "scripts/test-android-zh-tw-i18n.py"
ANDROID = Path("platforms/android")
EDITION = "pinyin"


class CheckerFixtureTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.root = Path(self._tmp.name)
        self._copy_tree()

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def _copy_tree(self) -> None:
        files = [
            ANDROID / "res/values/strings.xml",
            ANDROID / "res/values-zh-rTW/strings.xml",
            ANDROID / "java/app/msime/android/ZhTwTextCatalog.java",
            ANDROID / f"editions/{EDITION}/res/values/strings.xml",
            ANDROID / f"editions/{EDITION}/res/values-zh-rTW/strings.xml",
            Path("scripts/data/zh-tw-s2t-self-map.txt"),
            Path("scripts/data/zh-tw-ambiguous-phrases.txt"),
        ]
        for rel in files:
            dst = self.root / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(REPO_ROOT / rel, dst)

    def _run(self, *args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--root", str(self.root), *args],
            capture_output=True,
            text=True,
        )

    def _edition_tw(self) -> Path:
        return self.root / ANDROID / f"editions/{EDITION}/res/values-zh-rTW/strings.xml"

    def _main_tw(self) -> Path:
        return self.root / ANDROID / "res/values-zh-rTW/strings.xml"

    def test_help_exits_zero(self) -> None:
        proc = self._run("--help")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("--root", proc.stdout)

    def test_clean_tree_exits_zero(self) -> None:
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_missing_edition_key_exits_one(self) -> None:
        path = self._edition_tw()
        text = path.read_text(encoding="utf-8")
        text = text.replace('    <string name="app_name">水杉拼音</string>\n', "")
        path.write_text(text, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("缺少鍵名", proc.stdout)

    def test_extra_edition_key_exits_one(self) -> None:
        path = self._edition_tw()
        text = path.read_text(encoding="utf-8")
        text = text.replace("</resources>", '    <string name="extra_key">多餘</string>\n</resources>')
        path.write_text(text, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("多餘鍵名", proc.stdout)

    def test_missing_main_key_exits_one(self) -> None:
        path = self._main_tw()
        text = path.read_text(encoding="utf-8")
        text = text.replace('    <string name="app_name">水杉輸入法</string>\n', "")
        path.write_text(text, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("缺少鍵名", proc.stdout)

    def test_pr_added_key_missing_in_tw_exits_one(self) -> None:
        # PR 新增的 key（只在 values/strings.xml）：zh-rTW 沒跟上就要失敗。
        path = self.root / ANDROID / "res/values/strings.xml"
        text = path.read_text(encoding="utf-8")
        path.write_text(
            text.replace("</resources>", '    <string name="rsi75_added_key">新增</string>\n</resources>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("缺少鍵名", proc.stdout)
        self.assertIn("rsi75_added_key", proc.stdout)

    def test_placeholder_mismatch_exits_one(self) -> None:
        # upstream 已有 key，但翻譯掉了預留位置。
        path = self._main_tw()
        text = path.read_text(encoding="utf-8")
        self.assertIn("版本 %1$s (%2$s)", text)
        path.write_text(text.replace("版本 %1$s (%2$s)", "版本 %1$s", 1), encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("預留位置不一致", proc.stdout)
        self.assertIn("about_version", proc.stdout)

    def test_untranslatable_key_not_required(self) -> None:
        # translatable="false" 的 key 不需要 zh-rTW 翻譯。
        path = self.root / ANDROID / "res/values/strings.xml"
        text = path.read_text(encoding="utf-8")
        path.write_text(
            text.replace(
                "</resources>",
                '    <string name="rsi75_not_translatable" translatable="false">METASEQUOIA</string>\n</resources>',
            ),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_injected_char_missed_by_legacy_rule_exits_one(self) -> None:
        # 后 在舊手寫白名單裡（舊規則會漏），新規則必須抓到。
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        path.write_text(
            original.replace('    <string name="app_name">水杉輸入法</string>',
                             '    <string name="app_name">水杉輸入法后</string>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("簡體字元殘留：后", proc.stdout)
        self.assertIn("legacy=miss new=flag", proc.stdout)

        path.write_text(original, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    @unittest.skipUnless(importlib.util.find_spec("opencc"), "需要 pip install opencc")
    def test_verify_evidence_matches_checked_in_map(self) -> None:
        proc = self._run("--verify-evidence")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertIn("evidence ok", proc.stdout)
        self.assertIn("fixture 取樣 5/5 在 OpenCC s2t 對照表內", proc.stdout)
        self.assertIn("zh-tw-ambiguous-phrases.txt 片語級證據一致", proc.stdout)

    def test_ambiguous_phrases_not_flagged(self) -> None:
        # 一對多映射的合法詞境（准許／批准／皇后／公里）不得誤報。
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        path.write_text(
            original.replace('    <string name="app_name">水杉輸入法</string>',
                             '    <string name="app_name">准許批准皇后公里</string>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertNotIn("簡體字元殘留", proc.stdout)

        path.write_text(original, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

    def test_ambiguous_char_outside_whitelisted_phrase_still_flagged(self) -> None:
        # 白名單只放行片語內的位置：皇后 合法，但 标准 的 准 仍要抓。
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        path.write_text(
            original.replace('    <string name="app_name">水杉輸入法</string>',
                             '    <string name="app_name">皇后标准</string>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("簡體字元殘留：准标", proc.stdout)

        path.write_text(original, encoding="utf-8")

    def test_ambiguous_char_in_non_whitelisted_context_still_flagged(self) -> None:
        # 不准／里面 不在白名單（正確寫法為 不準／裏面），仍必須判定。
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        for value, expected in (("不准", "准"), ("里面", "里")):
            path.write_text(
                original.replace('    <string name="app_name">水杉輸入法</string>',
                                 f'    <string name="app_name">{value}</string>'),
                encoding="utf-8",
            )
            proc = self._run()
            self.assertEqual(proc.returncode, 1, proc.stdout)
            self.assertIn(f"簡體字元殘留：{expected}", proc.stdout)
        path.write_text(original, encoding="utf-8")

    def test_empty_string_value_is_clean(self) -> None:
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        path.write_text(
            original.replace('    <string name="app_name">水杉輸入法</string>',
                             '    <string name="app_name"></string>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)

        path.write_text(original, encoding="utf-8")

    def test_injected_simplified_char_exits_one_then_restores(self) -> None:
        path = self._main_tw()
        original = path.read_text(encoding="utf-8")
        path.write_text(
            original.replace('    <string name="app_name">水杉輸入法</string>',
                             '    <string name="app_name">准</string>'),
            encoding="utf-8",
        )
        proc = self._run()
        self.assertEqual(proc.returncode, 1, proc.stdout)
        self.assertIn("簡體字元殘留", proc.stdout)

        path.write_text(original, encoding="utf-8")
        proc = self._run()
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
