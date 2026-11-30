#!/usr/bin/env python3
"""决定一次 Release 工作流运行发布什么：由触发它的 ref 推出版本号、发布名、是否预发布和是否发布。

发版就是推 tag（AGENTS.md「发版」）：
- ref 是 `refs/tags/<前缀>X.Y.Z`：正式版，发布名 `X.Y.Z`，不是预发布。
- ref 是 `refs/tags/<前缀>X.Y.Z-beta.N`（N 从 1 起，不带前导零）或兼容旧 tag 的 `<前缀>X.Y.Z-beta`：测试版，发布名带这个后缀，一律是预发布。`--stable-only` 的工作流（crates.io、npm、Windows 7 这类没有测试版通道的）不接受它。
- tag 运行在构建前核对两件事，任一不符就失败、什么都不发：tag 里的 `X.Y.Z` 等于被打 tag 的提交里的版本号（`--version-file` 或 `--tree-version`；网页引擎和打包工具没有仓库内的版本号，只核对第二条），被打 tag 的提交是 `origin/main` 的祖先。手动输入的 version 不为空时也必须等于它。
- 在 main 上手动触发、把 release 下拉选成测试版或正式版（环境变量 RELEASE_INPUT）：这次运行自己发版。tag 按版本号算出：正式版 `<前缀>X.Y.Z`，测试版是远端已有的 `-beta.N` 里最大的 N 加一，「测试版（不带编号）」是 `<前缀>X.Y.Z-beta`，规则与 `scripts/release-pr.sh --tag` 相同：已经发过正式版的版本号不再打测试版，Android 每个 X.Y.Z 只打一个测试版，`--stable-only` 的只发正式版，算出的 tag 在远端已经存在、指向别的提交时失败；同一类 tag 已经指向这次构建的提交时沿用它（重跑打完 tag 后失败的运行），release 原地覆盖。tag 不存在时，由发布作业在发布前调用 `scripts/create-release-tag.sh` 用 GITHUB_TOKEN 打在这次构建的提交上；GITHUB_TOKEN 推的 tag 不产生 push 事件，所以不会再起一次推 tag 的发布。网页引擎和打包工具的版本号不在仓库里，这样发版时必须填 version。
- 别的 ref（分支、PR、nightly.yml 的复用调用）只构建不发布：版本号取手动输入或仓库内的版本号，发布名就是版本号，tag 为空。release 选了要发版却不在 main 上时失败，不悄悄退回只构建。

发布与否：tag 运行发布，除非手动触发时把 publish 输入设成 false（环境变量 PUBLISH_INPUT；推 tag 的运行没有输入，为空）。在 tag 上手动触发时 release 下拉不起作用，发不发看 publish。别的 ref 只有上面那种 main 上的发版才发布，publish 输入为 true 时只提示一句。

用法：release-ref.py --prefix <tag 前缀> [--version-file <文件> | --tree-version <X.Y.Z>] [--requested <X.Y.Z>] [--stable-only]
读 GITHUB_REF、PUBLISH_INPUT 和 RELEASE_INPUT；把 version、release、tag、prerelease、publish 逐行写成 key=value，写到 stdout，并追加到 GITHUB_OUTPUT（设置了的话）。
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import re
import subprocess
import sys


VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")
TAG_RELEASE = re.compile(r"(?P<version>[0-9]+\.[0-9]+\.[0-9]+)(?P<suffix>-beta(?:\.[1-9][0-9]*)?)?")
MAIN = "refs/remotes/origin/main"
# 手动触发的 release 下拉：工作流里写的是这几个中文选项，空值（推 tag、nightly 的复用调用）等于不发布。
RELEASE_CHOICES = {"": "none", "不发布": "none", "测试版": "beta", "测试版（不带编号）": "beta-bare", "正式版": "stable"}


class ReleaseRefError(Exception):
    pass


def git(*args: str, check: bool = True) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", *args], check=check, capture_output=True, text=True)


def ensure_main_history() -> None:
    """取 origin/main 和足够判断祖先关系的历史：浅克隆先补全，否则 merge-base 会把缺历史当成不是祖先。"""
    unshallow = ["--unshallow"] if git("rev-parse", "--is-shallow-repository").stdout.strip() == "true" else []
    fetched = git("fetch", "--quiet", "--no-tags", *unshallow, "origin", f"+refs/heads/main:{MAIN}", check=False)
    if fetched.returncode != 0:
        raise ReleaseRefError(f"取不到 origin/main，无法核对 tag 是否在 main 上：{fetched.stderr.strip()}")


def is_on_main(commit: str = "HEAD") -> bool:
    ensure_main_history()
    return git("merge-base", "--is-ancestor", commit, MAIN, check=False).returncode == 0


def remote_tags(prefix: str) -> dict[str, str]:
    """远端上以 prefix 开头的全部 tag 和各自指向的提交（附注 tag 取 ^{} 那一行）。不取本地 tag：checkout 可能没取 tag，也可能是别人留下的。"""
    repository = os.environ.get("GITHUB_REPOSITORY", "")
    remote = f"https://github.com/{repository}.git" if repository else "origin"
    listed = git("ls-remote", "--tags", remote, f"refs/tags/{prefix}*", check=False)
    if listed.returncode != 0:
        raise ReleaseRefError(f"取不到远端的 {prefix}* tag，无法决定这次发哪个 tag：{listed.stderr.strip()}")
    plain: dict[str, str] = {}
    peeled: dict[str, str] = {}
    for line in listed.stdout.splitlines():
        commit, _, ref = line.partition("\t")
        if not ref.startswith("refs/tags/"):
            continue
        name = ref[len("refs/tags/"):]
        if name.endswith("^{}"):
            peeled[name[:-3]] = commit
        else:
            plain[name] = commit
    return {name: peeled.get(name, commit) for name, commit in plain.items()}


def head_commit() -> str:
    return git("rev-parse", "HEAD").stdout.strip()


def dispatch_tag(prefix: str, version: str, kind: str, stable_only: bool, existing: dict[str, str], head: str) -> tuple[str, str]:
    """main 上手动发版时要打的 tag 和它的 -beta 后缀；规则与 scripts/release-pr.sh --tag 相同。

    同一个提交上已经有这一类 tag 时沿用它，不再报错也不再递增：重跑一次在打完 tag 之后失败的运行（单作业的工作流重跑时会重新算 tag），发的仍是同一个 tag，publish-release.sh 原地覆盖那次的 release，与对这个 tag 手动重跑相同。
    """
    stable = prefix + version
    if kind == "stable":
        if existing.get(stable) == head:
            return stable, ""
        tag, suffix = stable, ""
    else:
        if stable_only:
            raise ReleaseRefError(f"{prefix}* 只发正式版，release 不能选测试版")
        if stable in existing:
            raise ReleaseRefError(f"{stable} 已经发过正式版，测试版要用还没发过正式版的版本号：先经 PR 把版本号加一合进 main")
        betas = {t[len(stable):]: commit for t, commit in existing.items() if t.startswith(stable + "-beta")}
        numbered = {int(m.group(1)): commit for b, commit in betas.items() if (m := re.fullmatch(r"-beta\.([1-9][0-9]*)", b))}
        if kind == "beta-bare":
            if betas.get("-beta") == head:
                return stable + "-beta", "-beta"
        else:
            on_head = [n for n, commit in numbered.items() if commit == head]
            if on_head:
                suffix = f"-beta.{max(on_head)}"
                return stable + suffix, suffix
        if prefix == "android-v" and betas:
            raise ReleaseRefError(f"Android 的预览版通道只比 X.Y.Z，{version} 已经有测试版 {stable}{sorted(betas)[0]}，再发测试版先改版本号")
        suffix = "-beta" if kind == "beta-bare" else f"-beta.{max(numbered, default=0) + 1}"
        tag = stable + suffix
    if tag in existing:
        raise ReleaseRefError(f"{tag} 在远端已经存在、指向别的提交；要重跑它就对这个 tag 手动触发，不要在 main 上再发一次")
    return tag, suffix


def resolve(ref: str, prefix: str, tree_version: str | None, requested: str, publish_input: str,
            stable_only: bool, on_main=is_on_main, release_input: str = "", existing_tags=remote_tags,
            head=head_commit) -> dict[str, str]:
    requested = requested.strip()
    if requested and not VERSION.fullmatch(requested):
        raise ReleaseRefError(f"version 必须是 X.Y.Z，不是 {requested!r}")
    if tree_version is not None and not VERSION.fullmatch(tree_version):
        raise ReleaseRefError(f"仓库里的版本号不是 X.Y.Z：{tree_version!r}")
    release_input = release_input.strip()
    if release_input not in RELEASE_CHOICES:
        raise ReleaseRefError(f"release 只能是 {'、'.join(c for c in RELEASE_CHOICES if c)}，不是 {release_input!r}")
    kind = RELEASE_CHOICES[release_input]

    if not ref.startswith("refs/tags/") and kind != "none":
        if ref != "refs/heads/main":
            raise ReleaseRefError(f"release 选了 {release_input}，但这次运行在 {ref or '（空）'} 上；只能在 main 上手动发版")
        if tree_version is not None and requested and requested != tree_version:
            raise ReleaseRefError(f"手动输入的 version {requested} 与 main 上的版本号 {tree_version} 不一致；发版时 version 留空，或先经 PR 改版本号")
        version = tree_version or requested
        if not version:
            raise ReleaseRefError("这个工作流的版本号不在仓库里，在 main 上发版时要填 version")
        if not on_main():
            raise ReleaseRefError("这次构建的提交不是 origin/main 的祖先；只发布已经合进 main 的提交")
        tag, suffix = dispatch_tag(prefix, version, kind, stable_only, existing_tags(prefix), head())
        print(f"::notice::在 main 上手动发版：这次构建通过后发布 {tag}，tag 由发布作业打在这次构建的提交上", file=sys.stderr)
        return {"version": version, "release": version + suffix, "tag": tag,
                "prerelease": "true" if suffix else "false", "publish": "true"}

    if not ref.startswith("refs/tags/"):
        version = requested or tree_version or ""
        if publish_input == "true":
            print(f"::notice::{ref} 不是 {prefix}X.Y.Z 这样的发布 tag，这次只构建、不发布。发版是在 main 上推 tag，或在 main 上手动触发时把 release 下拉选成测试版或正式版（AGENTS.md「发版」）。", file=sys.stderr)
        return {"version": version, "release": version, "tag": "", "prerelease": "false", "publish": "false"}

    tag = ref[len("refs/tags/"):]
    if not tag.startswith(prefix):
        raise ReleaseRefError(f"这个工作流只发布 {prefix}* tag，不是 {tag}")
    match = TAG_RELEASE.fullmatch(tag[len(prefix):])
    if not match:
        allowed = f"{prefix}X.Y.Z" if stable_only else f"{prefix}X.Y.Z 或 {prefix}X.Y.Z-beta.N（N 从 1 起）"
        raise ReleaseRefError(f"tag {tag} 不是 {allowed}")
    version, suffix = match.group("version"), match.group("suffix") or ""
    if suffix and stable_only:
        raise ReleaseRefError(f"{prefix}* 只发正式版，tag {tag} 带了 {suffix}")
    if tree_version is not None and tree_version != version:
        raise ReleaseRefError(f"tag {tag} 的版本号是 {version}，被打 tag 的提交里的版本号是 {tree_version}；先经 PR 把版本号改成 {version} 合进 main，再在那个提交上打 tag")
    if requested and requested != version:
        raise ReleaseRefError(f"手动输入的 version {requested} 与 tag {tag} 不一致；对 tag 手动触发时 version 留空")
    if not on_main():
        raise ReleaseRefError(f"tag {tag} 指向的提交不是 origin/main 的祖先；只发布已经合进 main 的提交")
    if kind != "none":
        print(f"::notice::这次运行在 tag {tag} 上，release 下拉不起作用；发不发布看 publish 输入", file=sys.stderr)
    publish = "false" if publish_input == "false" else "true"
    return {"version": version, "release": version + suffix, "tag": tag,
            "prerelease": "true" if suffix else "false", "publish": publish}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--prefix", required=True, help="tag 前缀，例如 android-v")
    source = parser.add_mutually_exclusive_group()
    source.add_argument("--version-file", type=Path, help="被打 tag 的提交里记版本号的文件")
    source.add_argument("--tree-version", help="被打 tag 的提交里的版本号（从 Cargo.toml 这类文件读出来的）")
    parser.add_argument("--requested", default="", help="手动触发时输入的 version")
    parser.add_argument("--stable-only", action="store_true", help="不接受 -beta tag")
    args = parser.parse_args()

    tree_version = args.tree_version
    if args.version_file is not None:
        tree_version = args.version_file.read_text(encoding="utf-8").strip()
    try:
        outputs = resolve(os.environ.get("GITHUB_REF", ""), args.prefix, tree_version, args.requested,
                          os.environ.get("PUBLISH_INPUT", ""), args.stable_only,
                          release_input=os.environ.get("RELEASE_INPUT", ""))
    except ReleaseRefError as error:
        print(f"::error::{error}", file=sys.stderr)
        return 1
    lines = "".join(f"{key}={value}\n" for key, value in outputs.items())
    sys.stdout.write(lines)
    if os.environ.get("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
            output.write(lines)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
