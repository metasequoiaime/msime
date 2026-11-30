# Agent Note: 在 main 上手动触发发布工作流时可以自己打 tag 发版

Status: implemented

## Problem

[只保留 main，发版改为推 tag 触发](2026-11-27-main-only-tag-releases.md) 之后，发版只有一条路：版本号 PR 合进 `main`，再在本机给合并提交打 tag、一次推一个。手动触发（`workflow_dispatch`）在不是 tag 的 ref 上只构建、不发布。维护者在 GitHub 网页上对 `main` 手动跑 `Release macOS`，得到的只是 workflow artifact，没有发布页，也没有应用内更新。维护者要的是：所有发布工作流的手动触发都能直接把版本发出去，用下拉菜单选。

推 tag 这条路本身还有两个只在推 tag 时才有的坑：一次推上去超过三个 tag 时 GitHub 不产生 push 事件；Windows 签名 runner 组的白名单只收具体的 ref，每推一个 `windows-v` tag 都要先用 `admin:org` 权限把它加进去。

## Decision

- **每个 `release-*.yml` 的手动触发，第一项都是下拉菜单 `release`。** 默认值是「不发布」。可选项按工作流不同：
  - 应用：「测试版」「正式版」。
  - Windows、Linux、HarmonyOS：另加「测试版（不带编号）」，这三个平台已装的旧客户端只认不带编号的 `-beta`。
  - 只发正式版的（Windows 7、网页引擎、引擎 crate、C 接口、脚本 SDK）：只有「正式版」。
  - 默认值不发布是为了防止误点：正式版一旦发出，应用内更新就会推给所有用户。
- **`scripts/release-ref.py` 负责算 tag。** 环境变量 `RELEASE_INPUT` 是下拉的值。ref 是 `refs/heads/main`、并且选了测试版或正式版时，它按仓库里的版本号和远端已有的 tag 算出这次要发的 tag，输出 `publish=true`。规则与 `scripts/release-pr.sh --tag` 相同：
  - 正式版是 `<前缀>X.Y.Z`。
  - 测试版是远端 `-beta.N` 里最大的 N 加一；不带编号的旧 tag 不占编号。
  - 「测试版（不带编号）」是 `<前缀>X.Y.Z-beta`。
  - 已经发过正式版的版本号不再打测试版。
  - Android 每个 `X.Y.Z` 只打一个测试版。
  - `--stable-only` 的工作流不接受测试版。
  - 算出的 tag 已经在远端、并且指向别的提交时失败。同一类 tag 已经指向这次构建的提交时沿用它，不报错也不递增。iOS、macOS、HarmonyOS、脚本 SDK、crate 这些单作业工作流，在打完 tag 之后失败、点了 Re-run 时会重新算 tag，沿用之后发的仍是同一个 tag，`publish-release.sh` 原地覆盖那次的 release；否则测试版会在同一个提交上再打一个 `-beta.N+1`，正式版会报「已经存在」。
  - 版本号不在仓库里的网页引擎和打包工具，发版时必须填 `version`。
  - 下拉选了要发版、ref 却不是 `main` 时失败，不悄悄退回只构建。
  - ref 是 tag 时下拉不起作用，发不发看原来的 `publish` 输入。
- **tag 由发布作业在发布前打。** 构建全部通过后，发布作业先跑 `scripts/create-release-tag.sh <tag> <提交>`，再照常走 `publish-release.sh` 或 `gh release create --verify-tag`。这个脚本的行为：
  - 先用 `git ls-remote origin` 查 tag 在不在、指向哪个提交（附注 tag 取 `^{}` 那一行）。不用 `gh api .../commits/<tag>`：tag 不存在时 gh 把 422 的错误正文打到 stdout，看起来就像「指向别的提交」，网络出错时也一样；ls-remote 对不存在的 tag 什么都不列，读不到远端时直接失败。
  - tag 不在时，用 GitHub API 建一个附注 tag 和对应的 ref，与 `git tag -a` 推上去的同一种。
  - tag 已经在、并且指向这个提交时（推 tag 触发的运行都是这样），什么都不做。
  - tag 指向别的提交时失败，从不移动 tag。
  - 它用的是工作流的 `GITHUB_TOKEN`，不是 `RELEASE_PUBLISH_TOKEN`。原因是 `GITHUB_TOKEN` 建的 ref 不产生 push 事件，不会再起一次推 tag 的发布；`scripts/test-release-ref.py` 核对每个这一步都只用 `GITHUB_TOKEN`。
  - 引擎 crate、脚本 SDK 这类先传 crates.io 再建 Release 的工作流，这一步放在上传之前。
- **C 接口补一次触发。** 推 `msime-engine-capi-v` tag 时，`release-engine-capi.yml` 和 `release-engine-crates.yml` 两个工作流同时被触发，后者把 C 接口传到 crates.io。在 `main` 上手动发 C 接口没有 push 事件，所以 `release-engine-capi.yml` 打好 tag 后，用 `gh workflow run release-engine-crates.yml --ref <tag>` 对这个 tag 手动触发后者，效果与推 tag 相同；`GITHUB_TOKEN` 可以触发 `workflow_dispatch`。`release-engine-crates.yml` 在 `main` 上手动发版时只发引擎；它建 Release 的条件改为按这次发的是引擎还是 C 接口判断，不再看 ref 是不是引擎 tag。
- **Windows 签名认手动发版。** `platforms/windows/scripts/select-release-signing.sh` 原来只在 ref 是 `windows-v*` tag 时走正式签名。手动发版的 ref 是 `main`，按原来的判断，SignPath 下会发出未签名的包，SimplySign 下直接失败。现在它读 release-ref.py 算出的 `RELEASE_TAG`：要发的 tag 是 `windows-v*`，并且 ref 就是这个 tag、或者是 `main`，才算可信的发版。SignPath 一侧的可信构建策略要是另外按 ref 限制，要在 SignPath 控制台里放行 `main`，这在仓库外，没有核对。
- **Windows 7 的发版不被后来的运行取消。** 它的 concurrency 按 ref 分组、取消进行中的运行；在 `main` 上选了正式版的运行单独一组，不取消，否则之后在 `main` 上点一次只构建的运行，会把打到一半的发版取消掉。其余工作流本来就是固定的一组、不取消，两次手动发版排队跑，后一次算 tag 时已经能看到前一次打的 `-beta.N`。
- **推 tag 照旧可用。** 推 tag 的运行没有输入，下拉为空、等于不发布，行为与原来完全相同。`release-pr.sh --tag` 不变。

## Alternatives considered

- **手动触发只负责打 tag，用 `RELEASE_PUBLISH_TOKEN` 推上去，让 push 事件去起一次正常的推 tag 发布。**
  - 最强的理由：发布本身仍然只走一条已经验证过的推 tag 路径。引擎 crate 和 C 接口共用 tag 的联动也自动成立，手动触发的那次运行几秒就结束。
  - 没有采用，因为推 tag 起的 Windows 发布跑在 `refs/tags/windows-v…` 上，签名 runner 组的白名单不认，还得有人用 `admin:org` 权限先加白名单，工作流里没有这个权限。
  - 另外，构建失败时 tag 已经推出去了，留下一个没有 Release 的 tag；Android 每个版本号只能打一个测试版，这种情况下连重来都不行。
  - 现在的做法在 `main` 上构建，Windows 白名单本来就收 `main`；tag 等构建通过才打。
- **构建开始前就打 tag。** tag 提前占住，重跑时可以对 tag 手动触发。没有采用，理由同上一条：构建失败会留下孤立的 tag。现在要重跑一次在发布那一步失败的运行，tag 已经在了，对它手动触发就行。
- **把 `publish` 布尔输入改成这个下拉，只留一个输入。** 输入更少。没有采用：在 tag 上手动触发、重跑一次失败的发布，原来默认就发布，文档、`release-platform` skill 和维护者的习惯都按这个写。改成默认不发布，会让重跑悄悄变成只构建。
- **测试版不提供「不带编号」，由 release-ref.py 按平台自动选带不带编号。** 少一个选项。没有采用：什么时候过渡结束，取决于那个平台第一个认 `-beta.N` 的正式版有没有发出去，这件事脚本判断不了；`release-pr.sh --tag --beta bare` 也是交给人选的。

## Consequences

- **收益**：
  - 版本号 PR 合进 `main` 后，在网页或 `gh workflow run release-<平台>.yml --ref main -f release=正式版` 点一下就能发版，不用本机推 tag。
  - 不再踩「一次推多个 tag 不触发」的坑。
  - Windows 发版不用再先加签名白名单。
  - 测试版的编号由脚本按远端算，不会撞号。
- **代价**：发版有了两条入口。两条入口打出的 tag 相同，都是附注 tag，都发在 `main` 的提交上，核对规则也都在 `release-ref.py` 一处。
  - 区别一：手动发版的 tag 指向构建开始时 `main` 的头，不是某个指定的合并提交。要发某个特定提交，仍然推 tag。
  - 区别二：手动发版的运行里 `github.ref` 是 `refs/heads/main`，不是 tag。现在没有发布步骤按 `github.ref` 判断；以后加的步骤要读 `release-ref.py` 的输出。
- **`GITHUB_TOKEN` 建的 tag 不触发任何 `on: push: tags` 的工作流。** 目前只有 C 接口有别的工作流挂在同一个 tag 上，已经补了手动触发。以后再有工作流挂到某个发版 tag 上，要在打 tag 的那个工作流里同样补一次触发。
- **TestFlight、华为、Google Play 的去向**：手动发版时按这次手动触发的输入算，规则与原来对 tag 手动触发时相同；推 tag 前设的那几个 `*_TAG_*` 仓库变量，在手动发版时是否被读到，看各工作流里那几个输入的写法。

## Verification

- `python3 scripts/test-release-ref.py` 覆盖以下几类：
  - `main` 上正式版、测试版编号递增、不带编号的测试版、已发正式版后拒绝测试版、Android 第二个测试版、tag 已存在、只发正式版的工作流拒绝测试版、不在 `main` 上时失败。
  - 版本号来源、tag 运行忽略下拉。
  - 每个工作流都有下拉、默认不发布，发布前调用 `create-release-tag.sh`，并且只用 `GITHUB_TOKEN`。
  - 同一个提交上已有 tag 时，重跑沿用它；在真实的 git 远端上读附注 tag 时取 `^{}`。
  - `create-release-tag.sh` 在真实的 git 远端上查 tag，建 tag 用假的 `gh`：tag 不在时建附注 tag；附注或轻量 tag 在并指向同一提交时不写，并把它取进 checkout；指向别处时失败；远端读不到时失败。
  - `scripts/test-windows-release-signing.py`：`main` 上的手动发版走 SimplySign 和 SignPath 正式签名；没有 `RELEASE_TAG`、tag 不是 `windows-v`、tag 与 ref 不一致时不签。
- `actionlint`（与 `quality / Workflow validation` 同一版本 1.7.12）和 `shellcheck` 无报错。
- 真正在 `main` 上手动发一次版、看 tag 和 Release 是否就位，要合进 `main` 之后实际跑一次才能验证。

## Related notes audit

- [只保留 main，发版改为推 tag 触发](2026-11-27-main-only-tag-releases.md)：部分被取代。「手动触发在不是 tag 的 ref 上只构建」和「工作流不再自己建 tag」这两条，在 `main` 上选了发版时不再成立；推 tag 的部分不变。两篇互链。
- [Windows 手动发布自动完成 SimplySign 签名](2026-11-17-windows-simplysign-release.md)、[Windows 发布在 CI 里经 SignPath 签名](2026-10-08-windows-signpath-ci-signing.md)：无关的决定。在 `main` 上手动发版的签名作业跑在已经授权的 `main` 上。
- proposed 与 rejected 里没有同类方案。
