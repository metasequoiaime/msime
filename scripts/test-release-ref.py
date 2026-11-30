#!/usr/bin/env python3
"""release-ref.py 的契约：推 tag 发版，正式版和 -beta.N 测试版的发布名、预发布标记，版本号与 main 祖先关系的核对，非 tag 运行只构建不发布，以及在 main 上手动触发、用 release 下拉发版时算出的 tag。另核对每个 Release 工作流都由自己前缀的 tag 触发、经它决定是否发布、有 release 下拉并在发布前经 create-release-tag.sh 确认 tag，不再按分支名加后缀；create-release-tag.sh 只在 tag 不存在时创建，从不移动。"""

import importlib.util
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts/release-ref.py"
SPEC = importlib.util.spec_from_file_location("release_ref", SCRIPT)
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)
# 每个 Release 工作流的 tag 前缀，与 update_check.rs 认的 <平台>-v 前缀和已经发出去的 tag 相同。
PREFIXES = {
    "release-android.yml": ["android-v"],
    "release-ios.yml": ["ios-v"],
    "release-macos.yml": ["macos-v"],
    "release-linux.yml": ["linux-v"],
    "release-harmony.yml": ["harmony-v"],
    "release-windows.yml": ["windows-v"],
    "release-windows7.yml": ["windows7-v"],
    "release-web-engine.yml": ["web-engine-v"],
    "release-pack-tool.yml": ["pack-tool-v"],
    "release-engine-capi.yml": ["msime-engine-capi-v"],
    "release-engine-crates.yml": ["msime-engine-v", "msime-engine-capi-v"],
    "release-script-sdk.yml": ["script-sdk-v"],
}


HEAD = "f" * 40
OTHER = "0" * 40


def resolve(ref, tree="1.2.3", requested="", publish="", stable_only=False, on_main=True, release="", tags=(), prefix="android-v"):
    # tags 是远端已有的 tag：列表里的都指向别的提交，字典给出各自指向的提交（HEAD 是这次构建的提交）。
    existing = dict(tags) if isinstance(tags, dict) else {t: OTHER for t in tags}
    return MODULE.resolve(ref, prefix, tree, requested, publish, stable_only, on_main=lambda: on_main,
                          release_input=release, existing_tags=lambda _prefix: existing, head=lambda: HEAD)


class ResolveTests(unittest.TestCase):
    def test_a_plain_tag_is_a_published_final_release(self):
        self.assertEqual(resolve("refs/tags/android-v1.2.3"),
                         {"version": "1.2.3", "release": "1.2.3", "tag": "android-v1.2.3", "prerelease": "false", "publish": "true"})

    def test_beta_tags_are_published_prereleases_with_the_suffix(self):
        for suffix in ("-beta.1", "-beta.2", "-beta.10", "-beta"):
            out = resolve(f"refs/tags/android-v1.2.3{suffix}")
            self.assertEqual((out["version"], out["release"], out["prerelease"], out["publish"]),
                             ("1.2.3", f"1.2.3{suffix}", "true", "true"), suffix)

    def test_other_suffixes_and_prefixes_are_refused(self):
        for tag in ("android-v1.2.3-alpha", "android-v1.2.3-beta.0", "android-v1.2.3-beta.01", "android-v1.2.3-beta.",
                    "android-v1.2.3-beta.1.2", "android-v1.2.3-beta1", "android-v1.2.3-rc.1", "android-v1.2",
                    "android-1.2.3", "ios-v1.2.3", "nightly"):
            with self.assertRaises(MODULE.ReleaseRefError, msg=tag):
                resolve(f"refs/tags/{tag}")

    def test_stable_only_workflows_refuse_betas(self):
        self.assertEqual(resolve("refs/tags/android-v1.2.3", stable_only=True)["publish"], "true")
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/tags/android-v1.2.3-beta.1", stable_only=True)

    def test_the_tag_must_match_the_version_in_the_commit(self):
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "1.2.4"):
            resolve("refs/tags/android-v1.2.4")
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/tags/android-v1.2.3", requested="1.2.4")
        self.assertEqual(resolve("refs/tags/android-v1.2.3", requested="1.2.3")["release"], "1.2.3")
        # 没有仓库内版本号的工作流（网页引擎、打包工具）只核对祖先关系。
        self.assertEqual(resolve("refs/tags/android-v9.9.9", tree=None)["version"], "9.9.9")

    def test_the_tagged_commit_must_be_on_main(self):
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "origin/main"):
            resolve("refs/tags/android-v1.2.3", on_main=False)

    def test_a_tag_dispatch_with_publish_off_only_builds(self):
        self.assertEqual(resolve("refs/tags/android-v1.2.3", publish="false")["publish"], "false")
        self.assertEqual(resolve("refs/tags/android-v1.2.3", publish="true")["publish"], "true")

    def test_branches_only_build(self):
        for ref in ("refs/heads/main", "refs/heads/feature", "refs/pull/1/merge", ""):
            for publish in ("", "true", "false"):
                self.assertEqual(resolve(ref, publish=publish),
                                 {"version": "1.2.3", "release": "1.2.3", "tag": "", "prerelease": "false", "publish": "false"})
        self.assertEqual(resolve("refs/heads/main", requested="2.0.0")["version"], "2.0.0")
        self.assertEqual(resolve("refs/heads/main", tree=None)["version"], "")

    def test_malformed_versions_are_refused(self):
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/heads/main", requested="1.2")
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/heads/main", tree="1.2.3-beta")


    def test_branches_only_build_when_the_dropdown_says_so(self):
        for choice in ("", "不发布"):
            self.assertEqual(resolve("refs/heads/main", release=choice)["publish"], "false", choice)


class DispatchReleaseTests(unittest.TestCase):
    """在 main 上手动触发、release 下拉选了测试版或正式版：这次运行自己发版，tag 由版本号和远端已有的 tag 算出。"""

    def test_a_stable_dispatch_on_main_publishes_the_version_tag(self):
        self.assertEqual(resolve("refs/heads/main", release="正式版", tags=["android-v1.2.2"]),
                         {"version": "1.2.3", "release": "1.2.3", "tag": "android-v1.2.3", "prerelease": "false", "publish": "true"})

    def test_a_beta_dispatch_takes_the_next_number(self):
        out = resolve("refs/heads/main", release="测试版", tags=["ios-v1.2.3-beta.1", "ios-v1.2.3-beta.3", "ios-v1.2.2"], prefix="ios-v")
        self.assertEqual((out["tag"], out["release"], out["prerelease"], out["publish"]), ("ios-v1.2.3-beta.4", "1.2.3-beta.4", "true", "true"))
        self.assertEqual(resolve("refs/heads/main", release="测试版", prefix="ios-v")["tag"], "ios-v1.2.3-beta.1")
        # 不带编号的旧 tag 不占编号。
        self.assertEqual(resolve("refs/heads/main", release="测试版", tags=["ios-v1.2.3-beta"], prefix="ios-v")["tag"], "ios-v1.2.3-beta.1")

    def test_a_bare_beta_dispatch_takes_the_unnumbered_suffix_once(self):
        out = resolve("refs/heads/main", release="测试版（不带编号）", prefix="linux-v")
        self.assertEqual((out["tag"], out["release"], out["prerelease"]), ("linux-v1.2.3-beta", "1.2.3-beta", "true"))
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "已经存在"):
            resolve("refs/heads/main", release="测试版（不带编号）", tags=["linux-v1.2.3-beta"], prefix="linux-v")

    def test_no_beta_after_the_final_release_and_no_second_android_beta(self):
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "正式版"):
            resolve("refs/heads/main", release="测试版", tags=["ios-v1.2.3"], prefix="ios-v")
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "Android"):
            resolve("refs/heads/main", release="测试版", tags=["android-v1.2.3-beta.1"])
        self.assertEqual(resolve("refs/heads/main", release="测试版", tags=["android-v1.2.2-beta.1"])["tag"], "android-v1.2.3-beta.1")

    def test_an_existing_tag_or_a_stable_only_beta_is_refused(self):
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "已经存在"):
            resolve("refs/heads/main", release="正式版", tags=["android-v1.2.3"])
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/heads/main", release="测试版", stable_only=True)

    def test_only_main_may_release_and_never_silently_falls_back_to_a_build(self):
        for ref in ("refs/heads/feature", "refs/pull/1/merge", ""):
            with self.assertRaisesRegex(MODULE.ReleaseRefError, "main", msg=ref):
                resolve(ref, release="正式版")
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "origin/main"):
            resolve("refs/heads/main", release="正式版", on_main=False)

    def test_the_version_comes_from_the_repository_or_the_input_when_there_is_none(self):
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "1.2.4"):
            resolve("refs/heads/main", release="正式版", requested="1.2.4")
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "version"):
            resolve("refs/heads/main", release="正式版", tree=None)
        self.assertEqual(resolve("refs/heads/main", release="正式版", tree=None, requested="0.4.0", prefix="web-engine-v")["tag"], "web-engine-v0.4.0")

    def test_a_rerun_on_the_same_commit_reuses_its_tag(self):
        # 单作业的工作流重跑时重新算 tag：打完 tag 后失败的那次已经留下的 tag 指向同一个提交，沿用它，不再递增也不报错。
        self.assertEqual(resolve("refs/heads/main", release="正式版", tags={"android-v1.2.3": HEAD})["tag"], "android-v1.2.3")
        self.assertEqual(resolve("refs/heads/main", release="测试版", tags={"ios-v1.2.3-beta.1": OTHER, "ios-v1.2.3-beta.2": HEAD}, prefix="ios-v")["tag"], "ios-v1.2.3-beta.2")
        self.assertEqual(resolve("refs/heads/main", release="测试版", tags={"android-v1.2.3-beta.1": HEAD})["release"], "1.2.3-beta.1")
        self.assertEqual(resolve("refs/heads/main", release="测试版（不带编号）", tags={"linux-v1.2.3-beta": HEAD}, prefix="linux-v")["tag"], "linux-v1.2.3-beta")
        # 不带编号的测试版不会被当成要沿用的 -beta.N，反之亦然。
        self.assertEqual(resolve("refs/heads/main", release="测试版", tags={"linux-v1.2.3-beta": HEAD}, prefix="linux-v")["tag"], "linux-v1.2.3-beta.1")
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "已经存在"):
            resolve("refs/heads/main", release="测试版（不带编号）", tags={"linux-v1.2.3-beta": OTHER}, prefix="linux-v")
        # 正式版已经在这个提交上发过，测试版仍然拒绝。
        with self.assertRaisesRegex(MODULE.ReleaseRefError, "正式版"):
            resolve("refs/heads/main", release="测试版", tags={"ios-v1.2.3": HEAD}, prefix="ios-v")

    def test_a_tag_run_ignores_the_dropdown_and_unknown_choices_fail(self):
        self.assertEqual(resolve("refs/tags/android-v1.2.3", release="测试版")["tag"], "android-v1.2.3")
        with self.assertRaises(MODULE.ReleaseRefError):
            resolve("refs/heads/main", release="stable")


@unittest.skipUnless(shutil.which("git"), "git is not installed")
class GitTests(unittest.TestCase):
    """在真的仓库里跑命令行：origin/main 的祖先关系由 git 判断，浅克隆也要判断对。"""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_") and k not in ("GITHUB_OUTPUT", "PUBLISH_INPUT", "RELEASE_INPUT", "GITHUB_REPOSITORY")}
        self.env.update({"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t",
                         "GIT_COMMITTER_EMAIL": "t@example.com", "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"})
        origin = self.root / "origin"
        self.git(self.root, "init", "-q", "-b", "main", str(origin))
        (origin / "version.txt").write_text("1.2.3\n")
        self.git(origin, "add", "version.txt")
        self.git(origin, "commit", "-q", "-m", "1.2.3")
        self.git(origin, "checkout", "-q", "-b", "feature")
        (origin / "version.txt").write_text("1.2.4\n")
        self.git(origin, "commit", "-q", "-am", "1.2.4 off main")
        self.feature = self.git(origin, "rev-parse", "HEAD").strip()
        self.git(origin, "checkout", "-q", "main")
        (origin / "other.txt").write_text("x\n")
        self.git(origin, "add", "other.txt")
        self.git(origin, "commit", "-q", "-m", "second")
        self.origin = origin

    def git(self, cwd, *args):
        return subprocess.run(["git", *args], cwd=cwd, env=self.env, check=True, capture_output=True, text=True).stdout

    def run_script(self, clone, ref, *extra, release=""):
        output = clone / "github-output"
        env = dict(self.env, GITHUB_REF=ref, GITHUB_OUTPUT=str(output), RELEASE_INPUT=release)
        done = subprocess.run([sys.executable, str(SCRIPT), "--prefix", "android-v", "--version-file", "version.txt", *extra],
                              cwd=clone, env=env, capture_output=True, text=True, timeout=60)
        written = output.read_text() if output.exists() else ""
        return done, written

    def clone(self, name, commit, *args):
        clone = self.root / name
        self.git(self.root, "clone", "-q", "--no-local", *args, self.origin.as_uri(), str(clone))
        self.git(clone, "fetch", "-q", "origin", commit)
        self.git(clone, "checkout", "-q", "--detach", commit)
        return clone

    def test_a_tag_on_main_publishes_and_writes_the_outputs(self):
        first = self.git(self.origin, "rev-list", "--max-parents=0", "main").strip()
        clone = self.clone("full", first)
        done, written = self.run_script(clone, "refs/tags/android-v1.2.3-beta.2")
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(done.stdout, written)
        self.assertIn("release=1.2.3-beta.2\n", written)
        self.assertIn("publish=true\n", written)

    def test_a_tag_off_main_fails_even_from_a_shallow_clone(self):
        for name, args in (("full-off", ()), ("shallow-off", ("--depth", "1"))):
            clone = self.clone(name, self.feature, *args)
            done, written = self.run_script(clone, "refs/tags/android-v1.2.4")
            self.assertNotEqual(done.returncode, 0, name)
            self.assertIn("origin/main", done.stderr, name)
            self.assertEqual(written, "", name)

    def test_a_dispatch_on_main_reads_the_remote_tags_and_peels_annotated_ones(self):
        main = self.git(self.origin, "rev-parse", "main").strip()
        first = self.git(self.origin, "rev-list", "--max-parents=0", "main").strip()
        self.git(self.origin, "tag", "-a", "-m", "x", "android-v1.2.2", first)
        clone = self.clone("dispatch", "main")
        done, written = self.run_script(clone, "refs/heads/main", release="测试版")
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("tag=android-v1.2.3-beta.1\n", written)
        # 那次运行打的附注 tag 指向这个提交：重跑沿用它；Android 不能在别的提交上再打第二个。
        self.git(self.origin, "tag", "-a", "-m", "x", "android-v1.2.3-beta.1", main)
        done, written = self.run_script(clone, "refs/heads/main", release="测试版")
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("tag=android-v1.2.3-beta.1\n", written)
        self.git(self.origin, "tag", "-f", "-a", "-m", "x", "android-v1.2.3-beta.1", first)
        done, _ = self.run_script(clone, "refs/heads/main", release="测试版")
        self.assertNotEqual(done.returncode, 0)
        self.assertIn("Android", done.stderr)

    def test_a_shallow_clone_of_main_still_passes(self):
        clone = self.clone("shallow-on", "main", "--depth", "1")
        done, _ = self.run_script(clone, "refs/tags/android-v1.2.3")
        self.assertEqual(done.returncode, 0, done.stderr)


@unittest.skipUnless(shutil.which("bash") and shutil.which("git"), "bash or git is not installed")
class CreateReleaseTagTests(unittest.TestCase):
    """create-release-tag.sh 在一个真的 git 远端上查 tag，建 tag 时调用的 gh 是假的：tag 不在时建附注 tag 和 ref，已在且指向同一个提交时（附注或轻量）什么都不建，指向别处时失败，远端读不到时失败而不是当作不存在。"""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.update({"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t",
                         "GIT_COMMITTER_EMAIL": "t@example.com", "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"})
        self.origin = self.root / "origin"
        self.git(self.root, "init", "-q", "-b", "main", str(self.origin))
        for name in ("first", "second"):
            (self.origin / name).write_text(name)
            self.git(self.origin, "add", name)
            self.git(self.origin, "commit", "-q", "-m", name)
        self.first = self.git(self.origin, "rev-parse", "HEAD~1").strip()
        self.second = self.git(self.origin, "rev-parse", "HEAD").strip()
        self.clone = self.root / "clone"
        self.git(self.root, "clone", "-q", "--no-local", self.origin.as_uri(), str(self.clone))
        self.log = self.root / "calls"
        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        fake = bin_dir / "gh"
        # 真的 gh 遇到 HTTP 错误时把错误正文打到 stdout；这里只模拟建 tag 的两次 POST。
        fake.write_text("#!/usr/bin/env bash\n"
                        "echo \"$*\" >> \"$LOG\"\n"
                        "case \"$*\" in\n"
                        "  *git/tags*) echo bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb ;;\n"
                        "esac\n")
        fake.chmod(0o755)
        self.env.update(PATH=f"{bin_dir}:{self.env['PATH']}", LOG=str(self.log))

    def git(self, cwd, *args):
        return subprocess.run(["git", *args], cwd=cwd, env=self.env, check=True, capture_output=True, text=True).stdout

    def run_script(self, target):
        done = subprocess.run(["bash", str(ROOT / "scripts/create-release-tag.sh"), "macos-v1.2.3", target],
                              cwd=self.clone, env=self.env, capture_output=True, text=True, timeout=60)
        return done, self.log.read_text() if self.log.exists() else ""

    def test_a_missing_tag_is_created_as_an_annotated_tag(self):
        done, calls = self.run_script(self.second)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn(f"git/tags -f tag=macos-v1.2.3 -f message=macos-v1.2.3 -f object={self.second} -f type=commit", calls)
        self.assertIn("git/refs -f ref=refs/tags/macos-v1.2.3 -f sha=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", calls)

    def test_a_tag_on_the_same_commit_is_left_alone_and_fetched(self):
        for kind in (("-a", "-m", "x"), ()):
            with self.subTest(annotated=bool(kind)):
                self.git(self.origin, "tag", "-f", *kind, "macos-v1.2.3", self.second)
                done, calls = self.run_script(self.second)
                self.assertEqual(done.returncode, 0, done.stderr)
                self.assertNotIn("-X POST", calls)
                self.assertEqual(self.git(self.clone, "rev-parse", "macos-v1.2.3^{commit}").strip(), self.second)

    def test_a_tag_on_another_commit_is_never_moved(self):
        self.git(self.origin, "tag", "-a", "-m", "x", "macos-v1.2.3", self.first)
        done, calls = self.run_script(self.second)
        self.assertNotEqual(done.returncode, 0)
        self.assertIn("never moved", done.stderr)
        self.assertNotIn("-X POST", calls)

    def test_an_unreadable_remote_fails_instead_of_creating(self):
        self.git(self.clone, "remote", "set-url", "origin", (self.root / "gone").as_uri())
        done, calls = self.run_script(self.second)
        self.assertNotEqual(done.returncode, 0)
        self.assertNotIn("-X POST", calls)

class WorkflowTests(unittest.TestCase):
    def test_every_release_workflow_is_tag_triggered_and_resolves_through_the_script(self):
        workflows = sorted(p.name for p in (ROOT / ".github/workflows").glob("release-*.yml"))
        self.assertEqual(workflows, sorted(PREFIXES), "a release workflow was added or removed; list its tag prefix here")
        for name, prefixes in PREFIXES.items():
            text = (ROOT / ".github/workflows" / name).read_text(encoding="utf-8")
            trigger = re.search(r"(?m)^on:\n  push:\n    tags: \[(?P<tags>[^\]]*)\]\n", text)
            self.assertIsNotNone(trigger, f"{name} is not triggered by pushing a tag")
            self.assertEqual([t.strip().strip("'\"") for t in trigger.group("tags").split(",")], [p + "*" for p in prefixes], name)
            self.assertTrue("workflow_dispatch:" in text, name)
            # release-engine-crates.yml 按 tag 选前缀（--prefix "$prefix"），其余直接写死自己的前缀。
            for prefix in prefixes:
                self.assertTrue(f"scripts/release-ref.py --prefix {prefix}" in text or (len(prefixes) > 1 and f"prefix={prefix}" in text), f"{name} does not resolve {prefix} tags through release-ref.py")
            # 以前按分支名决定后缀和能不能发布；现在只看 tag。
            for stale in ("develop", "-alpha", "suffix=-beta"):
                self.assertFalse(stale in text, f"{name} still mentions {stale}")

    def test_every_release_workflow_offers_the_release_dropdown_and_makes_sure_of_the_tag(self):
        choices = [c for c in MODULE.RELEASE_CHOICES if c]
        for name in PREFIXES:
            text = (ROOT / ".github/workflows" / name).read_text(encoding="utf-8")
            line = re.search(r"(?m)^  workflow_dispatch:\n    inputs:\n      release: \{(?P<body>.*)\}$", text)
            self.assertIsNotNone(line, f"{name}: the first workflow_dispatch input must be the release dropdown")
            body = line.group("body")
            self.assertIn("default: 不发布", body, f"{name}: a manual run must not release unless asked")
            self.assertIn("type: choice", body, name)
            options = [o.strip() for o in re.search(r"options: \[(?P<o>[^\]]*)\]", body).group("o").split(",")]
            self.assertEqual(options[0], "不发布", name)
            self.assertTrue(set(options) <= set(choices), f"{name}: {options}")
            self.assertIn('RELEASE_INPUT: "${{ inputs.release }}"', text, f"{name} does not hand the dropdown to release-ref.py")
            self.assertIn("bash scripts/create-release-tag.sh", text, f"{name} publishes without making sure of the tag first")
            # create-release-tag.sh 必须用 GITHUB_TOKEN：个人令牌推的 tag 会再触发一次推 tag 的发布。
            for step in re.findall(r"(?ms)^      - name: Create the release tag\n(.*?)(?=^      - |\Z)", text):
                self.assertIn('GH_TOKEN: "${{ github.token }}"', step, name)
                self.assertNotIn("RELEASE_PUBLISH_TOKEN", step, name)

    def test_release_creation_only_targets_the_pushed_tag(self):
        for name in PREFIXES:
            text = (ROOT / ".github/workflows" / name).read_text(encoding="utf-8")
            for line in text.splitlines():
                if "gh release create" in line:
                    self.assertIn("--verify-tag", line, f"{name}: gh release create must publish the existing tag, not create one")


if __name__ == "__main__":
    unittest.main()
