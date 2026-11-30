# 改授权的证据：将并入 MPL 的 libmsime_engine 的代码由谁写过（WP0-L）

本页只陈列事实，供用户就设计第 10.1 节问题 1（把 input-runtime、host-api 的逐键代码、script-runtime 和 onnx-rerank 改授权为 MPL-2.0 并入 libmsime_engine）做决定。哪些贡献需要谁同意、同意是否足够，属于法律判断，本页不下结论。

## 1. 结论摘要（事实）

- 本实验仓库的 git 历史不能用来查作者：它从 `ffbe9da chore: initial snapshot of nsgo-msime`（2026-11-15）开始，全部 14 个提交的作者都是 `Evan Hu <suzukaze.haduki@gmail.com>`。在本 worktree 里跑 `git shortlog -sne HEAD -- crates/input-runtime crates/script-runtime crates/onnx-rerank crates/host-api/src crates/client-core/src crates/client-base/src` 只得到 `6  Evan Hu <suzukaze.haduki@gmail.com>`。下面的数字全部取自上游 `metasequoiaime/msime` 的完整历史（23,109 个提交），基线见第 2 节。
- 任务书范围在基线上共 105 个文件、63,589 行。`git blame -w -M -C -C` 把其中 60,410 行（95.00%）归给维护者，2,983 行（4.69%）归给 12 个外部作者身份，196 行（0.31%）归给 `Claude <noreply@anthropic.com>`。除维护者外共有 13 个人类作者身份改过范围内的文件，其中 12 个在基线上仍有存活行（第 13 个是 `ODONATA`，它唯一的提交改的文件后来被删了）；另有 1 个以 `Claude <noreply@anthropic.com>` 署名的提交（`b3c82051ab`，经维护者合入的 PR #745）和若干只出现在 `Co-authored-by` 尾注里的身份。汇总见第 4 节，逐路径清单见第 7 节。
- 存活行最多的外部作者是 `Galaxy Roaming`（GitHub `apple-ouyang`）：1,945 行，分布在 25 个文件里，其中 `crates/host-api/src/ffi/settled.rs` 的 328 行里有 269 行出自他的 `6ec1ec391a`（#8996），`crates/input-runtime/src/runtime.rs` 的 4,499 行里有 514 行出自他。
- `crates/client-base/src/chinese_conversion.rs` 的 730 行里有 205 行出自外部作者 `BeeeeeMo <hi@beeeeemo.dev>` 的 `7e143ee964`（2026-10-14，那时文件还在 `crates/client-core/src/chinese_conversion.rs`）。这条只有逐文件 `git log --follow` 和 `git blame -C -C` 能看到：任务书给的 `git shortlog -sne -- crates/client-base/src/chinese_conversion.rs` 不跟踪改名，只列出 `小莫` 的 3 个提交。
- 仓库没有 CLA 或 DCO。`.github/CONTRIBUTING.md:31` 写「仓库整体是 GPL-3.0-only，贡献默认按它授权」；双授权（GPL-3.0-only OR MPL-2.0）只适用于 `crates/engine` 和 `crates/path-trust`（`.github/CONTRIBUTING.md:33`，PR 模板 `.github/pull_request_template.md:33`）。本页范围里的路径都不在这两个目录里。
- 2026-10-29 引擎改授权时取得过一批版权人的同意（第 5 节），按那份记录的原话，同意的范围是「各自被移植或包含进 msime-engine、msime-path-trust 的贡献」。本页范围里的外部作者中，`jsfaint`、`apple-ouyang`、`cyj-hashtag`、`SlimeNull`、`yyy735934-prog` 在那份名单里；`nuthatadf`（calciTEA）、`CuartPyaw`、`Adreno5`、`xcv58`、`Tokisaki-Galaxy`（時崎 ギャラクシー）、`BeeeeeMo`、`clearing`、`PLOKMCHINA`（ODONATA）、`yangkx1024`（Kexuan Yang）不在。
- 本页范围里有代码注释引用 msime-windows 参考实现的源文件（第 6 节）。这些代码是不是从 msime-windows 译过来的、msime-windows 的作者有哪些，本次 not checked。
- 编进二进制的第三方数据只有 OpenCC 的 9 张词典表（Apache-2.0，`include_str!` 编进 `chinese_conversion.rs`）；chinese-ime-lm 的整句模型和按键重排模型（均声明 Apache-2.0，附语料署名）运行时从资源目录读取，不编进二进制；`onnx-rerank` 打开 `runtime` 特性时静态链接精简版 ONNX Runtime 1.24.4（MIT）。详见第 10 节。

## 2. 基线与方法

基线是上游 `metasequoiaime/msime` 的 develop 提交 `82af29c472eb2bd9e7116a97435c596afe1ac21d`（2026-11-14 23:31:46 +0900，`Merge pull request #11432`）。选它的依据：本仓库 `dd8b1ee chore: develop baseline for the NSGo settings migration` 的 `crates/` 子树哈希是 `4f4ddafe172c556818cb6194f00a0b8827ac19a6`，在上游 develop 最近 400 个提交里，`82af29c472` 是 `crates/` 子树等于它的最新一个。两边顶层树只在 `.agents` 和 `platforms` 不同，`crates/` 完全相同。`dd8b1ee` 之后本仓库对范围内文件的改动只有 `e5af03b` 在 `crates/host-api/src/lib.rs:121` 加了一行 `pub mod dispatch;`（作者是维护者），所以本 worktree 里 `lib.rs` 第 121 行以后的行号比基线大 1；第 8 节的行号都是基线的，与设计文档引用的 `lib.rs:4021-4110` 等一致。

环境：macOS 上的上游本机克隆（只读），`git version 2.54.0 (Apple Git-157)`，2026-11-15 运行。每个文件跑了下面四样：

```sh
# 1. 任务书给的命令，按路径组跑一遍（原始输出在附录 A）
git shortlog -sne 82af29c472 -- <paths>
# 2. 逐文件跟踪改名的提交历史（作者、日期、标题、经过的路径）
git log --follow -M --format='C%x09%H%x09%an%x09%ae%x09%ad%x09%s' --date=short --name-status 82af29c472 -- <file>
# 3. 基线上每一行的作者，-C -C 把文件创建时从同一提交里其他文件拷来的行归给原作者
git blame -w -M -C -C --line-porcelain 82af29c472 -- <file>
# 4. 第 2 步见到的每个提交的 Co-authored-by 尾注
git show -s --format='%H%x09%(trailers:key=Co-authored-by,valueonly,separator=|)' <commits>
```

另外用 `git shortlog -sne --full-history` 和 `git log --full-history --format='%(trailers:key=Co-authored-by,valueonly)'` 在整个范围上各跑了一次，用来发现只出现在合并提交上的身份（第 4 节的 `Kexuan Yang` 就是这样发现的）。GitHub 用户名来自只读的 `gh api repos/metasequoiaime/msime/commits/<sha> --jq .author.login`。

范围按任务书：`crates/input-runtime` 整个 crate（含 `examples/`），`crates/host-api/src` 里设计要搬的文件（`lib.rs`、`lifecycle.rs` 与 `lifecycle/tests.rs`、`ffi/lifecycle.rs`、`tests/lifecycle_traces.rs`、`ffi/input.rs`、`ffi/session.rs`、`ffi/settled.rs`、`ffi.rs`、`ffi/translation.rs` 与 `ffi/translation/gloss_limit_tests.rs`、`ffi/providers.rs`、`scripts.rs` 与 `scripts/`），`crates/script-runtime`、`crates/onnx-rerank` 整个 crate，`crates/client-core/src/punctuation.rs`、`translation.rs` 与 `translation/`，`crates/client-base/src/chinese_conversion.rs`（含它在 client-core 时的历史）与 `crates/client-base/build.rs`。设计第 2.1 节还点名了 `is_bounded_text`（`crates/client-base/src/text.rs`）和 `preferences.rs` 里的 `TouchKeyboardLayout`、字符宽度、`MAX_CANDIDATE_PAGE_SIZE`，一并列出（`preferences.rs` 只算这几段，见第 8 节）。`lib.rs` 和 `ffi.rs` 先按整个文件列，再在第 8 节按设计引用的区段拆开。

设计第 10.1 节问题 10 的决定（选 (a)）让云剪贴板 E2E v1、relay 交换、走账号的候选释义和 AI 聊天的请求构造与响应解析也进 E。任务书的范围早于这个决定，没有列这些文件；第 9 节按同样的方法补查了它们，以及设计第 2.1 节在线编解码器实际所在的文件。

## 3. 维护者身份

按任务书，`Evan`、`houko`、`e-hu@unext.jp` 和 `suzukaze.haduki@gmail.com` 都算维护者。范围内实际出现的维护者身份：`Evan Hu <e-hu@unext.jp>`、`Evan <suzukaze.haduki@gmail.com>`、`小莫 <suzukaze.haduki@gmail.com>`、`Evan <e-hu@unext.jp>`、`Evan Hu <suzukaze.haduki@gmail.com>`。`小莫` 用的是维护者的邮箱，按邮箱归为维护者。其余身份都列为外部；`noreply@anthropic.com` 单列为「AI tool or bot」，它们是不是需要算版权人，本页不判断。

## 4. 范围内的非维护者身份汇总

「Own commits」是该身份作为提交作者、改过范围内文件的提交（逐文件 `--follow` 日志的并集），再加上 blame 把存活行归给它的提交（`-C -C` 会把从别的文件拷来的行归回原提交，这样的提交不一定出现在目标文件的 `--follow` 日志里）；「Surviving lines」是基线上 blame 归给它的行数；「Co-authored-by on commits」是尾注里出现它的提交。GitHub 用户名：Galaxy Roaming = `apple-ouyang`，Jia Sui = `jsfaint`，calciTEA = `nuthatadf`，CuartPyaw = `CuartPyaw`（两个邮箱同一账号），SlimeNull = `SlimeNull`，Adreno5 = `Adreno5`，xcv58 = `xcv58`，cyj-hashtag = `cyj-hashtag`（两个邮箱），yyy735934-prog = `yyy735934-prog`，時崎 ギャラクシー = `Tokisaki-Galaxy`，BeeeeeMo = `BeeeeeMo`，ODONATA = `PLOKMCHINA`，Kexuan Yang = `yangkx1024`（取自他的合并提交 `3a18eb1070`），Claude = `claude`。`clearing <yyy725934@gmail.com>` 的 `2a71462b35` 在 GitHub 上没有关联作者账号，提交者是 `yyy735934-prog`；两者是否同一人 not checked。

| Identity | Class | Own commits | Surviving lines | Co-authored-by on commits | Files |
|---|---|---|---|---|---|
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | `0e4dfcfd81`, `1552ce2fcc`, `23bd699fdf`, `277e2f1b60`, `395b2f10a5`, `3a8c774fe4`, `4098399afb`, `4f34394b1a`, `6df1f3047c`, `6ec1ec391a`, `8dc7947295`, `9ea6089311`, `a333147a72`, `c4b60281a9`, `c8c3c883c5`, `ee622e4b12`, `f532896265`, `fb9a250acb`, `fe7306b720` | 1945 | - | 25 |
| BeeeeeMo `<hi@beeeeemo.dev>` | **external** | `7e143ee964` | 205 | - | 1 |
| Claude `<noreply@anthropic.com>` | AI tool or bot | `b3c82051ab` | 196 | - | 5 |
| calciTEA `<272649940+nuthatadf@users.noreply.github.com>` | **external** | `4e1a01ccb8`, `5712e5948d` | 165 | - | 11 |
| CuartPyaw `<mxxlox9@gmail.com>` | **external** | `17e2631144`, `4ff610ef4d`, `cc9a3c5853` | 152 | - | 3 |
| SlimeNull `<slimenull@outlook.com>` | **external** | `46e66d7c10` | 138 | - | 3 |
| Jia Sui `<jsfaint@gmail.com>` | **external** | `20966fb29c`, `4bd94da53a`, `5f6670e794`, `7a3777242d`, `e20460f910` | 79 | `40353588ea` | 6 |
| Adreno5 `<3855904186@qq.com>` | **external** | `284cc68c8f` | 69 | - | 4 |
| yyy735934-prog `<yyy735934@gmail.com>` | **external** | `1359eb4dfa`, `656023dd51` | 56 | - | 2 |
| xcv58 `<i@xcv58.com>` | **external** | `a28cf7e353` | 52 | - | 6 |
| cyj-hashtag `<1830323754@qq.com>` | **external** | `5a3b741191` | 44 | - | 4 |
| clearing `<yyy725934@gmail.com>` | **external** | `2a71462b35` | 41 | `1359eb4dfa`, `656023dd51` | 3 |
| 時崎 ギャラクシー `<moebest@outlook.jp>` | **external** | `8831df263c` | 37 | - | 2 |
| Claude Opus 5 (1M context) `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `1047d9f3a3`, `164f057f0f`, `230fd208bc`, `2d83b402b6`, `3615bd3b2e`, `418b4fb78e`, `4a89fa6008`, `51999d3da2`, `5e26a9b9de`, `70f9ea07fb`, `75951e78b9`, `805d22b65e`, `8850679e1d`, `8dad2b57d5`, `96b647b363`, `a1f9675605`, `ab3652d3ee`, `c39778bb16`, `c3fa0dffef`, `dfbfa1c6f2` | 18 |
| Claude Opus 5 `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `24fcd0e1b6` | 1 |
| Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `207ac014dc`, `40353588ea`, `645763d114`, `803bc07bcd`, `c0b2303c5c`, `d12c20ac51`, `dcd4dc562f`, `fa0438cd71` | 10 |
| Claude Opus 5.5 `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `46e66d7c10` | 3 |
| Kexuan Yang `<kexuan.yang@gmail.com>` | **external** | - | 0 | `645763d114`, `c0b2303c5c`, `cb607d7ba4`, `dcd4dc562f` | 13 |
| cyj-hashtag `<328945561+cyj-hashtag@users.noreply.github.com>` | **external** | - | 0 | `5a3b741191` | 3 |

只出现在合并提交、不带自己代码的身份：`Kexuan Yang <kexuan.yang@gmail.com>` 的 `3a18eb1070`（2026-10-07，`Merge branch 'develop' into fix/fcitx5-tray-and-label-font`），`CuartPyaw` 的 7 个 `Merge branch 'develop' into …` 和 `0181a826bd`，`Jia Sui` 的 `5b5ea4b8ba`、`3d34ab4819`（`Merge pull request … from metasequoiaime/…`），`Claude` 的 `b9df14698e`。它们只在 `--full-history` 下出现，blame 没有把任何存活行归给这些合并提交。`Kexuan Yang` 在范围内的另外四处都是维护者发版合并提交（`cb607d7ba4`、`645763d114`、`c0b2303c5c`、`dcd4dc562f`，`chore(release): …`）上的 `Co-authored-by` 尾注。

`ODONATA <136961193+PLOKMCHINA@users.noreply.github.com>` 的 `51aa153487`（2026-09-30，`fix(translation): 学习型翻译词库拒绝方向目录上的符号链接`）只改了 `crates/client-core/src/translation/store.rs`（+78/−12），这个文件在 `f4116160c9`（2026-10-02，`refactor: remove backward-compat code for unreleased builds (#2830)`）里被删除，基线上不存在；它不在逐文件日志里（逐文件日志只查基线上存在的文件），是 `--full-history` 的目录级日志发现的。本页查过的文件里没有任何一行归给它。

`Claude <noreply@anthropic.com>` 的 `b3c82051ab`（2026-09-24，`fix(runtime): advance generation on rerank, respect held phrase prefix, keep newest online query`）在分支 `claude/lucid-hawking-s2wiqd` 上，由维护者 `Evan <suzukaze.haduki@gmail.com>` 用 `4b07be3e9c Merge pull request #745 from metasequoiaime/claude/lucid-hawking-s2wiqd`（2026-09-25）合入；基线上有 195 行归给它。这个分支由谁发起 not checked。

## 5. 已有的改授权先例和它的范围

`.agents/notes/implemented/architecture/2026-10-29-embeddable-engine-library.md` 记录了引擎（`crates/engine`、`crates/path-trust`）改为 MPL-2.0 的过程：

- 第 11 行：「仓库没有 CLA 或 DCO，所有贡献都是以 GPL-3.0-only 进来的」。
- 第 26 行：#10167 合入时按 `git blame -C -C -M`、上游 C++ 的 blame、msime-windows 的提交历史和 Rust 注释里的 C++ 行号引用做了比对，「必须同意」的是 `fanlusky`、`jsfaint`、`apple-ouyang`、`EwigMidori`，「同意或重写其贡献」的是 `ManwoodIsolation`、`cyj-hashtag`、`SlimeNull`、`alex3236`、`yyy735934-prog`、`ouchihao`、`PathGao`；「无需同意」的包括维护者本人、只改 Windows 宿主的贡献者、机器人与 AI 署名行。
- 第 30 行：「维护者确认上述……两类版权人全部同意把各自被移植或包含进 msime-engine、msime-path-trust 的贡献以 MPL-2.0（不附 Exhibit B）再许可。同意记录由维护者留存」。

那份同意记录本身不在仓库里，它的原文是否覆盖 msime-engine 以外的贡献 not checked。

## 6. 范围内引用外部参考实现的代码

下面这些注释说明对应代码对照过 msime-windows（Windows 正式版的参考实现，`README.md:118`）里的文件或函数。`candidate_selection_policy.h`、`input_key_policy.h` 在本仓库里找不到；`server_main.cpp`、`ServerSession.cpp` 本仓库在 `platforms/windows/src/` 下有同名文件，注释指的是哪一份 not checked。这些代码是重写还是翻译 not checked。

- `crates/input-runtime/src/runtime.rs:3058`：「参考 server/src/ipc/candidate_selection_policy.h 的 NormalizeMixedCandidateOrder」
- `crates/input-runtime/examples/mixed_slots.rs:3`：「The reference writes the arrangement out in `candidate_selection_policy.h`」
- `crates/input-runtime/src/tests.rs:3196`：「The reference has two rules for it, both in `input_key_policy.h`」
- `crates/input-runtime/src/runtime.rs:4319`：「与参考实现的 _HandleCancel 一致」
- `crates/input-runtime/src/runtime.rs:2379`：「`ServerSession.cpp` 按槽位取当前页」
- `crates/client-core/src/punctuation.rs:37`：「Windows Server 读偏好 JSON 时照抄样式规则（`server_main.cpp` 的 `tsf_local_config`）」
- `crates/client-core/src/translation.rs:190`：「照参考实现的 `BuildTranslationQuery`」
- `crates/client-base/src/chinese_conversion.rs:3`：「The reference Windows server converts committed text and candidates with OpenCC's standard `s2t` configuration」

在同一范围里查 `copyright`、`(c) <年份>`、`SPDX`、`ported from`、`adapted from`、`derived from`、`移植自`、`改编自`，没有找到第三方版权声明；`照搬`、`照抄` 的命中（`input-runtime/examples/typing_sim/profile.rs:3`、`host-api/src/lib.rs:3600`、`client-core/src/translation.rs:255`）都指本仓库自己的代码。

## 7. 逐路径作者清单（任务书范围）

每组列出：作者表（按 `--follow` 提交数排序，含 blame 存活行数），非维护者的提交（哈希、日期、标题、在本组里改过的文件），基线上归给非维护者的存活行（文件、提交、行号区间），以及非维护者的 `Co-authored-by` 尾注。只有维护者的组没有后三项。

### crates/input-runtime (whole crate: src, examples, Cargo.toml)

Files: 61; surviving lines at the baseline: 36641; distinct commits in the per-file `--follow` logs: 518.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 165 | 14015 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 157 | 13868 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 151 | 6186 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 15 | 1314 |
| Evan `<e-hu@unext.jp>` | maintainer | 11 | 322 |
| Jia Sui `<jsfaint@gmail.com>` | **external** | 5 | 66 |
| Evan Hu `<suzukaze.haduki@gmail.com>` | maintainer | 4 | 103 |
| CuartPyaw `<mxxlox9@gmail.com>` | **external** | 3 | 150 |
| Claude `<noreply@anthropic.com>` | AI tool or bot | 1 | 196 |
| calciTEA `<272649940+nuthatadf@users.noreply.github.com>` | **external** | 1 | 137 |
| SlimeNull `<slimenull@outlook.com>` | **external** | 1 | 106 |
| Adreno5 `<3855904186@qq.com>` | **external** | 1 | 65 |
| xcv58 `<i@xcv58.com>` | **external** | 1 | 49 |
| 時崎 ギャラクシー `<moebest@outlook.jp>` | **external** | 1 | 37 |
| cyj-hashtag `<1830323754@qq.com>` | **external** | 1 | 27 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `b3c82051ab` 2026-09-24 Claude `<noreply@anthropic.com>`: fix(runtime): advance generation on rerank, respect held phrase prefix, keep newest online query — `crates/input-runtime/src/lib.rs`, `crates/input-runtime/src/providers.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `5f6670e794` 2026-10-09 Jia Sui `<jsfaint@gmail.com>`: docs: 四码唯一自动上屏新增注释改用中文 — `crates/input-runtime/src/runtime.rs`
- `4bd94da53a` 2026-10-09 Jia Sui `<jsfaint@gmail.com>`: fix(wubi): 四码唯一自动上屏接入共享偏好，各平台开关真正生效 — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `e20460f910` 2026-10-09 Jia Sui `<jsfaint@gmail.com>`: fix(wubi): 鸿蒙账号同步与 iOS 设置面补齐四码唯一自动上屏 — `crates/input-runtime/src/tests.rs`
- `17e2631144` 2026-10-11 CuartPyaw `<mxxlox9@gmail.com>`: fix(translation): retain glosses when AI placeholder resolves — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `4ff610ef4d` 2026-10-11 CuartPyaw `<mxxlox9@gmail.com>`: fix(runtime): merge candidate glosses within one generation — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `cc9a3c5853` 2026-10-11 CuartPyaw `<mxxlox9@gmail.com>`: fix(translation): retain glosses when online candidates arrive — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `20966fb29c` 2026-10-13 Jia Sui `<jsfaint@gmail.com>`: fix(engine): 补全词接在首页之后，改每页候选数即改首屏门槛 (#7607) — `crates/input-runtime/src/engine.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `7a3777242d` 2026-10-13 Jia Sui `<jsfaint@gmail.com>`: fix(engine): 拼音打完整时补全词按宿主的每页候选数收敛 (#7596) — `crates/input-runtime/src/tests.rs`
- `284cc68c8f` 2026-10-17 Adreno5 `<3855904186@qq.com>`: feat(input): 左右键在输入串两端移动候选 (#8346) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `23bd699fdf` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(wubi): z 通配、四码唯一判定与五码顶字可配 (#9134) — `crates/input-runtime/src/engine.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/tests/facts.rs`
- `9ea6089311` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(input): Esc 保留已选词与回车学英文词可配 (#9131) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `6ec1ec391a` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(macos): 修复停顿后按空格被整句重排卡住 (#8996) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/tests/settled_async.rs`
- `4098399afb` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(runtime): 翻开的候选页不再被云联想和落定重排弹回第一页 (#9003) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `6df1f3047c` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): Shift+S 进入符号模式 (#9135) — `crates/input-runtime/examples/local_modes.rs`, `crates/input-runtime/src/tests.rs`
- `a333147a72` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(punctuation): 顿号自定义：\ 与 / 可独立开关（契约第 4 版） (#9241) — `crates/input-runtime/examples/punctuation_table.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/types.rs`
- `3a8c774fe4` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(translation): 候选翻译服务新增「AI 辅助」，复用 AI 联想凭据 (#9251) — `crates/input-runtime/src/providers.rs`
- `ee622e4b12` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(macos): 「二三候选」键接入共享运行时，macOS 可用 ;/' 选词 (#9242) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `8dc7947295` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(preferences): 补齐共享偏好开关能力（不动默认值） (#9267) — `crates/input-runtime/src/tests.rs`
- `277e2f1b60` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(shuangpin): 双拼辅助码触发方式结构与末尾直接开关 (#9243) — `crates/input-runtime/src/tests.rs`
- `fe7306b720` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(preferences): 快捷短语混输与调频两个共享偏好（A3+A4） (#9254) — `crates/input-runtime/src/tests.rs`
- `4f34394b1a` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): 日期混输候选加「📅日期」第三位入口 (#9253) — `crates/input-runtime/src/tests.rs`
- `f532896265` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(sentence): octagram .gram 语法模型（读取端 + 整句打分 + 资源包） (#9180) — `crates/input-runtime/src/tests.rs`
- `c4b60281a9` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(ai): DeepSeek 思考强度与每提供方接口地址/模型记忆 (#9250) — `crates/input-runtime/src/types.rs`
- `c8c3c883c5` 2026-10-23 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(mixed-input): 候选混输总开关与首页英文候选数上限 (#9252) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `8831df263c` 2026-10-24 時崎 ギャラクシー `<moebest@outlook.jp>`: fix(input): 翻页展开长出新生页时推进高亮 (#9520) — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `5a3b741191` 2026-10-25 cyj-hashtag `<1830323754@qq.com>`: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/input-runtime/src/tests.rs`
- `46e66d7c10` 2026-10-26 SlimeNull `<slimenull@outlook.com>`: feat(runtime): 宿主可报告显示页，选词快捷键与翻译查询按看得见的候选 — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `a28cf7e353` 2026-11-03 xcv58 `<i@xcv58.com>`: feat(ios): add Chinese and English swipe input on one keyboard (#10807) — `crates/input-runtime/src/engine.rs`, `crates/input-runtime/src/glide_selection.rs`, `crates/input-runtime/src/lib.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/types.rs`
- `5712e5948d` 2026-11-06 calciTEA `<272649940+nuthatadf@users.noreply.github.com>`: feat(android): 14/18 键辅助码筛选候选 (#11016) — `crates/input-runtime/src/engine.rs`, `crates/input-runtime/src/lib.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/tests/candidate_transform.rs`, `crates/input-runtime/src/tests/grid_helpcode.rs`, `crates/input-runtime/src/transform.rs`, `crates/input-runtime/src/types.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/local_modes.rs` — commit `6df1f3047c` — 11 lines: 206-216
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/punctuation_table.rs` — commit `a333147a72` — 4 lines: 28-30,34
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/typing_sim/profile.rs` — commit `c8c3c883c5` — 2 lines: 64,68
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/typing_sim/profile.rs` — commit `9ea6089311` — 1 lines: 54
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/typing_sim/profile.rs` — commit `fe7306b720` — 1 lines: 81
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/examples/typing_sim/profile.rs` — commit `395b2f10a5` — 1 lines: 123
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/engine.rs` — commit `23bd699fdf` — 7 lines: 239-242,518-520
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/providers.rs` — commit `3a8c774fe4` — 1 lines: 485
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `6ec1ec391a` — 224 lines: 18,198-200,314-332,334-335,434-439,441-463,465-479,1213-1214,1424,1433,1437,1439-1440,1443,1454-1456,1458-1462,1466-1548,1561-1564,1566-1567,1580,1583-1587,1589-1591,1596,1602-1623,1626,1634-1635,3135,3171-3173,3176-3178,3184,3205-3210,3212
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `23bd699fdf` — 94 lines: 127-130,894-904,1237,3922,3924-3931,3941,3947,3949,3951-3952,3955-3956,4357-4363,4425-4467,4469,4471-4472,4474-4475,4480-4481,4483-4486,4495
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `ee622e4b12` — 73 lines: 133-136,238-266,944-958,966,1044-1050,1054,1064-1076,1078-1079,1239
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `4098399afb` — 59 lines: 1632-1633,1636,1638,1924-1927,3316-3326,3328-3353,3473,3479-3481,3494,3496-3504
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `9ea6089311` — 37 lines: 151-153,910-914,1242,2659-2661,2668,2702-2704,3581,3969-3974,3976-3977,4076,4319-4321,4327-4334
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `c8c3c883c5` — 27 lines: 157-158,920-924,1244,2972-2988,2994,3005
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `4098399afb` — 118 lines: 7998-8020,8025-8035,8037-8043,8045-8077,8082-8083,8090-8096,8100-8115,8118-8126,8128-8137
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `ee622e4b12` — 85 lines: 47-48,1096,1315,1318,1327-1328,1345,1348,1419,1431-1432,1435-1437,1455,1466-1494,1502-1506,1508-1511,1514-1517,1524-1525,1530,1537,1539-1545,1547,1549-1555,1557,1559-1565
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `c8c3c883c5` — 72 lines: 2164-2219,2224-2226,2230-2233,2236,2243-2248,5510,5513
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `9ea6089311` — 68 lines: 2595-2599,2612,2621-2625,2629-2634,2639,2642-2652,2664-2666,2668,2671-2675,2679-2683,2685,2688-2697,2700-2701,5484,5591-5594,5655,5660,5723-5726,6349
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `23bd699fdf` — 22 lines: 5490,7248-7249,7251,7256,7266,7271-7272,7276-7288,7412
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `a333147a72` — 15 lines: 5505-5506,10890-10895,10901,10907-10912
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `6ec1ec391a` — 2 lines: 10939-10940
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `277e2f1b60` — 1 lines: 5496
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `8dc7947295` — 1 lines: 5521
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `4f34394b1a` — 1 lines: 5522
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `6df1f3047c` — 1 lines: 5534
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `fe7306b720` — 1 lines: 5542
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `f532896265` — 1 lines: 5550
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests/facts.rs` — commit `23bd699fdf` — 112 lines: 37-38,55-57,345-358,360-361,363-364,366-376,379-384,388,391,394,398,411,413-414,417-418,422-479,484-486,489-490
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests/grid_helpcode.rs` — commit `4098399afb` — 2 lines: 112-113
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests/model_contests.rs` — commit `6ec1ec391a` — 1 lines: 178
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests/multilingual.rs` — commit `4098399afb` — 1 lines: 38
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/tests/settled_async.rs` — commit `6ec1ec391a` — 264 lines: 1-5,19-26,39-129,132-144,150-200,204-280,289-307
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/types.rs` — commit `c4b60281a9` — 3 lines: 344-346
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/input-runtime/src/types.rs` — commit `a333147a72` — 1 lines: 148
- Claude `<noreply@anthropic.com>` — `crates/input-runtime/src/lib.rs` — commit `b3c82051ab` — 1 lines: 70
- Claude `<noreply@anthropic.com>` — `crates/input-runtime/src/providers.rs` — commit `b3c82051ab` — 36 lines: 1085-1088,1090-1091,1108-1109,1121-1122,1125-1127,1131,1149-1156,1178-1179,1185-1186,1188-1195,1201,1206
- Claude `<noreply@anthropic.com>` — `crates/input-runtime/src/runtime.rs` — commit `b3c82051ab` — 6 lines: 1637,1639,1952-1953,2087,4305
- Claude `<noreply@anthropic.com>` — `crates/input-runtime/src/tests.rs` — commit `b3c82051ab` — 152 lines: 1371,1387,3409,3523,3526,3531-3534,3576,3578-3584,5357-5360,5363,5366,5373,5376,5379-5382,5406,7644,8489-8493,8500-8503,8506-8507,8515-8523,8528-8535,8537-8538,8542,8544-8549,8552-8553,8558-8570,8572,8575-8578,8581,8584-8585,8592-8593,8601-8606,8608-8609,8613-8618,8623,8633-8638,8642-8643,8647-8652,8673-8678,8680,8682-8688,8698-8699,8705-8711,8716-8719,8735-8736,8802
- Claude `<noreply@anthropic.com>` — `crates/input-runtime/src/tests/facts.rs` — commit `b3c82051ab` — 1 lines: 1110
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/input-runtime/src/runtime.rs` — commit `cc9a3c5853` — 10 lines: 648,737,769,3302-3304,3308,3313-3315
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/input-runtime/src/runtime.rs` — commit `4ff610ef4d` — 3 lines: 17,2251,2264
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `cc9a3c5853` — 91 lines: 3128,3731-3735,3738-3739,3744-3746,3748,3750-3759,3761-3767,3769-3804,3807-3812,3815-3826,3830-3835,5002,10956
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `4ff610ef4d` — 43 lines: 3854,3858-3859,3863-3864,3867-3875,3883-3884,3908-3909,3913-3916,3919-3939
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `17e2631144` — 3 lines: 2242,10749,10762
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/engine.rs` — commit `5712e5948d` — 5 lines: 181-182,479-481
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/lib.rs` — commit `5712e5948d` — 1 lines: 52
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/runtime.rs` — commit `5712e5948d` — 12 lines: 50-51,1559-1560,1798-1799,3118-3119,3421-3423,4223
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/tests.rs` — commit `5712e5948d` — 12 lines: 56-57,1070,1812,1873,2125,2466,2575,3456,5497,7943,10935
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/tests/candidate_transform.rs` — commit `5712e5948d` — 7 lines: 24-25,82,534,538-540
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/tests/grid_helpcode.rs` — commit `5712e5948d` — 93 lines: 1-18,24-25,30-33,43-74,81-82,85-86,89-107,114,122,124-135
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/transform.rs` — commit `5712e5948d` — 3 lines: 8,480-481
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/input-runtime/src/types.rs` — commit `5712e5948d` — 4 lines: 138,140-141,143
- SlimeNull `<slimenull@outlook.com>` — `crates/input-runtime/src/runtime.rs` — commit `46e66d7c10` — 62 lines: 104-106,963-964,967-973,993-998,1002-1029,1031-1037,1077,1222,1869,1871,1873,2286-2289
- SlimeNull `<slimenull@outlook.com>` — `crates/input-runtime/src/tests.rs` — commit `46e66d7c10` — 44 lines: 1366-1370,1372-1375,1380-1386,1388-1390,1396-1413,1420-1423,1428-1430
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/engine.rs` — commit `20966fb29c` — 4 lines: 47,361-363
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/runtime.rs` — commit `4bd94da53a` — 17 lines: 124,126,888,890-893,1135-1138,1236,4286,4299,4354,4356,4364
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/runtime.rs` — commit `5f6670e794` — 5 lines: 123,125,887,889,4355
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/runtime.rs` — commit `20966fb29c` — 1 lines: 2322
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `4bd94da53a` — 22 lines: 1638-1639,1660,1664-1682
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `20966fb29c` — 15 lines: 49-50,965-967,6776-6778,6780-6785,6790
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `e20460f910` — 1 lines: 1640
- Jia Sui `<jsfaint@gmail.com>` — `crates/input-runtime/src/tests.rs` — commit `7a3777242d` — 1 lines: 5472
- Adreno5 `<3855904186@qq.com>` — `crates/input-runtime/src/runtime.rs` — commit `284cc68c8f` — 34 lines: 154,915-919,1081,1083,1089-1090,1092-1103,1107-1115,1243,1355,3807
- Adreno5 `<3855904186@qq.com>` — `crates/input-runtime/src/tests.rs` — commit `284cc68c8f` — 31 lines: 2821-2823,2940,2947,2962-2963,2965,2967-2968,2973,2983,2985-2986,3022-3025,3030-3032,3040-3041,3061-3063,3079,3088,3093,3100-3101
- xcv58 `<i@xcv58.com>` — `crates/input-runtime/src/engine.rs` — commit `a28cf7e353` — 17 lines: 200-206,213-216,497-498,503,506-508
- xcv58 `<i@xcv58.com>` — `crates/input-runtime/src/glide_selection.rs` — commit `a28cf7e353` — 16 lines: 1-16
- xcv58 `<i@xcv58.com>` — `crates/input-runtime/src/lib.rs` — commit `a28cf7e353` — 1 lines: 92
- xcv58 `<i@xcv58.com>` — `crates/input-runtime/src/runtime.rs` — commit `a28cf7e353` — 13 lines: 61,1786,3771-3773,4231-4238
- xcv58 `<i@xcv58.com>` — `crates/input-runtime/src/types.rs` — commit `a28cf7e353` — 2 lines: 114,116
- 時崎 ギャラクシー `<moebest@outlook.jp>` — `crates/input-runtime/src/runtime.rs` — commit `8831df263c` — 14 lines: 2376-2381,2397-2404
- 時崎 ギャラクシー `<moebest@outlook.jp>` — `crates/input-runtime/src/tests.rs` — commit `8831df263c` — 23 lines: 7974-7981,7983-7997
- cyj-hashtag `<1830323754@qq.com>` — `crates/input-runtime/src/tests.rs` — commit `5a3b741191` — 26 lines: 5556,6330-6331,6335,6341-6342,6348,6350-6356,6358,6366,6369,6375-6377,6379-6384
- cyj-hashtag `<1830323754@qq.com>` — `crates/input-runtime/src/tests/quick_phrase_cursor.rs` — commit `5a3b741191` — 1 lines: 118

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/input-runtime/src/lib.rs`
- `230fd208bc` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(core): send recently committed text as AI context (#2106) — `crates/input-runtime/src/lib.rs`
- `418b4fb78e` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: test(runtime): 按键延迟基准，超出帧预算即失败 — `crates/input-runtime/examples/rerank_latency.rs`
- `46e66d7c10` (commit author SlimeNull `<slimenull@outlook.com>`) trailer Claude Opus 5.5 `<noreply@anthropic.com>` [AI tool or bot]: feat(runtime): 宿主可报告显示页，选词快捷键与翻译查询按看得见的候选 — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `51999d3da2` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor: move oversized inline test modules into their own files — `crates/input-runtime/src/lib.rs`, `crates/input-runtime/src/tests.rs`
- `5a3b741191` (commit author cyj-hashtag `<1830323754@qq.com>`) trailer cyj-hashtag `<328945561+cyj-hashtag@users.noreply.github.com>` [**external**]: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/input-runtime/src/tests.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/input-runtime/Cargo.toml`, `crates/input-runtime/src/tests.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/input-runtime/Cargo.toml`, `crates/input-runtime/src/tests.rs`
- `70f9ea07fb` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(input-runtime): give the crate more than one file — `crates/input-runtime/src/engine.rs`, `crates/input-runtime/src/lib.rs`, `crates/input-runtime/src/providers.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/types.rs`
- `75951e78b9` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: test(eval): measure the shipped path with whatever the resource set contains — `crates/input-runtime/examples/convert_eval/main.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/input-runtime/src/providers.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `805d22b65e` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(runtime): rerank decoder-assembled candidates with the sentence model — `crates/input-runtime/Cargo.toml`, `crates/input-runtime/src/lib.rs`
- `8850679e1d` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: style(rust): apply rustfmt to the shared crates — `crates/input-runtime/src/lib.rs`
- `8dad2b57d5` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(runtime): 整句备选改为后移而不是删除 — `crates/input-runtime/src/lib.rs`
- `ab3652d3ee` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore: clear the workspace clippy warnings (#2235) — `crates/input-runtime/src/lib.rs`
- `c39778bb16` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(input): 半截词留在组字里，整条词一次上屏 — `crates/input-runtime/examples/phrase_progress.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`, `crates/input-runtime/src/types.rs`
- `c3fa0dffef` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(input): Home 与 End 到候选列表的两端，而不是当前页的两端 — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/input-runtime/Cargo.toml`, `crates/input-runtime/examples/build_eval_set.rs`, `crates/input-runtime/examples/wubi_reverse_timing.rs`, `crates/input-runtime/src/providers.rs`, `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/input-runtime/examples/convert_eval/main.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/input-runtime/examples/convert_eval/main.rs`
- `dfbfa1c6f2` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(macos): 切到英文输入模式时丢弃组字而不是替用户上屏 — `crates/input-runtime/src/runtime.rs`, `crates/input-runtime/src/tests.rs`

### crates/host-api/src/lib.rs (whole file; the moved regions are broken out in the next section)

Files: 1; surviving lines at the baseline: 4329; distinct commits in the per-file `--follow` logs: 464.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 192 | 1311 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 131 | 587 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 105 | 2245 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 13 | 119 |
| Evan `<e-hu@unext.jp>` | maintainer | 10 | 9 |
| Evan Hu `<suzukaze.haduki@gmail.com>` | maintainer | 3 | 12 |
| Jia Sui `<jsfaint@gmail.com>` | **external** | 3 | 12 |
| calciTEA `<272649940+nuthatadf@users.noreply.github.com>` | **external** | 2 | 13 |
| yyy735934-prog `<yyy735934@gmail.com>` | **external** | 2 | 2 |
| cyj-hashtag `<1830323754@qq.com>` | **external** | 1 | 15 |
| Adreno5 `<3855904186@qq.com>` | **external** | 1 | 3 |
| clearing `<yyy725934@gmail.com>` | **external** | 1 | 1 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `2a71462b35` 2026-09-24 clearing `<yyy725934@gmail.com>`: feat(translation): offline English pronunciation for candidate glosses — `crates/host-api/src/lib.rs`
- `656023dd51` 2026-10-08 yyy735934-prog `<yyy735934@gmail.com>`: feat: word-by-word English breakdown under sentence candidates (#2610) — `crates/host-api/src/lib.rs`
- `1359eb4dfa` 2026-10-08 yyy735934-prog `<yyy735934@gmail.com>`: feat(translation): dictionary English glosses for characters and words (#2609) — `crates/host-api/src/lib.rs`
- `4bd94da53a` 2026-10-09 Jia Sui `<jsfaint@gmail.com>`: fix(wubi): 四码唯一自动上屏接入共享偏好，各平台开关真正生效 — `crates/host-api/src/lib.rs`
- `20966fb29c` 2026-10-13 Jia Sui `<jsfaint@gmail.com>`: fix(engine): 补全词接在首页之后，改每页候选数即改首屏门槛 (#7607) — `crates/host-api/src/lib.rs`
- `7a3777242d` 2026-10-13 Jia Sui `<jsfaint@gmail.com>`: fix(engine): 拼音打完整时补全词按宿主的每页候选数收敛 (#7596) — `crates/host-api/src/lib.rs`
- `284cc68c8f` 2026-10-17 Adreno5 `<3855904186@qq.com>`: feat(input): 左右键在输入串两端移动候选 (#8346) — `crates/host-api/src/lib.rs`
- `9ea6089311` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(input): Esc 保留已选词与回车学英文词可配 (#9131) — `crates/host-api/src/lib.rs`
- `23bd699fdf` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(wubi): z 通配、四码唯一判定与五码顶字可配 (#9134) — `crates/host-api/src/lib.rs`
- `395b2f10a5` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(preferences): octagram 搭配调参系数进偏好（对齐 Windows sentence_collocation_*） (#9305) — `crates/host-api/src/lib.rs`
- `8dc7947295` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(preferences): 补齐共享偏好开关能力（不动默认值） (#9267) — `crates/host-api/src/lib.rs`
- `277e2f1b60` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(shuangpin): 双拼辅助码触发方式结构与末尾直接开关 (#9243) — `crates/host-api/src/lib.rs`
- `fe7306b720` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(preferences): 快捷短语混输与调频两个共享偏好（A3+A4） (#9254) — `crates/host-api/src/lib.rs`
- `4f34394b1a` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): 日期混输候选加「📅日期」第三位入口 (#9253) — `crates/host-api/src/lib.rs`
- `c4b60281a9` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(ai): DeepSeek 思考强度与每提供方接口地址/模型记忆 (#9250) — `crates/host-api/src/lib.rs`
- `a333147a72` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(punctuation): 顿号自定义：\ 与 / 可独立开关（契约第 4 版） (#9241) — `crates/host-api/src/lib.rs`
- `ee622e4b12` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(macos): 「二三候选」键接入共享运行时，macOS 可用 ;/' 选词 (#9242) — `crates/host-api/src/lib.rs`
- `f532896265` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(sentence): octagram .gram 语法模型（读取端 + 整句打分 + 资源包） (#9180) — `crates/host-api/src/lib.rs`
- `6df1f3047c` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): Shift+S 进入符号模式 (#9135) — `crates/host-api/src/lib.rs`
- `c8c3c883c5` 2026-10-23 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(mixed-input): 候选混输总开关与首页英文候选数上限 (#9252) — `crates/host-api/src/lib.rs`
- `5a3b741191` 2026-10-25 cyj-hashtag `<1830323754@qq.com>`: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/host-api/src/lib.rs`
- `5712e5948d` 2026-11-06 calciTEA `<272649940+nuthatadf@users.noreply.github.com>`: feat(android): 14/18 键辅助码筛选候选 (#11016) — `crates/host-api/src/lib.rs`
- `4e1a01ccb8` 2026-11-08 calciTEA `<272649940+nuthatadf@users.noreply.github.com>`: fix(host-api): 覆盖升级换了随包词库锁后仍从更新记录找到随包辅助码表 (#11140) — `crates/host-api/src/lib.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `f532896265` — 47 lines: 526,528-553,559-560,574-578,978-981,1087,1099,1108,1131,1247-1249,1255,2581
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `277e2f1b60` — 22 lines: 2233-2238,2241-2254,2599-2600
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `395b2f10a5` — 10 lines: 561-570
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `fe7306b720` — 9 lines: 302-303,939-941,2568-2571
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `c8c3c883c5` — 7 lines: 925,929,1477-1479,2531,2536
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `23bd699fdf` — 5 lines: 918,1480-1482,2525
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `a333147a72` — 4 lines: 588-589,2612-2613
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `9ea6089311` — 4 lines: 1465-1467,2519
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `8dc7947295` — 3 lines: 393,944,2548
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `ee622e4b12` — 3 lines: 1485-1487
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `4f34394b1a` — 2 lines: 945,2549
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `6df1f3047c` — 2 lines: 957,2561
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `c4b60281a9` — 1 lines: 699
- cyj-hashtag `<1830323754@qq.com>` — `crates/host-api/src/lib.rs` — commit `5a3b741191` — 15 lines: 304-305,898-899,1942-1945,2307,2309,2587-2590,3345
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `4e1a01ccb8` — 9 lines: 2163,2166-2173
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/host-api/src/lib.rs` — commit `5712e5948d` — 4 lines: 63-64,965,2601
- Jia Sui `<jsfaint@gmail.com>` — `crates/host-api/src/lib.rs` — commit `7a3777242d` — 7 lines: 982-983,986-987,1067,2506-2507
- Jia Sui `<jsfaint@gmail.com>` — `crates/host-api/src/lib.rs` — commit `4bd94da53a` — 3 lines: 1462,1475-1476
- Jia Sui `<jsfaint@gmail.com>` — `crates/host-api/src/lib.rs` — commit `20966fb29c` — 2 lines: 846-847
- Adreno5 `<3855904186@qq.com>` — `crates/host-api/src/lib.rs` — commit `284cc68c8f` — 3 lines: 1468-1470
- yyy735934-prog `<yyy735934@gmail.com>` — `crates/host-api/src/lib.rs` — commit `1359eb4dfa` — 1 lines: 182
- yyy735934-prog `<yyy735934@gmail.com>` — `crates/host-api/src/lib.rs` — commit `656023dd51` — 1 lines: 184
- clearing `<yyy725934@gmail.com>` — `crates/host-api/src/lib.rs` — commit `2a71462b35` — 1 lines: 181

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/host-api/src/lib.rs`
- `1359eb4dfa` (commit author yyy735934-prog `<yyy735934@gmail.com>`) trailer clearing `<yyy725934@gmail.com>` [**external**]: feat(translation): dictionary English glosses for characters and words (#2609) — `crates/host-api/src/lib.rs`
- `164f057f0f` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(host): install the model as its own artifact, not beside the dictionaries — `crates/host-api/src/lib.rs`
- `207ac014dc` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(resources): let iOS release bundles prepare without the Japanese dictionary group (#8077) — `crates/host-api/src/lib.rs`
- `24fcd0e1b6` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 `<noreply@anthropic.com>` [AI tool or bot]: fix(windows): keep 默认输入状态 out of the Engine's English mode — `crates/host-api/src/lib.rs`
- `2d83b402b6` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(windows): show the offline English gloss on candidates (#2162) — `crates/host-api/src/lib.rs`
- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/lib.rs`
- `40353588ea` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#5429) — `crates/host-api/src/lib.rs`
- `40353588ea` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Jia Sui `<jsfaint@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#5429) — `crates/host-api/src/lib.rs`
- `4a89fa6008` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(workspace): make the lint policy reach every member — `crates/host-api/src/lib.rs`
- `51999d3da2` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor: move oversized inline test modules into their own files — `crates/host-api/src/lib.rs`
- `5a3b741191` (commit author cyj-hashtag `<1830323754@qq.com>`) trailer cyj-hashtag `<328945561+cyj-hashtag@users.noreply.github.com>` [**external**]: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/host-api/src/lib.rs`
- `5e26a9b9de` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(tauri): reach capture device names through host-api (#2174) — `crates/host-api/src/lib.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/host-api/src/lib.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/host-api/src/lib.rs`
- `656023dd51` (commit author yyy735934-prog `<yyy735934@gmail.com>`) trailer clearing `<yyy725934@gmail.com>` [**external**]: feat: word-by-word English breakdown under sentence candidates (#2610) — `crates/host-api/src/lib.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/host-api/src/lib.rs`
- `805d22b65e` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(runtime): rerank decoder-assembled candidates with the sentence model — `crates/host-api/src/lib.rs`
- `8850679e1d` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: style(rust): apply rustfmt to the shared crates — `crates/host-api/src/lib.rs`
- `96b647b363` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(host-api): make the AI request bridge compile and pass (#2140) — `crates/host-api/src/lib.rs`
- `a1f9675605` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(windows): read the real emoji catalog instead of the built-in fallback (#2104) — `crates/host-api/src/lib.rs`
- `ab3652d3ee` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore: clear the workspace clippy warnings (#2235) — `crates/host-api/src/lib.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/lib.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/lib.rs`
- `c39778bb16` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(input): 半截词留在组字里，整条词一次上屏 — `crates/host-api/src/lib.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/lib.rs`
- `d12c20ac51` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(windows): 词库新增在维护锁、代次和结果显示三处不再静默失败 (#9642) — `crates/host-api/src/lib.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/host-api/src/lib.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/host-api/src/lib.rs`
- `fa0438cd71` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(android): 完整版只带中文资源，其他语言和语音运行库按需下载 (#5157) — `crates/host-api/src/lib.rs`

### crates/host-api/src/lifecycle.rs, lifecycle/tests.rs, ffi/lifecycle.rs, tests/lifecycle_traces.rs

Files: 4; surviving lines at the baseline: 3409; distinct commits in the per-file `--follow` logs: 42.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 26 | 3137 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 10 | 221 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 3 | 41 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 2 | 7 |
| calciTEA `<272649940+nuthatadf@users.noreply.github.com>` | **external** | 1 | 2 |
| Evan `<e-hu@unext.jp>` | maintainer | 0 | 1 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `6ec1ec391a` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(macos): 修复停顿后按空格被整句重排卡住 (#8996) — `crates/host-api/src/ffi/lifecycle.rs`
- `6df1f3047c` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): Shift+S 进入符号模式 (#9135) — `crates/host-api/src/lifecycle.rs`, `crates/host-api/src/lifecycle/tests.rs`
- `5712e5948d` 2026-11-06 calciTEA `<272649940+nuthatadf@users.noreply.github.com>`: feat(android): 14/18 键辅助码筛选候选 (#11016) — `crates/host-api/src/lifecycle.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/lifecycle.rs` — commit `6ec1ec391a` — 2 lines: 62-63
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lifecycle.rs` — commit `6df1f3047c` — 3 lines: 176-177,199
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/lifecycle/tests.rs` — commit `6df1f3047c` — 2 lines: 617-618
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/host-api/src/lifecycle.rs` — commit `5712e5948d` — 2 lines: 126,129

Co-authored-by trailers naming someone other than the maintainer:

- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi/lifecycle.rs`

### crates/host-api/src/ffi/input.rs

Files: 1; surviving lines at the baseline: 1061; distinct commits in the per-file `--follow` logs: 46.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 19 | 610 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 12 | 191 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 10 | 115 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 2 | 71 |
| SlimeNull `<slimenull@outlook.com>` | **external** | 1 | 32 |
| calciTEA `<272649940+nuthatadf@users.noreply.github.com>` | **external** | 1 | 13 |
| xcv58 `<i@xcv58.com>` | **external** | 1 | 3 |
| Evan `<e-hu@unext.jp>` | maintainer | 0 | 26 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `0e4dfcfd81` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(input): 中英日循环切换 (#9136) — `crates/host-api/src/ffi/input.rs`
- `1552ce2fcc` 2026-10-23 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(punctuation): 六宿主本地表跟进契约，顿号空格反查随开关 (#9301) — `crates/host-api/src/ffi/input.rs`
- `46e66d7c10` 2026-10-26 SlimeNull `<slimenull@outlook.com>`: feat(runtime): 宿主可报告显示页，选词快捷键与翻译查询按看得见的候选 — `crates/host-api/src/ffi/input.rs`
- `a28cf7e353` 2026-11-03 xcv58 `<i@xcv58.com>`: feat(ios): add Chinese and English swipe input on one keyboard (#10807) — `crates/host-api/src/ffi/input.rs`
- `5712e5948d` 2026-11-06 calciTEA `<272649940+nuthatadf@users.noreply.github.com>`: feat(android): 14/18 键辅助码筛选候选 (#11016) — `crates/host-api/src/ffi/input.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/input.rs` — commit `0e4dfcfd81` — 69 lines: 128-130,141-206
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/input.rs` — commit `1552ce2fcc` — 2 lines: 548-549
- SlimeNull `<slimenull@outlook.com>` — `crates/host-api/src/ffi/input.rs` — commit `46e66d7c10` — 32 lines: 988-990,998-1008,1011-1023,1025-1029
- calciTEA `<272649940+nuthatadf@users.noreply.github.com>` — `crates/host-api/src/ffi/input.rs` — commit `5712e5948d` — 13 lines: 373-385
- xcv58 `<i@xcv58.com>` — `crates/host-api/src/ffi/input.rs` — commit `a28cf7e353` — 3 lines: 926-927,968

Co-authored-by trailers naming someone other than the maintainer:

- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi/input.rs`
- `46e66d7c10` (commit author SlimeNull `<slimenull@outlook.com>`) trailer Claude Opus 5.5 `<noreply@anthropic.com>` [AI tool or bot]: feat(runtime): 宿主可报告显示页，选词快捷键与翻译查询按看得见的候选 — `crates/host-api/src/ffi/input.rs`
- `c3fa0dffef` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(input): Home 与 End 到候选列表的两端，而不是当前页的两端 — `crates/host-api/src/ffi/input.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/ffi/input.rs`

### crates/host-api/src/ffi/session.rs

Files: 1; surviving lines at the baseline: 532; distinct commits in the per-file `--follow` logs: 78.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 29 | 207 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 28 | 211 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 12 | 101 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 6 | 7 |
| cyj-hashtag `<1830323754@qq.com>` | **external** | 1 | 2 |
| Adreno5 `<3855904186@qq.com>` | **external** | 1 | 1 |
| Jia Sui `<jsfaint@gmail.com>` | **external** | 1 | 1 |
| Evan `<e-hu@unext.jp>` | maintainer | 0 | 2 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `4bd94da53a` 2026-10-09 Jia Sui `<jsfaint@gmail.com>`: fix(wubi): 四码唯一自动上屏接入共享偏好，各平台开关真正生效 — `crates/host-api/src/ffi/session.rs`
- `284cc68c8f` 2026-10-17 Adreno5 `<3855904186@qq.com>`: feat(input): 左右键在输入串两端移动候选 (#8346) — `crates/host-api/src/ffi/session.rs`
- `9ea6089311` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(input): Esc 保留已选词与回车学英文词可配 (#9131) — `crates/host-api/src/ffi/session.rs`
- `23bd699fdf` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(wubi): z 通配、四码唯一判定与五码顶字可配 (#9134) — `crates/host-api/src/ffi/session.rs`
- `fe7306b720` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(preferences): 快捷短语混输与调频两个共享偏好（A3+A4） (#9254) — `crates/host-api/src/ffi/session.rs`
- `c4b60281a9` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(ai): DeepSeek 思考强度与每提供方接口地址/模型记忆 (#9250) — `crates/host-api/src/ffi/session.rs`
- `ee622e4b12` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(macos): 「二三候选」键接入共享运行时，macOS 可用 ;/' 选词 (#9242) — `crates/host-api/src/ffi/session.rs`
- `c8c3c883c5` 2026-10-23 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(mixed-input): 候选混输总开关与首页英文候选数上限 (#9252) — `crates/host-api/src/ffi/session.rs`
- `5a3b741191` 2026-10-25 cyj-hashtag `<1830323754@qq.com>`: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/host-api/src/ffi/session.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `fe7306b720` — 2 lines: 78,234
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `c4b60281a9` — 1 lines: 50
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `c8c3c883c5` — 1 lines: 143
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `9ea6089311` — 1 lines: 153
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `23bd699fdf` — 1 lines: 157
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/session.rs` — commit `ee622e4b12` — 1 lines: 159
- cyj-hashtag `<1830323754@qq.com>` — `crates/host-api/src/ffi/session.rs` — commit `5a3b741191` — 2 lines: 79,235
- Adreno5 `<3855904186@qq.com>` — `crates/host-api/src/ffi/session.rs` — commit `284cc68c8f` — 1 lines: 154
- Jia Sui `<jsfaint@gmail.com>` — `crates/host-api/src/ffi/session.rs` — commit `4bd94da53a` — 1 lines: 156

Co-authored-by trailers naming someone other than the maintainer:

- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi/session.rs`
- `5a3b741191` (commit author cyj-hashtag `<1830323754@qq.com>`) trailer cyj-hashtag `<328945561+cyj-hashtag@users.noreply.github.com>` [**external**]: feat(korean): 为桌面韩语输入增加可选罗马字布局 (#9379) — `crates/host-api/src/ffi/session.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/ffi/session.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/ffi/session.rs`
- `c39778bb16` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(input): 半截词留在组字里，整条词一次上屏 — `crates/host-api/src/ffi/session.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/ffi/session.rs`

### crates/host-api/src/ffi/settled.rs

Files: 1; surviving lines at the baseline: 328; distinct commits in the per-file `--follow` logs: 3.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 48 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 1 | 269 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 9 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 0 | 2 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `6ec1ec391a` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(macos): 修复停顿后按空格被整句重排卡住 (#8996) — `crates/host-api/src/ffi/settled.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/settled.rs` — commit `6ec1ec391a` — 269 lines: 1-7,10-98,100-101,104-167,198,204-209,211-216,220-287,303-328

### crates/host-api/src/ffi.rs (whole file; the rerank-mounting region is broken out in the next section)

Files: 1; surviving lines at the baseline: 1122; distinct commits in the per-file `--follow` logs: 51.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 25 | 915 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 15 | 141 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 9 | 62 |
| Evan Hu `<suzukaze.haduki@gmail.com>` | maintainer | 1 | 2 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 1 | 2 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `6ec1ec391a` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: fix(macos): 修复停顿后按空格被整句重排卡住 (#8996) — `crates/host-api/src/ffi.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi.rs` — commit `6ec1ec391a` — 2 lines: 1083,1114

Co-authored-by trailers naming someone other than the maintainer:

- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi.rs`
- `40353588ea` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#5429) — `crates/host-api/src/ffi.rs`
- `40353588ea` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Jia Sui `<jsfaint@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#5429) — `crates/host-api/src/ffi.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/host-api/src/ffi.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/ffi.rs`
- `c0b2303c5c` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3810) — `crates/host-api/src/ffi.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/ffi.rs`
- `fa0438cd71` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(android): 完整版只带中文资源，其他语言和语音运行库按需下载 (#5157) — `crates/host-api/src/ffi.rs`

### crates/host-api/src/ffi/translation.rs and ffi/translation/gloss_limit_tests.rs

Files: 2; surviving lines at the baseline: 1314; distinct commits in the per-file `--follow` logs: 58.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 30 | 552 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 17 | 338 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 7 | 329 |
| yyy735934-prog `<yyy735934@gmail.com>` | **external** | 2 | 54 |
| clearing `<yyy725934@gmail.com>` | **external** | 1 | 37 |
| CuartPyaw `<mxxlox9@gmail.com>` | **external** | 1 | 2 |
| Evan `<e-hu@unext.jp>` | maintainer | 0 | 2 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `2a71462b35` 2026-09-24 clearing `<yyy725934@gmail.com>`: feat(translation): offline English pronunciation for candidate glosses — `crates/host-api/src/ffi/translation.rs`
- `656023dd51` 2026-10-08 yyy735934-prog `<yyy735934@gmail.com>`: feat: word-by-word English breakdown under sentence candidates (#2610) — `crates/host-api/src/ffi/translation.rs`
- `1359eb4dfa` 2026-10-08 yyy735934-prog `<yyy735934@gmail.com>`: feat(translation): dictionary English glosses for characters and words (#2609) — `crates/host-api/src/ffi/translation.rs`
- `4ff610ef4d` 2026-10-11 CuartPyaw `<mxxlox9@gmail.com>`: fix(runtime): merge candidate glosses within one generation — `crates/host-api/src/ffi/translation.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- yyy735934-prog `<yyy735934@gmail.com>` — `crates/host-api/src/ffi/translation.rs` — commit `656023dd51` — 30 lines: 958-959,965,975,980-983,987-993,1001-1005,1010-1015,1019-1022
- yyy735934-prog `<yyy735934@gmail.com>` — `crates/host-api/src/ffi/translation.rs` — commit `1359eb4dfa` — 24 lines: 726-727,730-745,748-753
- clearing `<yyy725934@gmail.com>` — `crates/host-api/src/ffi/translation.rs` — commit `2a71462b35` — 37 lines: 828-829,831-832,842,848-850,858,862-871,877,882,905-906,910,945-947,949-957,998
- CuartPyaw `<mxxlox9@gmail.com>` — `crates/host-api/src/ffi/translation.rs` — commit `4ff610ef4d` — 2 lines: 492-493

Co-authored-by trailers naming someone other than the maintainer:

- `1359eb4dfa` (commit author yyy735934-prog `<yyy735934@gmail.com>`) trailer clearing `<yyy725934@gmail.com>` [**external**]: feat(translation): dictionary English glosses for characters and words (#2609) — `crates/host-api/src/ffi/translation.rs`
- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi/translation.rs`
- `656023dd51` (commit author yyy735934-prog `<yyy735934@gmail.com>`) trailer clearing `<yyy725934@gmail.com>` [**external**]: feat: word-by-word English breakdown under sentence candidates (#2610) — `crates/host-api/src/ffi/translation.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/host-api/src/ffi/translation.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/ffi/translation.rs`
- `fa0438cd71` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(android): 完整版只带中文资源，其他语言和语音运行库按需下载 (#5157) — `crates/host-api/src/ffi/translation.rs`

### crates/host-api/src/ffi/providers.rs

Files: 1; surviving lines at the baseline: 1034; distinct commits in the per-file `--follow` logs: 60.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 23 | 299 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 19 | 247 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 16 | 473 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 1 | 12 |
| clearing `<yyy725934@gmail.com>` | **external** | 1 | 3 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `2a71462b35` 2026-09-24 clearing `<yyy725934@gmail.com>`: feat(translation): offline English pronunciation for candidate glosses — `crates/host-api/src/ffi/providers.rs`
- `3a8c774fe4` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(translation): 候选翻译服务新增「AI 辅助」，复用 AI 联想凭据 (#9251) — `crates/host-api/src/ffi/providers.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/host-api/src/ffi/providers.rs` — commit `3a8c774fe4` — 12 lines: 240-243,273,276-278,283,286-288
- clearing `<yyy725934@gmail.com>` — `crates/host-api/src/ffi/providers.rs` — commit `2a71462b35` — 3 lines: 575-577

Co-authored-by trailers naming someone other than the maintainer:

- `3615bd3b2e` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(host-api): separate the C ABI from what the library does — `crates/host-api/src/ffi/providers.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/host-api/src/ffi/providers.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/ffi/providers.rs`
- `fa0438cd71` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: feat(android): 完整版只带中文资源，其他语言和语音运行库按需下载 (#5157) — `crates/host-api/src/ffi/providers.rs`

### crates/host-api/src/scripts.rs and scripts/

Files: 3; surviving lines at the baseline: 1924; distinct commits in the per-file `--follow` logs: 22.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 15 | 1505 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 6 | 372 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 1 | 47 |

### crates/script-runtime (whole crate)

Files: 7; surviving lines at the baseline: 7158; distinct commits in the per-file `--follow` logs: 27.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 20 | 5756 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 5 | 1394 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 1 | 6 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 1 | 2 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `6df1f3047c` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(engine): Shift+S 进入符号模式 (#9135) — `crates/script-runtime/src/abi.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/script-runtime/src/abi.rs` — commit `6df1f3047c` — 2 lines: 161,177

### crates/onnx-rerank (whole crate)

Files: 15; surviving lines at the baseline: 1429; distinct commits in the per-file `--follow` logs: 6.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 6 | 1415 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 14 |

### crates/client-core/src/punctuation.rs

Files: 1; surviving lines at the baseline: 820; distinct commits in the per-file `--follow` logs: 11.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 7 | 610 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 2 | 139 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 71 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `a333147a72` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(punctuation): 顿号自定义：\ 与 / 可独立开关（契约第 4 版） (#9241) — `crates/client-core/src/punctuation.rs`
- `1552ce2fcc` 2026-10-23 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(punctuation): 六宿主本地表跟进契约，顿号空格反查随开关 (#9301) — `crates/client-core/src/punctuation.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-core/src/punctuation.rs` — commit `1552ce2fcc` — 90 lines: 207-217,220-221,229,264-265,277,589,604-608,611-614,624-628,631,635-638,642-685,688-689,691,695,699,702,704,708,715
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-core/src/punctuation.rs` — commit `a333147a72` — 49 lines: 14-15,19-22,25-28,31-37,44,52-53,639-641,758,791,795-799,801-819

### crates/client-core/src/translation.rs and translation/

Files: 3; surviving lines at the baseline: 1532; distinct commits in the per-file `--follow` logs: 73.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan Hu `<e-hu@unext.jp>` | maintainer | 31 | 571 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 29 | 289 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 9 | 303 |
| Evan Hu `<suzukaze.haduki@gmail.com>` | maintainer | 4 | 366 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 0 | 3 |

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-core/src/translation/aliyun.rs` — commit `fb9a250acb` — 3 lines: 190-192

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/client-core/src/translation.rs`

### crates/client-base/src/chinese_conversion.rs (with its pre-move history in client-core) and crates/client-base/build.rs

Files: 2; surviving lines at the baseline: 786; distinct commits in the per-file `--follow` logs: 11.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 7 | 403 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 3 | 178 |
| BeeeeeMo `<hi@beeeeemo.dev>` | **external** | 1 | 205 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `7e143ee964` 2026-10-14 BeeeeeMo `<hi@beeeeemo.dev>`: feat(client-core): 繁体输出支持 OpenCC s2tw 与 s2twp 配置 — `crates/client-base/src/chinese_conversion.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- BeeeeeMo `<hi@beeeeemo.dev>` — `crates/client-base/src/chinese_conversion.rs` — commit `7e143ee964` — 205 lines: 1,10-11,36-64,145-160,165-169,172,177-185,188-192,195-215,217-219,223-246,249-250,255,259,261,369,469-551

### crates/client-base/src/text.rs (`is_bounded_text`, design section 2.1)

Files: 1; surviving lines at the baseline: 170; distinct commits in the per-file `--follow` logs: 28.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 26 | 148 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 15 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 4 |
| Evan `<e-hu@unext.jp>` | maintainer | 0 | 3 |

## 8. 只搬一部分的文件：按区段的 blame

`lib.rs` 和 `ffi.rs` 只搬设计第 2.1 节点名的部分，`preferences.rs` 只搬三个小定义。下表按基线行号截取这些区段，统计 blame。区段边界取自基线上的函数起止，和设计引用的行号对照写在「What」一栏。

| File | Baseline lines | What | Authors of the surviving lines (blame) | Non-maintainer lines |
|---|---|---|---|---|
| `crates/host-api/src/lib.rs` | 593-660 | `engine_chinese_punctuation`, `caps_lock_punctuation` (caps-lock punctuation rerouting) | 小莫 `<suzukaze.haduki@gmail.com>` 45; Evan `<suzukaze.haduki@gmail.com>` 18; Evan Hu `<e-hu@unext.jp>` 5 | none |
| `crates/host-api/src/lib.rs` | 843-1532 | `HostSession::apply_pending` through `preferences_response`, including `complete_transition` (1275) and `update` (1365); design `lib.rs:844-1534` | 小莫 `<suzukaze.haduki@gmail.com>` 330; Evan Hu `<e-hu@unext.jp>` 274; Evan `<suzukaze.haduki@gmail.com>` 37; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 33; Jia Sui `<jsfaint@gmail.com>` 10; Adreno5 `<3855904186@qq.com>` 3; cyj-hashtag `<1830323754@qq.com>` 2; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 1 | Jia Sui `<jsfaint@gmail.com>` commit `20966fb29c` lines 846-847; cyj-hashtag `<1830323754@qq.com>` commit `5a3b741191` lines 898-899; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `23bd699fdf` lines 918,1480-1482; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `c8c3c883c5` lines 925,929,1477-1479; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `fe7306b720` lines 939-941; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `8dc7947295` lines 944; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `4f34394b1a` lines 945; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `6df1f3047c` lines 957; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` commit `5712e5948d` lines 965; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `f532896265` lines 978-981,1087,1099,1108,1131,1247-1249,1255; Jia Sui `<jsfaint@gmail.com>` commit `7a3777242d` lines 982-983,986-987,1067; Jia Sui `<jsfaint@gmail.com>` commit `4bd94da53a` lines 1462,1475-1476; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `9ea6089311` lines 1465-1467; Adreno5 `<3855904186@qq.com>` commit `284cc68c8f` lines 1468-1470; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `ee622e4b12` lines 1485-1487 |
| `crates/host-api/src/lib.rs` | 2466-2635 | `HostOptions::into_engine_options`; design `lib.rs:2467` | Evan Hu `<e-hu@unext.jp>` 77; 小莫 `<suzukaze.haduki@gmail.com>` 59; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 16; Evan `<suzukaze.haduki@gmail.com>` 11; cyj-hashtag `<1830323754@qq.com>` 4; Jia Sui `<jsfaint@gmail.com>` 2; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 1 | Jia Sui `<jsfaint@gmail.com>` commit `7a3777242d` lines 2506-2507; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `9ea6089311` lines 2519; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `23bd699fdf` lines 2525; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `c8c3c883c5` lines 2531,2536; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `8dc7947295` lines 2548; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `4f34394b1a` lines 2549; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `6df1f3047c` lines 2561; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `fe7306b720` lines 2568-2571; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `f532896265` lines 2581; cyj-hashtag `<1830323754@qq.com>` commit `5a3b741191` lines 2587-2590; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `277e2f1b60` lines 2599-2600; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` commit `5712e5948d` lines 2601; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` commit `a333147a72` lines 2612-2613 |
| `crates/host-api/src/lib.rs` | 2636-2729 | `settled_model_beside`, `load_keyboard_reranker`, `load_settled_model`, `bundled_settled_model`; design `lib.rs:2646-2719` | 小莫 `<suzukaze.haduki@gmail.com>` 79; Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 6 | none |
| `crates/host-api/src/lib.rs` | 4021-4107 | `dispatch`, `dispatch_call`, `dispatch_value`; design `lib.rs:4021-4110` | Evan Hu `<e-hu@unext.jp>` 47; 小莫 `<suzukaze.haduki@gmail.com>` 36; Evan `<suzukaze.haduki@gmail.com>` 4 | none |
| `crates/host-api/src/ffi.rs` | 459-1048 | sentence-model and ONNX reranker mounting, `SENTENCE_MODELS` / `RERANKERS` caches, low-memory gating; design `ffi.rs:610-1048`, `483`, `765` | 小莫 `<suzukaze.haduki@gmail.com>` 585; Evan Hu `<e-hu@unext.jp>` 3; Evan `<suzukaze.haduki@gmail.com>` 2 | none |
| `crates/client-core/src/preferences.rs` | 158-177 | `TouchKeyboardLayout` with its doc comment | 小莫 `<suzukaze.haduki@gmail.com>` 9; Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 2 | none |
| `crates/client-core/src/preferences.rs` | 1580-1591 | `CharacterWidthPreference` (character width) with its doc comment | Evan `<suzukaze.haduki@gmail.com>` 8; Evan Hu `<e-hu@unext.jp>` 4 | none |
| `crates/client-core/src/preferences.rs` | 7270-7279 | `MAX_CANDIDATE_PAGE_SIZE` with its doc comment | Evan Hu `<e-hu@unext.jp>` 7; 小莫 `<suzukaze.haduki@gmail.com>` 3 | none |

## 9. 设计第 10.1 节问题 10 和第 2.1 节在线编解码器新增的文件

这 24 个文件在基线上共 10,449 行，blame 归给维护者 10,169 行（97.32%），外部 280 行（2.68%），全部是 `Galaxy Roaming` 的 4 个提交；`ai.rs` 里的 188 行来自 `c4b60281a9`（#9250，DeepSeek 思考强度与每提供方接口地址）。`crates/host-api/src/ffi/host.rs` 里的 `msime_client_relay_cloud_clipboard_exchange`（`host.rs:2950`）和 `ffi/providers.rs` 里的 `msime_client_cloud_clipboard_e2e`（`providers.rs:728`）只是 C ABI 薄壳，前者所在的 `host.rs` 没有按整个文件查；`ffi/providers.rs` 与 `ffi/translation.rs`（`msime_client_account_gloss`，`translation.rs:1151`）已在第 7 节。

| Identity | Class | Own commits | Surviving lines | Co-authored-by on commits | Files |
|---|---|---|---|---|---|
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | `7fa9f5d094`, `af656ddd61`, `c4b60281a9`, `fb9a250acb` | 280 | - | 4 |
| Claude Opus 5 (1M context) `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `1047d9f3a3`, `6df15ff9df`, `6f73c8eb13`, `83f29a42c8`, `ab3652d3ee` | 8 |
| Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` | AI tool or bot | - | 0 | `645763d114`, `803bc07bcd`, `dcd4dc562f` | 3 |
| Kexuan Yang `<kexuan.yang@gmail.com>` | **external** | - | 0 | `645763d114`, `cb607d7ba4`, `dcd4dc562f` | 2 |

### Cloud clipboard E2E v1: crates/client-core/src/cloud.rs, cloud/clipboard_e2e.rs, cloud/clipboard_e2e_tests.rs

Files: 3; surviving lines at the baseline: 2523; distinct commits in the per-file `--follow` logs: 19.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 7 | 304 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 6 | 2170 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 4 | 49 |
| Evan `<e-hu@unext.jp>` | maintainer | 2 | 0 |

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/client-core/src/cloud.rs`

### Account cloud clipboard requests: crates/client-services/src/account/clipboard.rs, clipboard_tests.rs

Files: 2; surviving lines at the baseline: 858; distinct commits in the per-file `--follow` logs: 6.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 5 | 175 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 1 | 633 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 0 | 50 |

### Relay exchange: crates/client-services/src/clipboard_relay.rs, clipboard_relay_tests.rs

Files: 2; surviving lines at the baseline: 1051; distinct commits in the per-file `--follow` logs: 11.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 9 | 920 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 1 | 82 |
| 小莫 `<e-hu@unext.jp>` | maintainer | 1 | 1 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 36 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 0 | 12 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `af656ddd61` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(network): 支持系统/直连/自定义代理 (#9133) — `crates/client-services/src/clipboard_relay.rs`, `crates/client-services/src/clipboard_relay_tests.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-services/src/clipboard_relay.rs` — commit `af656ddd61` — 2 lines: 301-302
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-services/src/clipboard_relay_tests.rs` — commit `af656ddd61` — 80 lines: 278-357

### Account glosses: crates/client-services/src/account/translate.rs

Files: 1; surviving lines at the baseline: 290; distinct commits in the per-file `--follow` logs: 2.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 285 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 0 | 3 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 2 |

### AI chat: crates/client-services/src/account/chat_stream.rs (+tests), crates/host-api/src/ffi/chat_stream.rs (+tests)

Files: 4; surviving lines at the baseline: 1222; distinct commits in the per-file `--follow` logs: 2.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 1191 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 0 | 25 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 0 | 6 |

### Online candidate requests: crates/client-core/src/cloud/candidates.rs, cloud/candidates/provider.rs

Files: 2; surviving lines at the baseline: 945; distinct commits in the per-file `--follow` logs: 18.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 8 | 44 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 6 | 78 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 2 | 722 |
| Evan `<e-hu@unext.jp>` | maintainer | 2 | 101 |

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/client-core/src/cloud/candidates.rs`
- `6df15ff9df` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(cloud): 撤回云候选预算的改动，本仓原来的 2000ms 是对的 — `crates/client-core/src/cloud/candidates.rs`
- `6f73c8eb13` (commit author Evan Hu `<e-hu@unext.jp>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(cloud): 云候选的等待预算按来源声明一次，两个宿主都读它 — `crates/client-core/src/cloud/candidates.rs`

### AI request construction and translation credentials: crates/client-providers/src/ai.rs, credential/translation.rs

Files: 2; surviving lines at the baseline: 1964; distinct commits in the per-file `--follow` logs: 50.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 22 | 448 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 13 | 636 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 9 | 639 |
| Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` | **external** | 4 | 198 |
| Evan Hu `<suzukaze.haduki@gmail.com>` | maintainer | 1 | 42 |
| 小莫 `<e-hu@unext.jp>` | maintainer | 1 | 1 |

Non-maintainer commits (hash, date, author, subject, files of this group it touched):

- `af656ddd61` 2026-10-21 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(network): 支持系统/直连/自定义代理 (#9133) — `crates/client-providers/src/credential/translation.rs`
- `fb9a250acb` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(ai): Jev TypeSafe Choice API 协议适配层 (#9304) — `crates/client-providers/src/ai.rs`
- `c4b60281a9` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(ai): DeepSeek 思考强度与每提供方接口地址/模型记忆 (#9250) — `crates/client-providers/src/ai.rs`
- `7fa9f5d094` 2026-10-22 Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>`: feat(providers): 服务商目录补齐到 Windows v0.11.1 (#9248) — `crates/client-providers/src/ai.rs`

Surviving non-maintainer lines at the baseline (`git blame -w -M -C -C`; line numbers are the baseline's):

- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-providers/src/ai.rs` — commit `c4b60281a9` — 188 lines: 82-94,97-124,127-145,147-150,160-166,172,175,196,198-200,205-207,246-254,262,265,674-676,682-684,687-704,709-722,727-740,745-760,764-777,856-860,927,952-959,978
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-providers/src/ai.rs` — commit `fb9a250acb` — 2 lines: 8,450
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-providers/src/ai.rs` — commit `7fa9f5d094` — 2 lines: 445-446
- Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` — `crates/client-providers/src/credential/translation.rs` — commit `af656ddd61` — 6 lines: 18-19,22-23,25-26

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/client-providers/src/credential/translation.rs`
- `803bc07bcd` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 发布 Android 0.2.1（带上 NDK 安装修复） (#5301) — `crates/client-providers/src/ai.rs`
- `83f29a42c8` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: fix(core): find the AI token under either key the product writes (#2088) — `crates/client-providers/src/ai.rs`

### Doubao auth and frames: crates/client-providers/src/credential/doubao_auth.rs, voice/doubao_frame.rs, crates/host-api/src/doubao_auth.rs

Files: 3; surviving lines at the baseline: 396; distinct commits in the per-file `--follow` logs: 23.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 18 | 363 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 4 | 18 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 1 | 15 |

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/client-providers/src/credential/doubao_auth.rs`, `crates/client-providers/src/voice/doubao_frame.rs`, `crates/host-api/src/doubao_auth.rs`
- `ab3652d3ee` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore: clear the workspace clippy warnings (#2235) — `crates/client-providers/src/voice/doubao_frame.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/client-providers/src/credential/doubao_auth.rs`
- `dcd4dc562f` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3853) — `crates/client-providers/src/credential/doubao_auth.rs`

### Tencent TC3, NiuTrans and learned translation: crates/host-api/src/tencent_translation.rs, niutrans_translation.rs, learned_translation.rs

Files: 3; surviving lines at the baseline: 799; distinct commits in the per-file `--follow` logs: 42.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 27 | 190 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 8 | 598 |
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 7 | 11 |

Co-authored-by trailers naming someone other than the maintainer:

- `1047d9f3a3` (commit author Evan `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: refactor(client-core): group the crate's modules by domain — `crates/host-api/src/learned_translation.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Claude Opus 5.5 (1M context) `<noreply@anthropic.com>` [AI tool or bot]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/host-api/src/learned_translation.rs`
- `645763d114` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 同步 develop 到 main（版本号不变） (#3776) — `crates/host-api/src/learned_translation.rs`
- `cb607d7ba4` (commit author 小莫 `<suzukaze.haduki@gmail.com>`) trailer Kexuan Yang `<kexuan.yang@gmail.com>` [**external**]: chore(release): 发布 0.52.0 (#3641) — `crates/host-api/src/learned_translation.rs`

### Read-only guard and Chinese-English spacing used by dispatch_value / complete_transition: crates/host-api/src/read_only_state.rs, chinese_english_spacing.rs

Files: 2; surviving lines at the baseline: 401; distinct commits in the per-file `--follow` logs: 5.

| Author (name and email as recorded) | Class | Commits touching these files | Surviving lines (blame) |
|---|---|---|---|
| 小莫 `<suzukaze.haduki@gmail.com>` | maintainer | 3 | 231 |
| Evan `<suzukaze.haduki@gmail.com>` | maintainer | 1 | 165 |
| Evan Hu `<e-hu@unext.jp>` | maintainer | 1 | 5 |

## 10. 编进或随 libmsime_engine 范围分发的第三方数据与依赖

| 内容 | 怎样进入产物 | 仓库里声明的许可证 | 文件 |
|---|---|---|---|
| OpenCC 词典表 9 张：`CJK_Compatibility_Ideographs.txt`、`STPhrases.txt`、`STPhrases_GeneratedFromRegionalPhrases.txt`、`STCharacters.txt`、`TWPhrases.txt`、`TWVariantsPhrases.txt`、`TWVariants.txt`、`TSPhrases.txt`、`TSCharacters.txt`，OpenCC 提交 `26753884f1984add422f3b0249ccee8613deaff6` | `include_str!` 编进二进制（`crates/client-base/src/chinese_conversion.rs:20-35`）；构建时由 `crates/client-base/build.rs:11-53` 调 `scripts/fetch_opencc.py` 按锁从 msime-dictionary 提交 `4fd95815adf5e93b7ad835f048348dd3fe341777` 的 `sources/opencc/` 取回，经 `MSIME_OPENCC_DIR` 传给编译器，文件不进本仓库（`7e143ee964` 时它们还提交在 `crates/client-core/data/opencc/`） | Apache-2.0 | 锁 `resources/opencc.lock.json`（含 `sources/opencc/LICENSE`，9165 字节）；全文 `resources/licenses/OpenCC-Apache-2.0.txt`；声明 `docs/third-party.md:397`；`crates/engine/licenses/OpenCC-Apache-2.0.txt` 是同名副本（引擎的拆字表已用 OpenCC 数据，`crates/engine/README.md:106`） |
| chinese-ime-lm crate 0.2.1（crates.io，`Cargo.lock` 里 `checksum = "42bb8611…"`） | 代码依赖：`crates/input-runtime/Cargo.toml:17`，引擎也依赖它（`crates/engine/Cargo.toml:22`）；crate 源码里没有 `include_bytes!`/`include_str!` | Apache-2.0（crate 的 `Cargo.toml` 第 32 行 `license = "Apache-2.0"`，附 `LICENSE`） | `Cargo.lock` |
| 整句重排模型 `model-v1`：`sentence-model.safetensors`（4,486,280 字节，SHA-256 `86ac5295…d1c1`）、`sentence-model-desktop.safetensors`（25,480,184 字节，`0a6ecba6…b469`） | 运行时从资源目录或 `settled-model/` 读取（host-api `ffi.rs`、`lib.rs:2636-2729` 的加载代码，input-runtime 经 chinese-ime-lm 推理），不编进二进制 | 权重 Apache-2.0；训练语料署名（C4 中文部分 ODC-BY、LCCC MIT）写在 safetensors `__metadata__` 里，再分发要保留；上游仓库根目录 `LICENSE` 是 GPL-3.0，`docs/third-party.md:155` 说它管训练代码、不管权重 | 锁 `resources/neural-model.lock.json`（`"license": "Apache-2.0"`）；`resources/licenses/sentence-model-Apache-2.0.txt`（含上游 `model-v1` 提交 `094bbb2f3796cee46aaa25f3d6874dca81b28e72` 的 NOTICE）；`docs/third-party.md:128-162` |
| 按键重排模型 `rerank-v2`：8x448（`lm_step.ort` 30,834,960 字节，`827d9eca…ee58f`）与 6x256（8,220,336 字节，`e036febf…8fc6c`），各带 `model.json`、`vocab.json` | 运行时从 `rerank-model/`、`rerank-model-small/` 读取（`crates/onnx-rerank`），不编进二进制 | Apache-2.0；语料署名（C4 中文部分与 FineWeb-2 中文部分 ODC-BY、LCCC MIT、DeepSeek 生成的合成聊天按 DeepSeek 使用条款）写在图元数据和 `model.json` 的 `attribution` 里，再分发要保留 | 锁 `resources/rerank-model.lock.json`（`"license": "Apache-2.0"`，`source_commit` `5b82758eaf3419dff9555f41bbda2744a56e45c4`）；`resources/licenses/rerank-model-Apache-2.0.txt`；`docs/third-party.md:424-444` |
| ONNX Runtime 1.24.4 精简静态库（提交 `2d924974ef147392ced8409d36bd6d2e7fcc8a74`）与 `ort` / `ort-sys` 2.0.0-rc.15 | `onnx-rerank` 的 `runtime` 特性打开时静态链接（`crates/onnx-rerank/Cargo.toml:21`） | ONNX Runtime MIT；`ort` MIT OR Apache-2.0 | 锁 `resources/onnxruntime-minimal.lock.json`；`resources/licenses/onnxruntime-MIT.txt`、`resources/licenses/onnxruntime-ThirdPartyNotices.txt`；`docs/third-party.md:416-423` |
| `crates/onnx-rerank/tests/fixtures/` 的随机初始化小模型（`lm_step.ort`、`model.json`、`vocab.json`、`golden.jsonl`、`pool.jsonl`、`chars.txt`） | 只给测试用，`README.md` 说由 chinese-ime-lm 的 `neural/choice/export_step.py` 导出，权重随机 | 仓库里没有为这些文件单独声明许可证 | `crates/onnx-rerank/tests/fixtures/README.md` |
| `resources/desktop-dictionary.lock.json` | `include_bytes!` 编进开发工具 `crates/input-runtime/examples/eval_resources/mod.rs:12`（评测示例，不进发布产物） | 本项目自己的锁文件 | 同左 |
| Tatoeba 中文句子（`cmn_sentences_detailed.tsv`） | 只由开发工具 `crates/input-runtime/examples/next_word_eval.rs` 用 `--corpus` 读取，不进仓库 | CC-BY 2.0 FR（`next_word_eval.rs:3` 的注释） | 不在仓库里 |

`crates/script-runtime` 没有内嵌数据，依赖 `wasmi` 2.0.0（`crates/script-runtime/Cargo.toml:14`）；任务书只要求内嵌数据，依赖 crate 的许可证本次没有逐个列出。另外，`scripts/test-engine-license.py:8` 要求 `crates/engine` 里编进去的文件不能来自 crate 目录以外；`chinese_conversion.rs` 今天从构建目录 `MSIME_OPENCC_DIR` 读 OpenCC 表，这条门禁目前只查 `crates/engine`（第 18 行 `ENGINE = ROOT / "crates/engine"`），对新的 engine-runtime 怎么处理由 P1 决定。

## 11. 没有核对的事项

- msime-windows 和 msime-engine（C++）两个仓库的作者：本次没有它们的克隆，第 6 节的引用对应的上游代码由谁写 not checked。
- 2026-10-29 同意记录的原文和覆盖范围（维护者留存，不在仓库里）。
- `clearing <yyy725934@gmail.com>` 与 `yyy735934-prog <yyy735934@gmail.com>`、`Galaxy Roaming` 与 `時崎 ギャラクシー` 是否同一人。
- blame 只追到基线上仍存在的行；被后来改写掉的外部贡献不计入「Surviving lines」，但仍列在提交清单里。blame 的 `-C -C` 只在文件被创建或修改的那次提交里找拷贝来源，跨多次提交的移动可能被归给移动它的人。
- 外部贡献的内容是否构成可受版权保护的表达，属于法律问题，不在本页范围。
- `onnx-rerank` 测试夹具和依赖 crate 的许可证细节。

## 12. 逐文件附表

「Lines blamed to other files at copy time」是 blame 把行归到另一个文件的数量，也就是这个文件的代码最早写在哪里。

| File | Lines | Commits (`--follow`) | Earlier paths in its history | Authors by surviving lines | Lines blamed to other files at copy time |
|---|---|---|---|---|---|
| `crates/input-runtime/Cargo.toml` | 37 | 46 | `crates/client-core/Cargo.toml` | Evan Hu `<e-hu@unext.jp>` 23; 小莫 `<suzukaze.haduki@gmail.com>` 12; Evan `<e-hu@unext.jp>` 1; Evan `<suzukaze.haduki@gmail.com>` 1 | `crates/client-core/Cargo.toml` 5 |
| `crates/input-runtime/examples/build_eval_set.rs` | 84 | 5 | - | Evan Hu `<e-hu@unext.jp>` 83; 小莫 `<suzukaze.haduki@gmail.com>` 1 | - |
| `crates/input-runtime/examples/convert_eval/grid_keys.rs` | 141 | 3 | - | 小莫 `<suzukaze.haduki@gmail.com>` 139; Evan Hu `<suzukaze.haduki@gmail.com>` 2 | `crates/input-runtime/examples/rerank_latency.rs` 3 |
| `crates/input-runtime/examples/convert_eval/main.rs` | 1804 | 36 | - | 小莫 `<suzukaze.haduki@gmail.com>` 1017; Evan Hu `<e-hu@unext.jp>` 659; Evan `<suzukaze.haduki@gmail.com>` 103; Evan Hu `<suzukaze.haduki@gmail.com>` 25 | - |
| `crates/input-runtime/examples/convert_eval/metrics.rs` | 485 | 4 | - | Evan Hu `<e-hu@unext.jp>` 259; 小莫 `<suzukaze.haduki@gmail.com>` 226 | - |
| `crates/input-runtime/examples/convert_eval/touch_noise.rs` | 878 | 5 | - | 小莫 `<suzukaze.haduki@gmail.com>` 457; Evan Hu `<e-hu@unext.jp>` 421 | `crates/input-runtime/examples/convert_eval/main.rs` 15 |
| `crates/input-runtime/examples/eval_resources/mod.rs` | 133 | 1 | - | Evan `<suzukaze.haduki@gmail.com>` 123; 小莫 `<suzukaze.haduki@gmail.com>` 6; Evan Hu `<e-hu@unext.jp>` 4 | `crates/host-api/src/dictionary_updates.rs` 6, `crates/host-api/src/tests.rs` 4, `crates/host-api/src/lib.rs` 1 |
| `crates/input-runtime/examples/harvest_eval_set.rs` | 336 | 4 | - | Evan Hu `<e-hu@unext.jp>` 335; Evan `<suzukaze.haduki@gmail.com>` 1 | `crates/input-runtime/examples/convert_eval/main.rs` 28, `crates/input-runtime/examples/rerank_latency.rs` 13 |
| `crates/input-runtime/examples/japanese_conversion.rs` | 94 | 2 | - | Evan `<suzukaze.haduki@gmail.com>` 66; Evan Hu `<e-hu@unext.jp>` 28 | `crates/input-runtime/examples/local_modes.rs` 8, `crates/engine-bridge/examples/frequency_dictionary.rs` 4, `crates/input-runtime/examples/online_slots.rs` 4, `crates/input-runtime/examples/convert_eval/main.rs` 4, `crates/engine-bridge/examples/query_dictionary.rs` 3, `crates/input-runtime/examples/query_dictionary.rs` 1, `crates/input-runtime/examples/runtime_dictionary.rs` 1, `crates/input-runtime/examples/phrase_progress.rs` 1, `crates/input-runtime/examples/mixed_slots.rs` 1 |
| `crates/input-runtime/examples/local_modes.rs` | 218 | 3 | - | Evan Hu `<e-hu@unext.jp>` 207; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 11 (external) | `crates/engine-bridge/examples/query_dictionary.rs` 10, `crates/input-runtime/examples/convert_eval/main.rs` 4, `crates/input-runtime/src/tests.rs` 4 |
| `crates/input-runtime/examples/mixed_slots.rs` | 152 | 2 | - | Evan Hu `<e-hu@unext.jp>` 152 | `crates/input-runtime/examples/local_modes.rs` 8, `crates/input-runtime/src/tests.rs` 4, `crates/engine-bridge/examples/frequency_dictionary.rs` 4, `crates/input-runtime/examples/convert_eval/main.rs` 4, `crates/engine-bridge/examples/query_dictionary.rs` 3, `crates/input-runtime/examples/online_slots.rs` 3, `crates/engine-bridge/examples/mixed_ordering_dictionary.rs` 2, `crates/input-runtime/examples/query_dictionary.rs` 1, `crates/input-runtime/examples/runtime_dictionary.rs` 1 |
| `crates/input-runtime/examples/next_word_eval.rs` | 606 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 562; Evan Hu `<e-hu@unext.jp>` 40; Evan `<suzukaze.haduki@gmail.com>` 4 | `crates/input-runtime/examples/rerank_latency.rs` 21, `crates/input-runtime/examples/convert_eval/main.rs` 17, `crates/input-runtime/examples/build_eval_set.rs` 2, `crates/input-runtime/examples/local_modes.rs` 2, `crates/input-runtime/src/tests.rs` 1, `crates/input-runtime/examples/phrase_progress.rs` 1 |
| `crates/input-runtime/examples/online_slots.rs` | 136 | 4 | - | Evan Hu `<e-hu@unext.jp>` 115; 小莫 `<suzukaze.haduki@gmail.com>` 21 | `crates/input-runtime/examples/query_dictionary.rs` 6, `crates/input-runtime/examples/local_modes.rs` 5, `crates/engine-bridge/examples/query_dictionary.rs` 5, `crates/input-runtime/src/tests.rs` 4, `crates/engine-bridge/examples/frequency_dictionary.rs` 4 |
| `crates/input-runtime/examples/phrase_progress.rs` | 164 | 3 | - | Evan Hu `<e-hu@unext.jp>` 118; Evan `<suzukaze.haduki@gmail.com>` 46 | `crates/engine-bridge/examples/frequency_dictionary.rs` 4, `crates/input-runtime/examples/convert_eval/main.rs` 4, `crates/engine-bridge/examples/query_dictionary.rs` 3, `crates/input-runtime/examples/local_modes.rs` 3, `crates/input-runtime/examples/online_slots.rs` 2, `crates/input-runtime/examples/rerank_latency.rs` 2, `crates/input-runtime/examples/query_dictionary.rs` 1, `crates/input-runtime/examples/runtime_dictionary.rs` 1, `crates/input-runtime/examples/mixed_slots.rs` 1 |
| `crates/input-runtime/examples/pinyin_timing.rs` | 55 | 2 | - | Evan Hu `<e-hu@unext.jp>` 55 | `crates/input-runtime/examples/convert_eval/main.rs` 4, `crates/input-runtime/examples/rerank_latency.rs` 1 |
| `crates/input-runtime/examples/punctuation_table.rs` | 118 | 4 | - | Evan Hu `<e-hu@unext.jp>` 74; Evan `<suzukaze.haduki@gmail.com>` 40; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 4 (external) | `crates/input-runtime/examples/local_modes.rs` 6, `crates/engine-bridge/examples/frequency_dictionary.rs` 5, `crates/engine-bridge/examples/query_dictionary.rs` 3, `crates/input-runtime/examples/query_dictionary.rs` 1, `crates/input-runtime/examples/runtime_dictionary.rs` 1 |
| `crates/input-runtime/examples/rerank_latency.rs` | 920 | 17 | - | Evan Hu `<e-hu@unext.jp>` 705; 小莫 `<suzukaze.haduki@gmail.com>` 205; Evan `<suzukaze.haduki@gmail.com>` 10 | `crates/input-runtime/examples/convert_eval/main.rs` 35, `crates/input-runtime/examples/build_eval_set.rs` 2 |
| `crates/input-runtime/examples/runtime_dictionary.rs` | 106 | 3 | `crates/input-runtime/examples/query_dictionary.rs` | Evan Hu `<e-hu@unext.jp>` 106 | `crates/input-runtime/examples/query_dictionary.rs` 62, `crates/engine-bridge/examples/query_dictionary.rs` 9 |
| `crates/input-runtime/examples/typing_sim/corpus.rs` | 448 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 445; Evan `<suzukaze.haduki@gmail.com>` 3 | `crates/host-api/src/dictionary.rs` 2, `crates/client-core/src/voice_controller.rs` 1 |
| `crates/input-runtime/examples/typing_sim/latency.rs` | 140 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 140 | - |
| `crates/input-runtime/examples/typing_sim/main.rs` | 1133 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 1086; Evan Hu `<e-hu@unext.jp>` 46; Evan `<suzukaze.haduki@gmail.com>` 1 | `crates/input-runtime/examples/convert_eval/main.rs` 32, `crates/input-runtime/examples/harvest_eval_set.rs` 13, `crates/input-runtime/src/lib.rs` 1, `crates/dict-builder/src/english.rs` 1, `crates/host-api/src/cloud_sync.rs` 1, `crates/input-runtime/examples/rerank_latency.rs` 1 |
| `crates/input-runtime/examples/typing_sim/metrics.rs` | 652 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 652 | - |
| `crates/input-runtime/examples/typing_sim/profile.rs` | 225 | 5 | - | 小莫 `<suzukaze.haduki@gmail.com>` 183; Evan Hu `<e-hu@unext.jp>` 34; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 5 (external); Evan `<suzukaze.haduki@gmail.com>` 2; Evan Hu `<suzukaze.haduki@gmail.com>` 1 | `crates/host-api/src/lib.rs` 32, `crates/input-runtime/examples/convert_eval/main.rs` 18, `crates/engine/src/nine_key.rs` 2, `crates/engine-wasm/tests/parity.rs` 1 |
| `crates/input-runtime/examples/typing_sim/user.rs` | 178 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 178 | - |
| `crates/input-runtime/examples/wubi_reverse_timing.rs` | 81 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 71; Evan Hu `<e-hu@unext.jp>` 10 | `crates/engine-bridge/examples/query_dictionary.rs` 6, `crates/input-runtime/examples/phrase_progress.rs` 2, `crates/input-runtime/examples/pinyin_timing.rs` 2 |
| `crates/input-runtime/src/engine.rs` | 570 | 35 | - | Evan Hu `<e-hu@unext.jp>` 327; 小莫 `<suzukaze.haduki@gmail.com>` 127; Evan `<suzukaze.haduki@gmail.com>` 66; xcv58 `<i@xcv58.com>` 17 (external); Evan `<e-hu@unext.jp>` 16; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 7 (external); calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 5 (external); Jia Sui `<jsfaint@gmail.com>` 4 (external); Evan Hu `<suzukaze.haduki@gmail.com>` 1 | `crates/input-runtime/src/lib.rs` 231 |
| `crates/input-runtime/src/glide_selection.rs` | 16 | 1 | - | xcv58 `<i@xcv58.com>` 16 (external) | - |
| `crates/input-runtime/src/lib.rs` | 112 | 143 | - | Evan Hu `<e-hu@unext.jp>` 76; Evan `<suzukaze.haduki@gmail.com>` 22; Evan `<e-hu@unext.jp>` 5; Evan Hu `<suzukaze.haduki@gmail.com>` 4; 小莫 `<suzukaze.haduki@gmail.com>` 2; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 1 (external); Claude `<noreply@anthropic.com>` 1 (AI tool or bot); xcv58 `<i@xcv58.com>` 1 (external) | `crates/engine/src/host/mod.rs` 3 |
| `crates/input-runtime/src/multilingual.rs` | 146 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 144; Evan Hu `<e-hu@unext.jp>` 2 | `crates/input-runtime/src/runtime.rs` 2 |
| `crates/input-runtime/src/provider_voice_line_tests.rs` | 164 | 2 | - | Evan `<suzukaze.haduki@gmail.com>` 164 | - |
| `crates/input-runtime/src/providers.rs` | 1211 | 54 | - | Evan `<suzukaze.haduki@gmail.com>` 678; Evan Hu `<e-hu@unext.jp>` 308; 小莫 `<suzukaze.haduki@gmail.com>` 134; Evan `<e-hu@unext.jp>` 51; Claude `<noreply@anthropic.com>` 36 (AI tool or bot); Evan Hu `<suzukaze.haduki@gmail.com>` 3; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 1 (external) | `crates/input-runtime/src/lib.rs` 609 |
| `crates/input-runtime/src/runtime.rs` | 4499 | 196 | - | Evan Hu `<e-hu@unext.jp>` 1460; 小莫 `<suzukaze.haduki@gmail.com>` 1330; Evan `<suzukaze.haduki@gmail.com>` 921; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 514 (external); Evan `<e-hu@unext.jp>` 87; SlimeNull `<slimenull@outlook.com>` 62 (external); Adreno5 `<3855904186@qq.com>` 34 (external); Jia Sui `<jsfaint@gmail.com>` 23 (external); 時崎 ギャラクシー `<moebest@outlook.jp>` 14 (external); CuartPyaw `<mxxlox9@gmail.com>` 13 (external); xcv58 `<i@xcv58.com>` 13 (external); calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 12 (external); Evan Hu `<suzukaze.haduki@gmail.com>` 10; Claude `<noreply@anthropic.com>` 6 (AI tool or bot) | `crates/input-runtime/src/lib.rs` 614, `crates/host-api/src/tests.rs` 2 |
| `crates/input-runtime/src/runtime/jianpin_slash.rs` | 99 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 99 | - |
| `crates/input-runtime/src/tests.rs` | 11260 | 229 | - | Evan Hu `<e-hu@unext.jp>` 5212; 小莫 `<suzukaze.haduki@gmail.com>` 2692; Evan `<suzukaze.haduki@gmail.com>` 2351; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 388 (external); Claude `<noreply@anthropic.com>` 152 (AI tool or bot); CuartPyaw `<mxxlox9@gmail.com>` 137 (external); Evan `<e-hu@unext.jp>` 127; SlimeNull `<slimenull@outlook.com>` 44 (external); Jia Sui `<jsfaint@gmail.com>` 39 (external); Adreno5 `<3855904186@qq.com>` 31 (external); Evan Hu `<suzukaze.haduki@gmail.com>` 26; cyj-hashtag `<1830323754@qq.com>` 26 (external); 時崎 ギャラクシー `<moebest@outlook.jp>` 23 (external); calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 12 (external) | `crates/input-runtime/src/lib.rs` 1530, `crates/engine/src/session/tests.rs` 18, `crates/engine/src/touch/tests.rs` 8, `fuzz/fuzz_targets/host_session.rs` 6, `crates/input-runtime/src/runtime.rs` 1, `crates/engine-bridge/src/lib.rs` 1 |
| `crates/input-runtime/src/tests/allocations.rs` | 52 | 2 | - | Evan `<suzukaze.haduki@gmail.com>` 30; Evan Hu `<e-hu@unext.jp>` 18; 小莫 `<suzukaze.haduki@gmail.com>` 4 | `crates/host-api/tests/lifecycle_alloc.rs` 18, `crates/input-runtime/src/tests/candidate_transform/allocation_tests.rs` 7, `crates/engine/src/ime/personal_rerank.rs` 4 |
| `crates/input-runtime/src/tests/candidate_scorer.rs` | 193 | 3 | - | 小莫 `<suzukaze.haduki@gmail.com>` 193 | `crates/engine/src/ordering.rs` 8 |
| `crates/input-runtime/src/tests/candidate_transform.rs` | 1043 | 15 | - | Evan Hu `<e-hu@unext.jp>` 730; 小莫 `<suzukaze.haduki@gmail.com>` 292; Evan `<suzukaze.haduki@gmail.com>` 14; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 7 (external) | `crates/input-runtime/src/tests/facts.rs` 40, `crates/input-runtime/src/tests.rs` 32, `crates/input-runtime/src/lib.rs` 15, `crates/host-api/src/lib.rs` 3 |
| `crates/input-runtime/src/tests/candidate_transform/allocation_tests.rs` | 106 | 4 | - | Evan `<suzukaze.haduki@gmail.com>` 105; Evan Hu `<e-hu@unext.jp>` 1 | `crates/input-runtime/src/tests/candidate_transform.rs` 1 |
| `crates/input-runtime/src/tests/caret_edit.rs` | 220 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 182; Evan Hu `<e-hu@unext.jp>` 30; Evan `<suzukaze.haduki@gmail.com>` 8 | `crates/input-runtime/src/tests.rs` 32, `crates/engine/src/session/tests.rs` 6, `crates/input-runtime/src/tests/plugin_commands.rs` 3 |
| `crates/input-runtime/src/tests/corrected_completion.rs` | 147 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 137; Evan Hu `<e-hu@unext.jp>` 8; Evan `<suzukaze.haduki@gmail.com>` 2 | `crates/input-runtime/src/tests.rs` 8, `crates/input-runtime/src/tests/multilingual.rs` 4, `crates/host-api/src/tests/deferred_candidate_identity.rs` 2, `crates/input-runtime/src/tests/facts.rs` 2, `crates/engine/src/nine_key.rs` 1 |
| `crates/input-runtime/src/tests/deferred_scorer.rs` | 361 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 345; Evan Hu `<e-hu@unext.jp>` 11; Evan `<suzukaze.haduki@gmail.com>` 5 | `crates/input-runtime/src/tests/sentence_pool.rs` 37, `crates/input-runtime/src/tests.rs` 15, `crates/input-runtime/src/tests/multilingual.rs` 2, `crates/host-api/src/tests.rs` 1, `crates/input-runtime/src/tests/facts.rs` 1 |
| `crates/input-runtime/src/tests/facts.rs` | 1220 | 9 | - | Evan Hu `<e-hu@unext.jp>` 1036; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 112 (external); 小莫 `<suzukaze.haduki@gmail.com>` 38; Evan `<suzukaze.haduki@gmail.com>` 25; Evan `<e-hu@unext.jp>` 8; Claude `<noreply@anthropic.com>` 1 (AI tool or bot) | `crates/input-runtime/src/tests.rs` 67, `crates/input-runtime/src/lib.rs` 20, `crates/engine-bridge/examples/query_dictionary.rs` 4, `crates/input-runtime/src/engine.rs` 2 |
| `crates/input-runtime/src/tests/grid_helpcode.rs` | 135 | 1 | - | calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 93 (external); 小莫 `<suzukaze.haduki@gmail.com>` 19; Evan Hu `<e-hu@unext.jp>` 18; Evan `<suzukaze.haduki@gmail.com>` 3; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external) | `crates/input-runtime/src/tests.rs` 16, `crates/input-runtime/src/lib.rs` 6, `crates/input-runtime/src/tests/candidate_scorer.rs` 4, `crates/input-runtime/src/tests/static_evidence.rs` 4, `crates/input-runtime/src/tests/sentence_pool.rs` 3, `crates/input-runtime/src/tests/multilingual.rs` 3, `crates/input-runtime/src/tests/online_slot_allocations.rs` 3, `crates/input-runtime/examples/typing_sim/main.rs` 2, `crates/engine-bridge/src/dictionary_stage/tests.rs` 1 |
| `crates/input-runtime/src/tests/model_contests.rs` | 212 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 188; Evan Hu `<e-hu@unext.jp>` 12; Evan `<suzukaze.haduki@gmail.com>` 11; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 1 (external) | `crates/input-runtime/src/tests.rs` 29, `crates/input-runtime/src/tests/settled_async.rs` 1, `crates/input-runtime/src/tests/plugin_commands.rs` 1 |
| `crates/input-runtime/src/tests/multilingual.rs` | 330 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 311; Evan Hu `<e-hu@unext.jp>` 14; Evan `<suzukaze.haduki@gmail.com>` 4; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 1 (external) | `crates/input-runtime/src/tests.rs` 21, `crates/host-api/src/tests.rs` 1, `crates/input-runtime/src/tests/facts.rs` 1, `crates/input-runtime/src/lib.rs` 1 |
| `crates/input-runtime/src/tests/online_gloss_retention.rs` | 111 | 1 | - | Evan `<suzukaze.haduki@gmail.com>` 111 | - |
| `crates/input-runtime/src/tests/online_slot_allocations.rs` | 373 | 4 | - | Evan `<suzukaze.haduki@gmail.com>` 348; 小莫 `<suzukaze.haduki@gmail.com>` 25 | `crates/input-runtime/src/tests/online_gloss_retention.rs` 9 |
| `crates/input-runtime/src/tests/online_slot_order_equivalence.rs` | 196 | 3 | - | Evan `<suzukaze.haduki@gmail.com>` 164; 小莫 `<suzukaze.haduki@gmail.com>` 30; Evan Hu `<e-hu@unext.jp>` 2 | `crates/input-runtime/src/runtime.rs` 4, `crates/input-runtime/src/tests/online_gloss_retention.rs` 2, `crates/input-runtime/src/tests/parallel_order_allocations.rs` 2, `crates/input-runtime/src/tests/online_slot_allocations.rs` 1 |
| `crates/input-runtime/src/tests/parallel_order_allocations.rs` | 137 | 2 | - | Evan `<suzukaze.haduki@gmail.com>` 124; 小莫 `<suzukaze.haduki@gmail.com>` 13 | `crates/input-runtime/src/tests/online_gloss_retention.rs` 3, `crates/input-runtime/src/tests/online_slot_allocations.rs` 1 |
| `crates/input-runtime/src/tests/plugin_commands.rs` | 469 | 6 | - | Evan Hu `<e-hu@unext.jp>` 431; Evan `<suzukaze.haduki@gmail.com>` 28; 小莫 `<suzukaze.haduki@gmail.com>` 10 | `crates/input-runtime/src/transform.rs` 10, `crates/input-runtime/src/tests.rs` 10, `crates/input-runtime/src/tests/candidate_transform.rs` 8, `crates/engine/src/session/tests.rs` 2, `crates/input-runtime/src/tests/facts.rs` 1 |
| `crates/input-runtime/src/tests/prediction_rerank.rs` | 350 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 339; Evan `<suzukaze.haduki@gmail.com>` 7; Evan Hu `<e-hu@unext.jp>` 4 | `crates/input-runtime/src/tests.rs` 9, `crates/input-runtime/src/tests/multilingual.rs` 2, `crates/engine/src/session/tests.rs` 1, `fuzz/fuzz_targets/host_session.rs` 1, `crates/input-runtime/src/tests/facts.rs` 1 |
| `crates/input-runtime/src/tests/quick_phrase_cursor.rs` | 170 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 160; Evan Hu `<e-hu@unext.jp>` 9; cyj-hashtag `<1830323754@qq.com>` 1 (external) | `crates/input-runtime/src/tests.rs` 7, `crates/input-runtime/src/lib.rs` 5, `crates/input-runtime/src/tests/multilingual.rs` 3, `crates/input-runtime/src/tests/model_contests.rs` 3 |
| `crates/input-runtime/src/tests/rerank_declined.rs` | 162 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 162 | `crates/input-runtime/src/tests/static_evidence.rs` 16 |
| `crates/input-runtime/src/tests/sentence_pool.rs` | 364 | 3 | - | 小莫 `<suzukaze.haduki@gmail.com>` 349; Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 6 | `crates/input-runtime/src/tests.rs` 13, `crates/input-runtime/src/tests/facts.rs` 2, `crates/input-runtime/src/tests/multilingual.rs` 2, `crates/host-api/src/tests.rs` 1 |
| `crates/input-runtime/src/tests/sentence_start.rs` | 109 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 94; Evan Hu `<e-hu@unext.jp>` 10; Evan `<suzukaze.haduki@gmail.com>` 5 | `crates/input-runtime/src/tests.rs` 13, `crates/engine/src/ordering.rs` 5, `crates/input-runtime/src/tests/sentence_pool.rs` 3, `crates/input-runtime/src/tests/multilingual.rs` 2, `crates/host-api/src/tests.rs` 1, `crates/input-runtime/src/tests/prediction_rerank.rs` 1, `crates/input-runtime/src/tests/facts.rs` 1, `crates/input-runtime/src/tests/plugin_commands.rs` 1 |
| `crates/input-runtime/src/tests/settled_async.rs` | 307 | 1 | - | Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 264 (external); 小莫 `<suzukaze.haduki@gmail.com>` 33; Evan `<suzukaze.haduki@gmail.com>` 9; Evan Hu `<e-hu@unext.jp>` 1 | `crates/input-runtime/src/tests/static_evidence.rs` 32, `crates/input-runtime/src/tests/online_slot_allocations.rs` 7, `crates/input-runtime/src/tests.rs` 4 |
| `crates/input-runtime/src/tests/static_evidence.rs` | 458 | 5 | - | 小莫 `<suzukaze.haduki@gmail.com>` 423; Evan Hu `<suzukaze.haduki@gmail.com>` 31; Evan `<suzukaze.haduki@gmail.com>` 3; Evan Hu `<e-hu@unext.jp>` 1 | `crates/input-runtime/src/tests.rs` 4 |
| `crates/input-runtime/src/tests/super_jianpin_slash.rs` | 189 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 172; Evan Hu `<e-hu@unext.jp>` 16; Evan `<suzukaze.haduki@gmail.com>` 1 | `crates/input-runtime/src/tests.rs` 15, `crates/input-runtime/src/tests/sentence_pool.rs` 4, `crates/host-api/src/lifecycle.rs` 2, `crates/engine/src/session/tests.rs` 1, `crates/engine/src/shuangpin/tests.rs` 1, `crates/input-runtime/src/tests/plugin_commands.rs` 1 |
| `crates/input-runtime/src/tests/translation_reply_allocations.rs` | 166 | 1 | - | Evan `<suzukaze.haduki@gmail.com>` 166 | `crates/input-runtime/src/tests/online_gloss_retention.rs` 35, `crates/input-runtime/src/tests/online_slot_allocations.rs` 5 |
| `crates/input-runtime/src/transform.rs` | 1102 | 22 | - | Evan Hu `<e-hu@unext.jp>` 443; 小莫 `<suzukaze.haduki@gmail.com>` 369; Evan `<suzukaze.haduki@gmail.com>` 287; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 3 (external) | `crates/host-api/src/tests.rs` 20, `crates/script-runtime/src/instance.rs` 9, `crates/input-runtime/src/lib.rs` 4, `crates/host-api/src/scripts.rs` 1 |
| `crates/input-runtime/src/types.rs` | 558 | 45 | - | Evan Hu `<e-hu@unext.jp>` 352; Evan `<suzukaze.haduki@gmail.com>` 118; 小莫 `<suzukaze.haduki@gmail.com>` 51; Evan `<e-hu@unext.jp>` 27; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 4 (external); Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 4 (external); xcv58 `<i@xcv58.com>` 2 (external) | `crates/input-runtime/src/lib.rs` 241, `crates/host-api/src/lib.rs` 5 |
| `crates/host-api/src/lib.rs` | 4329 | 464 | - | 小莫 `<suzukaze.haduki@gmail.com>` 2245; Evan Hu `<e-hu@unext.jp>` 1311; Evan `<suzukaze.haduki@gmail.com>` 587; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 119 (external); cyj-hashtag `<1830323754@qq.com>` 15 (external); calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 13 (external); Evan Hu `<suzukaze.haduki@gmail.com>` 12; Jia Sui `<jsfaint@gmail.com>` 12 (external); Evan `<e-hu@unext.jp>` 9; Adreno5 `<3855904186@qq.com>` 3 (external); yyy735934-prog `<yyy735934@gmail.com>` 2 (external); clearing `<yyy725934@gmail.com>` 1 (external) | `crates/input-runtime/src/types.rs` 3, `crates/host-api/src/ffi.rs` 3, `apps/desktop/src-tauri/src/lib.rs` 2, `crates/host-api/src/ffi/session.rs` 1 |
| `crates/host-api/src/lifecycle.rs` | 1254 | 23 | - | Evan Hu `<e-hu@unext.jp>` 1239; 小莫 `<suzukaze.haduki@gmail.com>` 7; Evan `<suzukaze.haduki@gmail.com>` 3; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 3 (external); calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 2 (external) | `crates/client-core/src/plugins.rs` 16, `crates/input-runtime/src/runtime.rs` 5, `crates/engine/src/session/input.rs` 3, `apps/desktop/src-tauri/src/lib.rs` 1 |
| `crates/host-api/src/lifecycle/tests.rs` | 878 | 9 | - | Evan Hu `<e-hu@unext.jp>` 872; 小莫 `<suzukaze.haduki@gmail.com>` 4; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external) | `crates/host-api/src/key_sound/effect.rs` 3 |
| `crates/host-api/src/ffi/lifecycle.rs` | 182 | 19 | - | Evan Hu `<e-hu@unext.jp>` 151; Evan `<suzukaze.haduki@gmail.com>` 18; 小莫 `<suzukaze.haduki@gmail.com>` 10; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external); Evan `<e-hu@unext.jp>` 1 | `crates/host-api/src/lib.rs` 34 |
| `crates/host-api/src/tests/lifecycle_traces.rs` | 1095 | 7 | - | Evan Hu `<e-hu@unext.jp>` 875; 小莫 `<suzukaze.haduki@gmail.com>` 200; Evan `<suzukaze.haduki@gmail.com>` 20 | `crates/host-api/src/tests.rs` 35, `crates/host-api/src/lib.rs` 15, `crates/host-api/src/lifecycle/tests.rs` 8, `crates/input-runtime/src/tests.rs` 5 |
| `crates/host-api/src/ffi/input.rs` | 1061 | 46 | - | Evan Hu `<e-hu@unext.jp>` 610; 小莫 `<suzukaze.haduki@gmail.com>` 191; Evan `<suzukaze.haduki@gmail.com>` 115; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 71 (external); SlimeNull `<slimenull@outlook.com>` 32 (external); Evan `<e-hu@unext.jp>` 26; calciTEA `<272649940+nuthatadf@users.noreply.github.com>` 13 (external); xcv58 `<i@xcv58.com>` 3 (external) | `crates/host-api/src/lib.rs` 354, `crates/mcp-server/src/preferences.rs` 5, `crates/client-core/src/host_surface.rs` 5 |
| `crates/host-api/src/ffi/session.rs` | 532 | 78 | - | Evan Hu `<e-hu@unext.jp>` 211; 小莫 `<suzukaze.haduki@gmail.com>` 207; Evan `<suzukaze.haduki@gmail.com>` 101; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 7 (external); cyj-hashtag `<1830323754@qq.com>` 2 (external); Evan `<e-hu@unext.jp>` 2; Adreno5 `<3855904186@qq.com>` 1 (external); Jia Sui `<jsfaint@gmail.com>` 1 (external) | `crates/host-api/src/lib.rs` 122 |
| `crates/host-api/src/ffi/settled.rs` | 328 | 3 | - | Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 269 (external); 小莫 `<suzukaze.haduki@gmail.com>` 48; Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 2 | `crates/host-api/src/ffi/translation.rs` 5, `crates/host-api/src/ffi/input.rs` 5, `crates/client-services/src/account/chat_stream.rs` 2, `crates/host-api/src/ffi/providers.rs` 1 |
| `crates/host-api/src/ffi.rs` | 1122 | 51 | - | 小莫 `<suzukaze.haduki@gmail.com>` 915; Evan `<suzukaze.haduki@gmail.com>` 141; Evan Hu `<e-hu@unext.jp>` 62; Evan Hu `<suzukaze.haduki@gmail.com>` 2; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external) | `crates/host-api/src/lib.rs` 17 |
| `crates/host-api/src/ffi/translation.rs` | 1198 | 57 | - | Evan `<suzukaze.haduki@gmail.com>` 529; Evan Hu `<e-hu@unext.jp>` 322; 小莫 `<suzukaze.haduki@gmail.com>` 252; yyy735934-prog `<yyy735934@gmail.com>` 54 (external); clearing `<yyy725934@gmail.com>` 37 (external); CuartPyaw `<mxxlox9@gmail.com>` 2 (external); Evan `<e-hu@unext.jp>` 2 | `crates/host-api/src/lib.rs` 531 |
| `crates/host-api/src/ffi/translation/gloss_limit_tests.rs` | 116 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 86; Evan `<suzukaze.haduki@gmail.com>` 23; Evan Hu `<e-hu@unext.jp>` 7 | `crates/host-api/src/lib.rs` 29, `crates/host-api/src/ffi/account.rs` 2 |
| `crates/host-api/src/ffi/providers.rs` | 1034 | 60 | - | Evan Hu `<e-hu@unext.jp>` 473; Evan `<suzukaze.haduki@gmail.com>` 299; 小莫 `<suzukaze.haduki@gmail.com>` 247; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 12 (external); clearing `<yyy725934@gmail.com>` 3 (external) | `crates/host-api/src/lib.rs` 431, `crates/input-runtime/src/types.rs` 3 |
| `crates/host-api/src/scripts.rs` | 256 | 14 | - | Evan Hu `<e-hu@unext.jp>` 248; 小莫 `<suzukaze.haduki@gmail.com>` 8 | `crates/client-core/src/plugins/tests.rs` 30, `crates/host-api/src/tests.rs` 20, `crates/client-core/src/plugins.rs` 8, `crates/host-api/src/lifecycle.rs` 7, `crates/script-runtime/src/lib.rs` 6 |
| `crates/host-api/src/scripts/process.rs` | 790 | 11 | - | Evan Hu `<e-hu@unext.jp>` 513; 小莫 `<suzukaze.haduki@gmail.com>` 230; Evan `<suzukaze.haduki@gmail.com>` 47 | `crates/engine/src/local/database.rs` 3, `crates/client-core/src/account.rs` 1 |
| `crates/host-api/src/scripts/set.rs` | 878 | 17 | - | Evan Hu `<e-hu@unext.jp>` 744; 小莫 `<suzukaze.haduki@gmail.com>` 134 | `crates/host-api/src/key_sound/player.rs` 2 |
| `crates/script-runtime/Cargo.toml` | 25 | 3 | - | Evan Hu `<e-hu@unext.jp>` 24; 小莫 `<suzukaze.haduki@gmail.com>` 1 | `crates/client-core/Cargo.toml` 5, `crates/dict-builder/Cargo.toml` 2 |
| `crates/script-runtime/src/abi.rs` | 794 | 14 | - | Evan Hu `<e-hu@unext.jp>` 697; 小莫 `<suzukaze.haduki@gmail.com>` 95; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external) | - |
| `crates/script-runtime/src/instance.rs` | 1901 | 12 | - | Evan Hu `<e-hu@unext.jp>` 1536; 小莫 `<suzukaze.haduki@gmail.com>` 365 | `crates/script-runtime/src/abi.rs` 2, `crates/engine/tests/golden.rs` 2 |
| `crates/script-runtime/src/lib.rs` | 42 | 8 | - | Evan Hu `<e-hu@unext.jp>` 37; 小莫 `<suzukaze.haduki@gmail.com>` 5 | - |
| `crates/script-runtime/src/limits.rs` | 152 | 8 | - | Evan Hu `<e-hu@unext.jp>` 116; 小莫 `<suzukaze.haduki@gmail.com>` 36 | - |
| `crates/script-runtime/src/module.rs` | 365 | 5 | - | Evan Hu `<e-hu@unext.jp>` 357; Evan `<suzukaze.haduki@gmail.com>` 6; 小莫 `<suzukaze.haduki@gmail.com>` 2 | - |
| `crates/script-runtime/src/tests.rs` | 3879 | 15 | - | Evan Hu `<e-hu@unext.jp>` 2989; 小莫 `<suzukaze.haduki@gmail.com>` 890 | `crates/engine/src/ime/personal_rerank.rs` 8, `crates/host-api/tests/lifecycle_alloc.rs` 2 |
| `crates/onnx-rerank/Cargo.toml` | 32 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 24; Evan Hu `<e-hu@unext.jp>` 8 | `crates/client-core/Cargo.toml` 5, `crates/input-runtime/Cargo.toml` 3, `crates/client-services/Cargo.toml` 2 |
| `crates/onnx-rerank/examples/calibrate.rs` | 25 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 23; Evan Hu `<e-hu@unext.jp>` 2 | `crates/input-runtime/examples/build_eval_set.rs` 2 |
| `crates/onnx-rerank/examples/footprint.rs` | 139 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 135; Evan Hu `<e-hu@unext.jp>` 4 | `crates/input-runtime/examples/rerank_latency.rs` 2, `crates/input-runtime/examples/build_eval_set.rs` 2 |
| `crates/onnx-rerank/src/lib.rs` | 76 | 3 | - | 小莫 `<suzukaze.haduki@gmail.com>` 76 | - |
| `crates/onnx-rerank/src/prefix.rs` | 218 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 218 | - |
| `crates/onnx-rerank/src/scorer.rs` | 357 | 5 | - | 小莫 `<suzukaze.haduki@gmail.com>` 357 | - |
| `crates/onnx-rerank/src/shared.rs` | 160 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 160 | `crates/host-api/src/ffi.rs` 42 |
| `crates/onnx-rerank/tests/fixtures/README.md` | 14 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 14 | - |
| `crates/onnx-rerank/tests/fixtures/chars.txt` | 1 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 1 | - |
| `crates/onnx-rerank/tests/fixtures/golden.jsonl` | 10 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 10 | - |
| `crates/onnx-rerank/tests/fixtures/lm_step.ort` | 119 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 119 | - |
| `crates/onnx-rerank/tests/fixtures/model.json` | 23 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 23 | - |
| `crates/onnx-rerank/tests/fixtures/pool.jsonl` | 10 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 10 | - |
| `crates/onnx-rerank/tests/fixtures/vocab.json` | 1 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 1 | - |
| `crates/onnx-rerank/tests/golden.rs` | 244 | 3 | - | 小莫 `<suzukaze.haduki@gmail.com>` 244 | `crates/mcp-server/tests/stdio.rs` 2 |
| `crates/client-core/src/punctuation.rs` | 820 | 11 | - | Evan Hu `<e-hu@unext.jp>` 610; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 139 (external); 小莫 `<suzukaze.haduki@gmail.com>` 71 | `crates/engine/src/punctuation.rs` 2 |
| `crates/client-core/src/translation.rs` | 980 | 70 | - | Evan Hu `<e-hu@unext.jp>` 562; Evan `<suzukaze.haduki@gmail.com>` 284; 小莫 `<suzukaze.haduki@gmail.com>` 133; Evan Hu `<suzukaze.haduki@gmail.com>` 1 | - |
| `crates/client-core/src/translation/aliyun.rs` | 384 | 4 | - | Evan Hu `<suzukaze.haduki@gmail.com>` 365; Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 5; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 3 (external); 小莫 `<suzukaze.haduki@gmail.com>` 2 | `crates/host-api/src/dictionary.rs` 5, `crates/host-api/src/dictionary_snapshot.rs` 3, `crates/client-providers/src/ai/jev.rs` 3, `crates/host-api/src/lib.rs` 3, `crates/client-core/src/preferences.rs` 2, `crates/client-core/src/cloud/candidates/provider.rs` 2, `crates/client-core/src/plugins/mentions.rs` 1 |
| `crates/client-core/src/translation/display.rs` | 168 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 168 | `crates/host-api/src/lib.rs` 3 |
| `crates/client-base/src/chinese_conversion.rs` | 730 | 11 | `crates/client-core/src/chinese_conversion.rs` | Evan `<suzukaze.haduki@gmail.com>` 403; BeeeeeMo `<hi@beeeeemo.dev>` 205 (external); 小莫 `<suzukaze.haduki@gmail.com>` 122 | `crates/client-core/src/chinese_conversion.rs` 608 |
| `crates/client-base/build.rs` | 56 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 56 | - |
| `crates/client-base/src/text.rs` | 170 | 28 | `crates/client-core/src/text.rs` | Evan `<suzukaze.haduki@gmail.com>` 148; 小莫 `<suzukaze.haduki@gmail.com>` 15; Evan Hu `<e-hu@unext.jp>` 4; Evan `<e-hu@unext.jp>` 3 | `crates/client-core/src/text.rs` 142, `crates/client-core/src/account/validate.rs` 3, `crates/client-core/src/account.rs` 3, `crates/client-core/src/skin_catalog.rs` 3, `crates/client-providers/src/voice/provider_settings.rs` 2, `apps/desktop/src-tauri/src/lib.rs` 2, `crates/host-api/src/dictionary.rs` 2 |

第 9 节补查的文件：

| File | Lines | Commits (`--follow`) | Earlier paths in its history | Authors by surviving lines | Lines blamed to other files at copy time |
|---|---|---|---|---|---|
| `crates/client-core/src/cloud.rs` | 33 | 14 | - | 小莫 `<suzukaze.haduki@gmail.com>` 21; Evan `<suzukaze.haduki@gmail.com>` 10; Evan Hu `<e-hu@unext.jp>` 2 | - |
| `crates/client-core/src/cloud/clipboard_e2e.rs` | 1240 | 7 | - | Evan Hu `<e-hu@unext.jp>` 1098; 小莫 `<suzukaze.haduki@gmail.com>` 138; Evan `<suzukaze.haduki@gmail.com>` 4 | `crates/client-core/src/preferences.rs` 7, `crates/host-api/src/dictionary_snapshot.rs` 3 |
| `crates/client-core/src/cloud/clipboard_e2e_tests.rs` | 1250 | 3 | - | Evan Hu `<e-hu@unext.jp>` 1070; 小莫 `<suzukaze.haduki@gmail.com>` 145; Evan `<suzukaze.haduki@gmail.com>` 35 | - |
| `crates/client-services/src/account/clipboard.rs` | 319 | 6 | `crates/client-core/src/account/clipboard.rs` | Evan Hu `<e-hu@unext.jp>` 226; 小莫 `<suzukaze.haduki@gmail.com>` 87; Evan `<suzukaze.haduki@gmail.com>` 6 | `crates/client-core/src/account/clipboard.rs` 237, `crates/client-core/src/account/session.rs` 5, `crates/client-core/src/account.rs` 1 |
| `crates/client-services/src/account/clipboard_tests.rs` | 539 | 4 | `crates/client-core/src/account/clipboard_tests.rs` | Evan Hu `<e-hu@unext.jp>` 407; 小莫 `<suzukaze.haduki@gmail.com>` 88; Evan `<suzukaze.haduki@gmail.com>` 44 | `crates/client-core/src/account/clipboard_tests.rs` 368, `crates/client-core/src/cloud/clipboard_e2e_tests.rs` 36, `crates/client-core/src/community_skin.rs` 22, `crates/client-core/src/account.rs` 15, `crates/client-core/src/skin/candidate_community/tests.rs` 7, `apps/desktop/src-tauri/src/ios_account.rs` 1, `apps/desktop/src-tauri/src/platform/ios/ios_account.rs` 1, `crates/client-core/src/skin/ai.rs` 1 |
| `crates/client-services/src/clipboard_relay.rs` | 694 | 11 | `crates/client-core/src/clipboard_relay.rs` | 小莫 `<suzukaze.haduki@gmail.com>` 657; Evan Hu `<e-hu@unext.jp>` 27; Evan `<suzukaze.haduki@gmail.com>` 7; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 2 (external); 小莫 `<e-hu@unext.jp>` 1 | `crates/client-core/src/clipboard_relay.rs` 430, `crates/client-core/src/account/client.rs` 14, `crates/client-core/src/account.rs` 5, `crates/client-core/src/cloud/snapshot_queue.rs` 4, `crates/host-api/src/dictionary_snapshot.rs` 3, `crates/host-api/src/tests/script_plugins.rs` 3, `crates/client-core/src/account/clipboard.rs` 3, `crates/client-core/src/account/file_storage.rs` 1, `crates/host-api/src/lib.rs` 1 |
| `crates/client-services/src/clipboard_relay_tests.rs` | 357 | 4 | `crates/client-core/src/clipboard_relay_tests.rs` | 小莫 `<suzukaze.haduki@gmail.com>` 263; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 80 (external); Evan Hu `<e-hu@unext.jp>` 9; Evan `<suzukaze.haduki@gmail.com>` 5 | `crates/client-core/src/clipboard_relay_tests.rs` 263, `crates/client-core/src/account/file_storage.rs` 12, `crates/client-core/src/account/tests.rs` 2 |
| `crates/client-services/src/account/translate.rs` | 290 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 285; Evan `<suzukaze.haduki@gmail.com>` 3; Evan Hu `<e-hu@unext.jp>` 2 | `crates/host-api/src/lib.rs` 3, `crates/client-core/src/voice.rs` 2 |
| `crates/client-services/src/account/chat_stream.rs` | 441 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 434; Evan `<suzukaze.haduki@gmail.com>` 4; Evan Hu `<e-hu@unext.jp>` 3 | `crates/client-core/src/ai_skin.rs` 4, `crates/client-services/src/diagnostics/upload.rs` 3, `crates/client-core/src/account/client.rs` 3, `crates/client-services/src/skin/ai.rs` 2 |
| `crates/client-services/src/account/chat_stream/tests.rs` | 449 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 442; Evan `<suzukaze.haduki@gmail.com>` 6; Evan Hu `<e-hu@unext.jp>` 1 | `crates/client-core/src/community_skin.rs` 3, `crates/input-runtime/src/providers.rs` 3, `crates/client-services/src/account/transport_tests.rs` 3, `apps/desktop/src-tauri/src/platform/mobile/mobile_ai_skin_requests.rs` 2, `crates/client-services/src/skin/ai.rs` 2, `crates/client-core/src/skin/community.rs` 1 |
| `crates/host-api/src/ffi/chat_stream.rs` | 179 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 172; Evan `<suzukaze.haduki@gmail.com>` 5; Evan Hu `<e-hu@unext.jp>` 2 | `crates/host-api/src/ffi/ai_skin.rs` 28, `crates/host-api/src/ffi/cloud_sync.rs` 8, `crates/host-api/src/ffi/community.rs` 8, `crates/host-api/src/ffi/account.rs` 7, `apps/desktop/src-tauri/src/ios_account.rs` 2 |
| `crates/host-api/src/ffi/chat_stream/tests.rs` | 153 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 143; Evan `<suzukaze.haduki@gmail.com>` 10 | `crates/host-api/src/ffi/ai_skin.rs` 32, `crates/host-api/src/ffi/account.rs` 10 |
| `crates/client-core/src/cloud/candidates.rs` | 215 | 17 | `crates/client-core/src/cloud.rs` | Evan `<e-hu@unext.jp>` 99; Evan Hu `<e-hu@unext.jp>` 74; Evan `<suzukaze.haduki@gmail.com>` 38; 小莫 `<suzukaze.haduki@gmail.com>` 4 | `crates/client-core/src/cloud.rs` 163 |
| `crates/client-core/src/cloud/candidates/provider.rs` | 730 | 2 | - | 小莫 `<suzukaze.haduki@gmail.com>` 718; Evan `<suzukaze.haduki@gmail.com>` 6; Evan Hu `<e-hu@unext.jp>` 4; Evan `<e-hu@unext.jp>` 2 | `crates/client-core/src/translation.rs` 5, `apps/desktop/src-tauri/src/android_account.rs` 3, `crates/tauri-mobile-platform/src/lib.rs` 2, `crates/input-runtime/src/lib.rs` 2, `crates/host-api/src/lib.rs` 1 |
| `crates/client-providers/src/ai.rs` | 1472 | 33 | `crates/client-core/src/ai.rs` | 小莫 `<suzukaze.haduki@gmail.com>` 636; Evan Hu `<e-hu@unext.jp>` 528; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 192 (external); Evan `<suzukaze.haduki@gmail.com>` 116 | `crates/client-core/src/ai.rs` 739, `crates/client-core/src/preferences/tests.rs` 26, `crates/mcp-server/src/preferences.rs` 6, `crates/client-core/src/voice.rs` 3, `crates/input-runtime/src/lib.rs` 1 |
| `crates/client-providers/src/credential/translation.rs` | 492 | 18 | `crates/client-core/src/credential/translation.rs`, `crates/client-core/src/credential_translation.rs` | Evan `<suzukaze.haduki@gmail.com>` 332; Evan Hu `<e-hu@unext.jp>` 111; Evan Hu `<suzukaze.haduki@gmail.com>` 42; Galaxy Roaming `<45086632+apple-ouyang@users.noreply.github.com>` 6 (external); 小莫 `<e-hu@unext.jp>` 1 | `crates/client-core/src/credential_translation.rs` 251, `crates/client-core/src/credential/translation.rs` 174, `crates/host-api/src/niutrans_translation.rs` 3, `crates/client-core/src/credential_test.rs` 2, `crates/host-api/src/tencent_translation.rs` 1 |
| `crates/client-providers/src/credential/doubao_auth.rs` | 83 | 7 | `crates/client-core/src/credential/doubao_auth.rs`, `crates/client-core/src/doubao_auth.rs` | Evan `<suzukaze.haduki@gmail.com>` 73; 小莫 `<suzukaze.haduki@gmail.com>` 10 | `crates/client-core/src/doubao_auth.rs` 62, `crates/client-core/src/credential/doubao_auth.rs` 18, `crates/client-core/src/credential_doubao.rs` 3 |
| `crates/client-providers/src/voice/doubao_frame.rs` | 221 | 18 | `crates/client-core/src/doubao_frame.rs`, `crates/client-core/src/voice/doubao_frame.rs` | Evan `<suzukaze.haduki@gmail.com>` 203; Evan Hu `<e-hu@unext.jp>` 11; 小莫 `<suzukaze.haduki@gmail.com>` 7 | `crates/client-core/src/doubao_frame.rs` 200, `crates/client-core/src/voice/doubao_frame.rs` 21 |
| `crates/host-api/src/doubao_auth.rs` | 92 | 4 | - | Evan `<suzukaze.haduki@gmail.com>` 87; Evan Hu `<e-hu@unext.jp>` 4; 小莫 `<suzukaze.haduki@gmail.com>` 1 | `crates/host-api/src/lib.rs` 6, `crates/host-api/src/tencent_translation.rs` 1 |
| `crates/host-api/src/tencent_translation.rs` | 208 | 14 | - | Evan Hu `<e-hu@unext.jp>` 191; Evan `<suzukaze.haduki@gmail.com>` 16; 小莫 `<suzukaze.haduki@gmail.com>` 1 | `crates/host-api/src/lib.rs` 5, `crates/host-api/src/dictionary_snapshot.rs` 2 |
| `crates/host-api/src/niutrans_translation.rs` | 170 | 18 | - | Evan Hu `<e-hu@unext.jp>` 116; Evan `<suzukaze.haduki@gmail.com>` 49; 小莫 `<suzukaze.haduki@gmail.com>` 5 | `crates/host-api/src/tencent_translation.rs` 13, `crates/host-api/src/lib.rs` 6 |
| `crates/host-api/src/learned_translation.rs` | 421 | 21 | - | Evan Hu `<e-hu@unext.jp>` 291; Evan `<suzukaze.haduki@gmail.com>` 125; 小莫 `<suzukaze.haduki@gmail.com>` 5 | `crates/host-api/src/lib.rs` 3, `crates/host-api/src/dictionary_snapshot.rs` 2, `crates/host-api/src/tencent_translation.rs` 2 |
| `crates/host-api/src/read_only_state.rs` | 155 | 1 | - | 小莫 `<suzukaze.haduki@gmail.com>` 150; Evan Hu `<e-hu@unext.jp>` 5 | `crates/host-api/src/lib.rs` 8, `crates/host-api/src/lifecycle.rs` 3, `crates/host-api/src/dictionary_updates.rs` 1, `crates/host-api/tests/dictionary_bundled_entries.rs` 1 |
| `crates/host-api/src/chinese_english_spacing.rs` | 246 | 4 | - | Evan `<suzukaze.haduki@gmail.com>` 165; 小莫 `<suzukaze.haduki@gmail.com>` 81 | - |

## 附录 A：任务书命令的原始输出

在上游克隆里对基线运行，没有 `--follow`，所以改过名的文件只显示改名之后的提交（比较 `crates/client-base/src/chinese_conversion.rs` 与第 7 节）。

```text
$ git shortlog -sne 82af29c472 -- crates/input-runtime
   190	Evan Hu <e-hu@unext.jp>
   163	小莫 <suzukaze.haduki@gmail.com>
   158	Evan <suzukaze.haduki@gmail.com>
    15	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
    11	Evan <e-hu@unext.jp>
     5	Evan Hu <suzukaze.haduki@gmail.com>
     5	Jia Sui <jsfaint@gmail.com>
     4	CuartPyaw <mxxlox9@gmail.com>
     2	CuartPyaw <142556778+CuartPyaw@users.noreply.github.com>
     1	Adreno5 <3855904186@qq.com>
     1	Claude <noreply@anthropic.com>
     1	SlimeNull <slimenull@outlook.com>
     1	calciTEA <272649940+nuthatadf@users.noreply.github.com>
     1	cyj-hashtag <1830323754@qq.com>
     1	xcv58 <i@xcv58.com>
     1	時崎 ギャラクシー <moebest@outlook.jp>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/lib.rs
   198	Evan Hu <e-hu@unext.jp>
   147	Evan <suzukaze.haduki@gmail.com>
   104	小莫 <suzukaze.haduki@gmail.com>
    13	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     4	Evan Hu <suzukaze.haduki@gmail.com>
     3	Evan <e-hu@unext.jp>
     3	Jia Sui <jsfaint@gmail.com>
     2	calciTEA <272649940+nuthatadf@users.noreply.github.com>
     2	yyy735934-prog <yyy735934@gmail.com>
     1	Adreno5 <3855904186@qq.com>
     1	clearing <yyy725934@gmail.com>
     1	cyj-hashtag <1830323754@qq.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/lifecycle.rs crates/host-api/src/lifecycle crates/host-api/src/ffi/lifecycle.rs
    29	Evan Hu <e-hu@unext.jp>
     8	小莫 <suzukaze.haduki@gmail.com>
     3	Evan <suzukaze.haduki@gmail.com>
     2	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     1	calciTEA <272649940+nuthatadf@users.noreply.github.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi/input.rs
    21	Evan Hu <e-hu@unext.jp>
    11	小莫 <suzukaze.haduki@gmail.com>
    10	Evan <suzukaze.haduki@gmail.com>
     2	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     1	SlimeNull <slimenull@outlook.com>
     1	calciTEA <272649940+nuthatadf@users.noreply.github.com>
     1	xcv58 <i@xcv58.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi/session.rs
    32	Evan Hu <e-hu@unext.jp>
    28	小莫 <suzukaze.haduki@gmail.com>
    13	Evan <suzukaze.haduki@gmail.com>
     6	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     1	Adreno5 <3855904186@qq.com>
     1	Jia Sui <jsfaint@gmail.com>
     1	cyj-hashtag <1830323754@qq.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi/settled.rs
     2	小莫 <suzukaze.haduki@gmail.com>
     1	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi.rs
    22	小莫 <suzukaze.haduki@gmail.com>
    15	Evan <suzukaze.haduki@gmail.com>
     9	Evan Hu <e-hu@unext.jp>
     1	Evan Hu <suzukaze.haduki@gmail.com>
     1	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi/translation.rs crates/host-api/src/ffi/translation
    29	Evan <suzukaze.haduki@gmail.com>
    16	小莫 <suzukaze.haduki@gmail.com>
     8	Evan Hu <e-hu@unext.jp>
     2	CuartPyaw <mxxlox9@gmail.com>
     2	yyy735934-prog <yyy735934@gmail.com>
     1	clearing <yyy725934@gmail.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/ffi/providers.rs
    26	Evan <suzukaze.haduki@gmail.com>
    21	Evan Hu <e-hu@unext.jp>
    17	小莫 <suzukaze.haduki@gmail.com>
     1	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     1	clearing <yyy725934@gmail.com>

$ git shortlog -sne 82af29c472 -- crates/host-api/src/scripts.rs crates/host-api/src/scripts
    17	Evan Hu <e-hu@unext.jp>
     6	小莫 <suzukaze.haduki@gmail.com>
     1	Evan <suzukaze.haduki@gmail.com>

$ git shortlog -sne 82af29c472 -- crates/script-runtime
    24	Evan Hu <e-hu@unext.jp>
     7	小莫 <suzukaze.haduki@gmail.com>
     1	Evan <suzukaze.haduki@gmail.com>
     1	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>

$ git shortlog -sne 82af29c472 -- crates/onnx-rerank
     6	小莫 <suzukaze.haduki@gmail.com>

$ git shortlog -sne 82af29c472 -- crates/client-core/src/punctuation.rs
     7	Evan Hu <e-hu@unext.jp>
     2	Galaxy Roaming <45086632+apple-ouyang@users.noreply.github.com>
     2	小莫 <suzukaze.haduki@gmail.com>

$ git shortlog -sne 82af29c472 -- crates/client-core/src/translation.rs crates/client-core/src/translation
    34	Evan <suzukaze.haduki@gmail.com>
    31	Evan Hu <e-hu@unext.jp>
     9	小莫 <suzukaze.haduki@gmail.com>
     4	Evan Hu <suzukaze.haduki@gmail.com>
     1	ODONATA <136961193+PLOKMCHINA@users.noreply.github.com>

$ git shortlog -sne 82af29c472 -- crates/client-base/src/chinese_conversion.rs
     3	小莫 <suzukaze.haduki@gmail.com>
```
