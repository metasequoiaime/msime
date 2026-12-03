# AGENTS.md

给在本仓库工作的编码代理的操作约定。**架构边界、验证流程和各平台的验证覆盖面在 [ARCHITECTURE.md](docs/ARCHITECTURE.md)，贡献流程在 [CONTRIBUTING.md](.github/CONTRIBUTING.md)——先读那两份，这里只写它们没有覆盖的操作细节。**

## 改动范围

- 只暂存明确列出的路径，不用 `git add -A`。
- **一个 issue 一个 PR。** 处理 GitHub issue 时，每个 issue 单独一条分支、一个 PR，正文写 `Fixes #N`；只有 issue 要求的行为或平台还有一部分没实现时才写 `Refs #N`，并在正文列出还差什么。没在真机、报告者环境或真实编辑器里验收过不算没做完：缺的验收写进 PR 的验证段，需要报告者复验就在合并后到 issue 里请对方确认，照样写 `Fixes`。不要把几个 issue 合进同一个 PR，即使它们是同一次一起处理的。做某件事时顺带发现、没有对应 issue 的小问题，并进那件事的 PR，不必另开。#7045 把 7 个互不相关的 issue（AI 候选占位、Linux 设置窗口闪烁、DeepL、五笔查码、Android 图片发送、Caps Lock 切换、候选栏跟随光标）塞进一个横跨六个平台的 PR，审查、合并和回滚都没法按 issue 分开，几项还没补完的验证也跟着其余的一起进了 develop。见 `.agents/notes/implemented/process/2026-10-11-one-issue-one-pr.md`。
- **Issue 调查评论要合并发布。** 先在本地代码、测试、上游资料和决策笔记中累积证据；同一轮调查只给 issue 发一条总结性评论，写清结论、证据和下一步。已有自己的评论时优先编辑或合并已有评论，不连续追加每条命令、每个搜索结果或中间进度；需要报告者补充时一次列全必要字段，没有新证据不重复催促。机器人转述且没有真人补充的 issue 可按授权关闭，有真人报告或材料的 issue 必须保留并对应处理。
- 不复制相邻仓库的未提交内容；上游来源以远端实际默认分支和固定提交为准。
- **「把功能对齐某个平台」不等于「把默认值改成那个平台的出厂值」。** 对齐的验收标准是**能力可达**：字段存在、有宿主读、设置页有控件、行为能按用户选择生效。出厂默认值属于产品决策，会改变现有用户的手感，必须单独授权。做对齐任务时若发现默认值与参考平台不同，**只记录不改**，把差异表写进决策笔记（参考平台出厂值、本仓现值、为什么这次不动）。2026-10-22 一次「补齐 Windows 对齐」的 PR 顺手把 `helpcode.enabled`、`emoji`、`kaomoji`、`navigation.left_right` 等 7 个默认值翻成 Windows 出厂值，被维护者当场指出越界：这些翻转会静默改变所有 macOS 老用户的输入手感，且没有单独评审。这条不限于对齐任务：任何改变已有设置出厂值、或改变缺字段时怎么读的 PR，正文都要链接维护者的授权（issue 或评论）；推翻不到一周前刚定下的默认值，还要链接原决策笔记并写明是谁要求翻转。2026-10-31 的 #10386 把 `touch_quanpin_shift` 改成缺字段按开启，推翻了 10-26 笔记里刚定的「默认关」，没有关联 issue 也没写授权，老用户文档里本来就没有这个字段，手感被直接改掉。
- 日志、测试和提交中不得包含真实输入、凭据或私人资料，测试数据使用合成值。
- CI 会在 Pull Request 上运行，提交前仍先跑本地 quick 门禁。发布 workflow 由推送版本 tag 或在 `main` 上手动触发并选择发版触发（见「发版」），不要在任务没有明确要求发布时推 tag 或手动触发它们。
- **main 红着时先修红。** 最近一次合进 main 后的推送 CI（Core CI、Native Platform CI、iOS CI、macOS CI、macOS package）或 nightly 失败时，先修它；修好之前不合并功能 PR，除非这次失败已经在对应的 `ci-red` issue 里写明原因、确认与要合的 PR 无关。开 PR 前先看 `gh run list --branch main --limit 10` 和 `gh issue list --label ci-red`，有红的就在 PR 正文写明红在哪、与本 PR 有没有关系。2026-10-25 到 10-27 的 nightly 连红三天没人发现，Android 瘦包超出体积上限和只在 Fedora 上失败的 Linux ctest 都混在常态的红里进了 develop。见 `.agents/notes/implemented/process/2026-10-28-ci-red-tracking.md`。
- **连着合几个 PR 时，每合一个，下一个先跟上新的 main、等必过检查在新的基础上转绿再合。** PR 上的检查跑的是「PR 分支 + 当时的 main」，前一个 PR 合进去之后，下一个 PR 的绿灯就过期了：一个删了符号，另一个还在用，两边各自全绿，合在一起编不过。后合的 PR 和刚合进去的改了同一个平台或共享代码（`crates/`、`shared/`、`packages/`）时，先 `gh pr update-branch <n>`，再 `gh pr checks <n> --required --watch`，绿了再合；互不相干的平台可以直接合。2026-10-30 先合了删掉 `voiceShortcutKey` 的 #10322，五分钟后合了检查跑在旧 develop 上、测试还引用它的 #10318，develop 的 iOS 测试编不过，靠 #10332 补上。见 `.agents/notes/implemented/process/2026-10-30-push-and-merge-sequencing.md`。
- **改了文件读写、目录遍历、权限或安卓资源（drawable、主题、布局），合并前在安卓模拟器上跑过再说「验证过」。** macOS 上的单测和 CI 的编译、lint 都碰不到 Android 的限制：应用对 `/data` 只有搜索权限、SELinux 禁止应用建硬链接、Android 9 的 `GradientDrawable` 读不到带主题属性的径向渐变半径。0.3.0 带着这三个问题发出去（词库准备失败、匿名账号写不进、Android 9 一打开就崩溃），编译、lint 和 JVM 测试全绿。本机做法：`bash platforms/android/tests/device/start-emulator.sh 28`（35 同理），`MSIME_ANDROID_TEST_SERIAL=emulator-5566 bash platforms/android/tests/device/build-core-test.sh` 编出 client-base、client-core、client-providers 和 client-services 的单测，经 cargo runner `run-core-test.sh` 在设备上整套运行，再跑 msime-engine 里词库维护租约的单测，再用 `smoke.sh emulator-5566 --core` 装包验收（API 35 不带 `--core`）。CI 的 `android-device.yml` 在合进 main 后和发版前跑同样的两步；PR 上只有改了键盘或设置界面时才在 API 35 上跑一遍（`android-device-pr`，见 `.agents/notes/implemented/process/2026-10-28-android-device-on-ui-prs.md`），API 28 和其他改动仍要靠本机跑过。
- **PR 里的截图和效果图一律上传到 sugi.moe，嵌进 PR 正文。** 涉及界面的改动都要有对比图：改了界面、图标、配色、字体、布局或任何看得见的东西的 PR，正文的「截图」一节必须附改前和改后的图，按真实尺寸、真实底色截或画，系统会再裁剪的图标要按裁剪后的样子给；不改视觉的 PR 在这一节写「无」。上传用 `sugi up <图片>`（`curl -fsSL https://sugi.moe/install.sh | bash` 安装；维护者本机也可以用 sugi 仓库的 `bin/sugi-upload`，不限速）或 `curl -F file=@<图片> https://sugi.moe/api/upload`，也可以在 https://sugi.moe 网页上拖拽，返回的 `https://files.sugi.moe/<id>.<扩展名>` 是文件本身的直链；匿名上传每个 IP 每 10 秒最多 5 次，返回 429 就等 10 秒再传，用 `![说明](链接)` 嵌入；贴进正文之前把链接下载回来，确认是图片且与本地文件逐字节一致。sugi.moe 是项目自建的匿名图床，暂时不可用时退回 files.catbox.moe 的直链；tmpfiles.org、file.io 这类靠广告变现的匿名文件站一律不用，它们的落地页有伪装成下载按钮的恶意广告。上传是公开、永久的，自己删不掉，图里不能出现真实输入、账号、个人资料、本机路径或凭据。本机的截图照常留着，上传是另外一份。见 `.agents/notes/implemented/process/2026-11-02-pr-images-on-sugi.md`。
- **不要把 Tauri 生成的工程当成某个平台的产品去启动、调试或验收。** 每个平台的产品本体都是 `platforms/<os>` 下的原生宿主，Tauri/React 只是公共组件，而且不是每个宿主都承载它：共享 React 设置页只在 macOS、Linux（Tauri 设置应用）和 HarmonyOS（ArkWeb 加载的 rawfile，不经过 Tauri）上作为设置界面出现，Windows 的原生宿主只拉起 Tauri 的共享面板，iOS App 与 Android 发布 APK 两者都不含（见 docs/ARCHITECTURE.md 的「设置界面按平台归属」）。装机、启动和设备验收一律针对原生宿主；`apps/desktop` 的目录名和 Tauri 生成工程里自带的 bundle id 都不构成例外。
- **界面正在全部迁到原生，`packages/ui` 只修缺陷，不加新设置。** 新的设置功能先把校验、默认值和业务规则写进共享 Rust（`client-core` / `client-services` / `client-providers`，经 `host-api` 提供），再在已有原生设置的平台上做界面；不要往 Tauri/React 里加新页面、新面板或新入口，也不要新增任何 WebView 宿主。迁移顺序是 Windows → macOS → HarmonyOS → Linux，见 `.agents/notes/proposed/architecture/2026-11-03-all-native-ui.md`。

## 合并

main 的保护规则允许管理员绕过必过检查，自动合并流程又以管理员身份运行，所以下面这几条没有任何机器替你拦，只能靠合并的一方自己守住。

- **必过检查和 `android-device-pr` 跑到终态成功之后才合并，不用管理员身份绕过保护规则先合。** 检查还在跑、`gh pr merge --admin` 和「先合了再看」都算绕过。PR 正文写「由 PR 上的设备 job 补跑」，那个 job 变绿之前不算验证过。2026-10-31 合并的 68 个 PR 里，9 个合并时必过检查还没出结果（#10386、#10394、#10401、#10419 的 iOS Simulator 事后失败），33 个合并时设备 job 没跑完、其中 20 个事后失败；#10394 新加的设备断言在任何设备上都过不了（ci-red #10442），后面排了 #10410、#10415、#10422、#10430、#10434 一串修复，develop 当天大半时间是红的。
- **PR 正文自己写下的合并条件有约束力。** 正文写了「保持 draft 直到报告者确认」这类条件，或验证段列着「未完成」「未运行」的本地门禁，在条件兑现、或正文改写说明为什么不再需要之前不合并；不要把 draft 转成 ready 后立刻合。只是推测、没有复现的根因不进 main。#10521 正文写着根因只是猜测、「keep as draft until the reporter confirms」，被转成 ready 17 秒后合并，猜的根因是错的，#10548 在虚拟机里复现后重修；#10417 验证段写着「剩余仓库检查……未完成」「未能运行 Vitest」就合了，隐藏设置组时把一个缺字段读作开启的开关一起藏了起来，鸿蒙手机上用户再也关不掉（#10427）。
- **不要为了让新改动通过去改已有回归测试的前置条件。** 关开关、换默认值、换输入去绕开一条变红的旧回归测试，就是把它守着的那个 bug 放回来。确实要改，在正文单独说明旧前置条件为什么不再成立，并保留一条按出厂默认设置跑的用例。#10419 为了让 #8619 的回归测试通过，在测试里关掉了顶字，默认设置下 `guiyi`、`xiang` 又打不出来了，靠 #10425 修回。
- **准备合并或开了 auto-merge 之后不再往分支上推；合并前核对 `gh pr view <n> --json headRefOid` 就是本地 `git rev-parse HEAD`。** 合并之后才推上去的提交不会进 main，也不会有任何报错。#10206 合并后推上去的 `3ce6a537b7`、#9106 合并后推上去的两个 iOS 提交都这样静默丢了，几周后才由 #10320、#10322 找回。
- **验证段写「交给 CI」之前，先确认 CI 真的执行那条测试。** `scripts/run-checks.sh` 的 `special_checks` 里由 `scripts/verify-local.sh` 负责的检查（`windows-native-run`、`windows-32bit-compile`、`harmony-settings-bundle`）只在本地门禁里跑，CI 不跑；Windows GNU 交叉编译作业只编译 `platforms/windows/tests/` 不运行。改了这些测试覆盖的行为，就在本机跑 `python3 scripts/test-windows-native-run.py` 这类入口，跑不了就写明「未验证」，不要写「交给 CI」。#10480 把五笔顶字改成立即上屏，改了 `wubi_commit_owner.cpp`，漏了断言同一件事的 `wubi_auto_commit.cpp`，验证段写「Windows 双会话测试……交给 CI」；CI 全绿合并，此后 develop 上每个人的本地门禁都红在这一条，直到 11-02 审计才被修掉。

## 代码健康

- **新的断言写成行为测试，不再往 `platforms/harmony/tests/run.sh` 和 `platforms/android/check-host.sh` 里加源码 grep。** 2026-10-26 到 11-02 一周，前者从 63 行涨到 951 行（385 条 `grep -q`，另有几十处用 `sed` 抠出函数体再 grep），后者从 1320 行涨到 2146 行。这类守卫钉的是源码的逐字文本，例如 `setTouchPoints\(imeTouchPoints\.pending, ...`：改名、换行、格式化就红，行为真坏了只要字符串还在照样绿，实际作用是阻止重构。新断言写进 JVM 冒烟、设备上的 `*DeviceSmoke` 或 `platforms/harmony/tests/*.test.ts`；改到某条旧守卫对应的代码时，顺手把那条换成行为测试或删掉。
- **不再往巨型文件里加功能，新功能放进同目录的新文件。** 2026-11-02 时 `platforms/windows/settings/main.cpp` 约 2.8 万行，`KeyboardView.ets`、`MSIMEInputService.java`、`KeyboardViewController.swift` 各一万多行，`crates/engine/src/nine_key.rs` 近一万行，一周内各自又涨了一千到两千多行。改动落在这些文件里时，只放把新代码接进去的那几行，主体写成新文件（Windows 设置页照现有的 `*PageModel.h` 一页一个）；不要借机整体拆分，那是另一个需要单独授权的重构。
- **运行时从本仓库分支拉取的文件不能当信任根。** main 是自动合并的，任何从 `raw.githubusercontent.com/.../main/...`（已发出的旧版本读的是 `.../develop/...`）读的目录、配置或清单，内容都等于「最近一次合并的任意改动」。客户端必须在编译期把它能影响的东西钉死（来源主机和仓库、文件名、可接受的摘要），不能只校验格式。语法模型目录曾经只要求下载地址以 `https://` 开头、摘要也出自同一份目录，一次合并就能让所有客户端从任意主机下载 2 GiB 文件交给引擎加载；现在下载地址只接受编译期固定的上游 Release，见 `.agents/notes/implemented/feature/2026-10-26-grammar-model-local-snapshot.md`。

见 `.agents/notes/implemented/process/2026-11-02-merge-and-code-health-lessons.md`。

## 界面

- **避免冗余的文字说明。** 不加不必要的辅助标签、描述性文字和重复解释，优先通过视觉层级、内容分组、间距、对齐方式、字体排版以及清晰的控件名称，让界面本身传达结构和含义。
- **每一段文字都要有存在的必要。** 加任何文字之前先问：它是否提供了必要信息，还是只在重复界面已经表达清楚的内容？
- **优先改善布局，而不是增加解释。** 界面不够清晰时，先优化布局，不要用更多解释性文字去补。保持界面简洁、目的明确、视觉平衡。
- **简洁不能牺牲易用性。** 必要的标签、无障碍设计、输入限制说明、错误提示，以及重要操作的确认信息都要保留，绝不为了追求极简而牺牲用户体验。
- **设置项说明一律收进标题旁的「?」，全平台。** 六个平台的设置界面都不在页面上常驻解释性说明：设置项的解释进标题旁的「?」（桌面悬停或聚焦弹出、手机点按弹出），一组共用的解释进组标题旁的「?」；状态、当前值、校验和错误、条目元信息、前置条件、宿主限制、空列表提示和紧贴按钮讲后果的一句话留在原处。共享设置页用 `Row` 的 `description`（进「?」）和 `detail`（常驻），原生设置界面用各自的「?」组件。新增设置项或改界面时按这条写，不要在标题下面加一段灰字说明。规则全文和各平台落地见 [ARCHITECTURE.md](docs/ARCHITECTURE.md) 的「设置项说明收进「?」」。
- **改界面要留图。** 改动前后的截图都留下，PR 的验证段写明截了哪些画面；验收用的截图不要随临时文件一起删掉。

## 工具链

- **Xcode 27 的模拟器界面是 `/Applications/Xcode.app/Contents/Applications/DeviceHub.app`，`Simulator.app` 已经不存在了。** `open -a Simulator` 和 `open -b com.apple.iphonesimulator` 都会失败，而 `xcrun simctl` 的 boot、install、launch、screenshot 全都照常工作——于是很容易把「窗口没出现」误判成「模拟器没起来」。设备真实状态以 `xcrun simctl list devices` 为准，要看画面才需要开 DeviceHub。

## 本机安装

- **维护者在开发机上说「安装」（「更新安装」「切到 main 安装」同理），指的是整套安装，不是只换输入法。** 做法是用 `platforms/macos/package-release.sh` 从当前分支打出完整的包（设置应用 `MSIME.app`，内嵌输入法 `水杉输入法.app`、核心词库和 `msime-mcp`），备份后替换 `/Applications/MSIME.app`，打开一次让它装好内嵌的输入法，再确认设置应用和输入法报的版本都是 `platforms/macos/version.txt` 里的版本。签名用钥匙串里 Developer ID 的 SHA-1（`MACOS_SIGNING_IDENTITY`），`MSIME_SPARKLE_ROOT` 指向固定版本的 Sparkle；包是 universal 的，Rust 部分按两个架构各编一遍，开编前按下文「Worktree」一节先查磁盘。
- 只跑 `platforms/macos/scripts/install.sh` 只换了输入法本体，设置应用和 `msime-mcp` 都还是旧的；`apps/desktop/src-tauri/tauri.conf.json` 的版本号也只在打包时被 `TAURI_CONFIG` 覆盖，不经打包构建出的设置应用一律报那个旧值。2026-10-19 连续几次「更新安装」都只换了输入法，用户打开的设置应用一直是 0.52.0，带着 develop 上早已修好的弹窗透底问题，版本号也对不上。

## 语言

本仓库的以下文本一律使用中文：

- 代码注释：新增或修改的注释，包括 Rust、Swift、C++、Kotlin、ArkTS、TypeScript、Python 和脚本中的注释与文档注释。
- Pull Request：标题和正文。
- 评论：PR 评论、issue 评论，以及对他人评论的回复。
- Code review：review 总结和每一条行内评论。

说明：

- 本规则优先于代理全局配置中「GitHub 上的文本用英文」之类的约定，只作用于本仓库。
- 代码中的标识符、命令、路径、错误码、日志字段和接口字段保持原样，不翻译；中文句子里引用它们时用反引号括起来。
- 修改已有的英文注释时，把改动到的那条注释改写成中文；不要为了改语言而批量重写没有改动的代码。
- PR 标题保留英文的 Conventional Commits 类型前缀，冒号后面写中文，例如 `fix(linux): 焦点进入时显示当前输入模式`。前缀不能翻译：`pr-triage.yml` 的 Conventional title 检查只接受英文类型，squash 合并后标题成为 main 上的提交标题，release-please 也靠前缀归类，因此更新日志会是中文摘要。
- commit message 不在本规则范围内，格式见下一节。

## 提交

- 格式为 `type(scope): 摘要`，遵循 Conventional Commits。
- 每个可独立验证的切片单独提交。
- 不添加自动生成标记、AI 署名或 `Co-Authored-By` 水印。

## 决策笔记

非平凡改动必须带一篇笔记，写入 `.agents/notes/`；方法、格式与判定标准见 `.agents/skills/write-notes-like-deepseek/SKILL.md`。

- 判定标准、目录结构（`{lifecycle}/{class}/yyyy-mm-dd-topic.md`）、文件格式以 SKILL.md 为准，本节只写仓库约定：笔记正文一律用简体中文；仓库 CI（`quality.yml`）跑同样的三条校验。
- 动手前先检索旧笔记：`rg --hidden --glob '!.agents/notes/archived/**' "<关键词>" .agents/notes/`。有归属就地更新，不另起新篇；决定翻转才新建并互链。
- 新想法先写 `proposed/`，落地随同代码改动转 `implemented/`；被否且值得记的进 `rejected/`。
- 被放弃的方案先写它最强的理由，再解释为什么不用；确实没有真实备选时，`## Alternatives considered` 保留标题、正文写「无」，不要编造。
- 提交前跑 `pnpm run verify-notes`，红了先修再交。机械性小改（样式、格式化、打标、不改行为的补丁）不写笔记，直接提交。

## 发版

- 只有一个长期分支 `main`，它是默认分支，所有 PR 都发往它。没有 `develop`、没有 `release/*` 分支，也没有把一个分支同步到另一个分支的 PR。
- 各平台版本号（`platforms/<os>/version.txt` 及随它一起改的文件，macOS 还有 `build-number.txt`）经普通 PR 合入 `main`，和别的 PR 一样 squash 合并。
- 发版就是推 tag：版本号 PR 合入后，给 `main` 上包含它的提交打 `<前缀>X.Y.Z` 并推送，对应的 Release 工作流由这个 tag 触发。前缀沿用已有的，应用是 `android-v`、`ios-v`、`macos-v`、`linux-v`、`windows-v`、`windows7-v`、`harmony-v`，引擎、网页引擎、SDK 和打包工具的前缀见各自 `release-*.yml` 开头的说明。工作流构建前先核对两件事，任一不符就失败：tag 里的 `X.Y.Z` 等于被打 tag 的提交里的版本号；被打 tag 的提交是 `origin/main` 的祖先。GitHub Release 发在推上来的这个 tag 上（在 `main` 上手动发版时由工作流自己打，见下面），重跑时也不移动它（`scripts/publish-release.sh` 遇到 tag 指向别的提交就失败）。tag 用 `scripts/release-pr.sh --tag` 推，一次只推一个：一次推上去超过三个 tag 时 GitHub 不为它们产生 push 事件，发布工作流一个都不会启动，也不报错，所以不要用 `git push --tags`，也不要把几个 tag 写在同一条 `git push` 里。 Windows 正式签名跑在组织的 `windows-signing` runner 组上，它的 workflow 白名单只收具体的 ref、不认 `windows-v*` 通配，所以 `release-pr.sh --tag` 每推一个 `windows-v` tag 就把 `release-windows.yml@refs/tags/<tag>` 加进白名单（只留 main 和最近 5 个 tag），推 Windows tag 的人要有 `admin:org` 权限；手动推 Windows tag 时也要照做，否则签名 job 拿不到 runner。
- `<前缀>X.Y.Z` 是正式版。`<前缀>X.Y.Z-beta.N`（`N` 从 1 起；为兼容也接受不带编号的 `-beta`）是测试版，标为 prerelease，稳定版通道的应用内更新检查不会提供它（Windows、Linux、macOS 选了测试版或每日构建通道时提供，见 `crates/client-services/src/update_check.rs`；Android 的预览版通道见 `UpdateApi.java`）。后缀只在 tag、标题和发布说明上，包内版本号仍是 `X.Y.Z`，所以测试版要先把版本号改成即将发布的那一版，再打 `-beta.1`、`-beta.2`……，最后在同一个版本号上打正式版 tag。Google Play、Homebrew cask、Linux 发行版包定义、稳定版 appcast、网页引擎的 npm 包和 crates.io 的发布只在正式版 tag 上进行。以前按分支加的 `-alpha` 不再有。
- 测试版 tag 的两个例外。用户手上已经装着的 Windows、Linux、HarmonyOS 客户端是 `update_check.rs` 改成认 `-beta.N` 之前的构建，只认不带编号的 `-beta`：在那个平台发出第一个包含新解析的正式版之前，测试版打不带编号的 `<前缀>X.Y.Z-beta`（`scripts/release-pr.sh --tag --beta bare`）。Android 的预览版通道只比 `X.Y.Z`（`UpdateApi.pick`），同一个版本号上的第二个测试版和随后的正式版都不会提供给已经装了第一个测试版的人，所以 Android 每个 `X.Y.Z` 只打一个测试版 tag，再发测试版先改版本号（`release-pr.sh --tag` 会拒绝）。
- 引擎和它的 C 接口一起改版本号时，先推 `msime-engine-vX.Y.Z`，等 Release msime-engine crates 那次运行成功，再推 `msime-engine-capi-vX.Y.Z`：引擎 tag 只把 msime-path-trust 和 msime-engine 发到 crates.io，C 接口留给自己的 tag，那个 tag 同时发 crates.io 的包和预编译库（`release-engine-crates.yml`、`release-engine-capi.yml`）。
- 也可以不推 tag，在 `main` 上手动触发对应的 Release 工作流发版：每个 `release-*.yml` 的手动触发第一项是下拉菜单 `release`，默认「不发布」，可选「测试版」「正式版」，Windows、Linux、HarmonyOS 另有「测试版（不带编号）」，只发正式版的工作流只有「正式版」。选了测试版或正式版时，`scripts/release-ref.py` 按 `main` 上的版本号算出 tag，规则与 `release-pr.sh --tag` 相同：正式版 `<前缀>X.Y.Z`；测试版取远端已有 `-beta.N` 里最大的 N 加一；已经发过正式版的版本号不再打测试版；Android 每个 `X.Y.Z` 只打一个测试版；算出的 tag 已经存在、指向别的提交时失败；同一个提交上已经有这类 tag 时沿用它（重跑一次打完 tag 后失败的运行），release 原地覆盖。构建通过后，发布作业在发布前用 `scripts/create-release-tag.sh` 以 `GITHUB_TOKEN` 把这个附注 tag 打在这次构建的提交上，再照常发 Release。用 `GITHUB_TOKEN` 是有意的：它推的 tag 不产生 push 事件，不会再起一次推 tag 的发布。这种运行跑在 `main` 上，Windows 签名 runner 组的白名单本来就收 `main`，不用另加。版本号仍要先经 PR 合进 `main`；网页引擎和打包工具的版本号不在仓库里，这样发版时要填 `version`。C 接口在 `main` 上手动发版时，`release-engine-capi.yml` 打好 tag 后对这个 tag 手动触发 `release-engine-crates.yml`，代替推 tag 时的那次 push 触发。TestFlight、华为和 Google Play 的去向按这次手动触发的输入算，规则见各工作流里那几个输入的说明。`release` 选了要发版却不在 `main` 上时失败，不退回只构建。
- 其余手动触发照旧：`release` 留在「不发布」时，在不是 tag 的 ref 上只构建产物、不发布；ref 是已有的 tag 时与推送这个 tag 相同，`release` 下拉不起作用，发不发布看 `publish`。
- Release Android 的 `publish` 依赖 `device` job（`android-device.yml`，API 28 和 35 模拟器上跑 client-base、client-core、client-providers 和 client-services 单测和装包验收），它不过就不发。不要为了赶发版把这个依赖去掉；它失败时先看上传的 logcat，确认是设备环境问题还是产品问题。
- 网页引擎（Release Web Engine）只在 `main` 上的 `web-engine-vX.Y.Z` 正式版 tag 上发布：它同时发布 npm 包 `@msime/web-engine`，npm 的 `latest` 会被接入方的版本范围和不带版本号的 CDN 地址自动取走。只构建不发布时在任何 ref 上手动触发都可以。

## Worktree

本仓库以大量短生命周期的 worktree 开发，一个任务一个。它们积累得很快，而且每个都带着自己的构建产物，所以放在哪里和什么时候清理都很重要。

- 一律建在仓库**外部**，放在 `~/worktrees/<feature>/` 或副盘上专门的 `worktrees/` 目录下。不要建在仓库内部、主工作区旁边或桌面上。
- **不要用 `/tmp` 或 `/var/tmp`。** 那些目录归系统管，随时可能被清理，放在那里的未提交工作已经因此丢失过。
- `<feature>` 用 kebab-case，从分支名或 issue 编号推出；不要加 `wt-` 前缀，父目录已经说明了它是什么。
- 一路提交，不要把所有东西攒到最后。分支是第一道防线，目录只是第二道：一个 WIP 提交不花什么代价，却能扛住检出目录出的任何事。
- **worktree 里不要重编没改过的那一半。** 新 worktree 的 `target/` 是空的，一次 Windows 客户端构建要从零编近 400 个 crate；而 Rust 那一半（三个架构的宿主 DLL、MCP server、Tauri 面板壳）不依赖原生代码，`Build-Client.ps1` 为此留了 `-RustOutputs <目录>`：指向已经编好的那一份，它一个 cargo 和 pnpm 命令都不跑，只编 C++（`release-windows.yml` 正是这样把一次 Rust 构建分给六个 edition）。所以改动只碰原生代码（TSF、Server、WinUI 设置）时，先在带着缓存的工作区把 Rust 产物编出来（`Build-RustOutputs.ps1 -Architecture x64|x86|arm64 -OutputDirectory <目录>`），再让 worktree 用 `-RustOutputs` 取。本机安装入口 `installer/test.ps1`、`test-light.ps1` 同样接受 `-RustOutputs`，原样交给 `Build-Client.ps1`；不给时它们按 Rust 输入的指纹自己判断能不能复用 `target/windows-rust`（见 `installer/LocalInstall.md`），在同一个检出里反复安装不必手动指定。反过来，Rust 侧有改动时两边必须同源：Server 和 TSF 是同一次构建的协议对，新旧混用的后果不是报错而是行为错乱。2026-10-22 修一个只改了 TSF C++ 的缺陷，却让 worktree 从零编 390 个 crate，报出「要一个小时」才发现这件事本来二十几分钟就能做完。
- 分支合并或废弃后立刻移除 worktree：`git worktree remove <path>`，然后 `git branch -D <branch>`。目录被手工删掉的话跑一次 `git worktree prune`。
- **PR 合并后不要在原分支上继续提交或推送，下一项工作从 `origin/main` 新切分支。** 仓库开着合并后自动删除 head 分支，但本地分支的 upstream 还指着它，再 `git push` 一次就会把它在远端重新建出来，还带着跟这个分支名无关的新提交。2026-10-06/07 两天 audit 留下的 31 个「PR 已合并却还在」的远端分支里，28 个都是这样：合并后几秒被 GitHub 删掉，几十秒后又被推了回来。关闭而不合并的 PR，GitHub 不会删它的分支，关的时候顺手 `git push origin --delete <branch>`。更糟的是这些提交本身不会进 main：PR 已经合并，后推的提交没有任何 PR 带它们进去，分支被删后也没人看得见。所以**每次推送前先 `gh pr list --head <branch> --state all --json number,state` 看一眼**，PR 已经 MERGED 就从 `origin/main` 新切分支，把提交 cherry-pick 过去另开 PR。#9106 开出 21 秒就合并了，之后推到分支上的 4 个 iOS 提交（弹窗贴合内容、语音入口），以及 #10206 合并后推上去的 1 个提交，直到 2026-10-30 逐个核对已合并 PR 的 head 才发现，分别由 #10322、#10324、#10320 补回。见 `.agents/notes/implemented/process/2026-10-30-push-and-merge-sequencing.md`。
- **只用仓库规定的产物目录，不要自己另起 `CARGO_TARGET_DIR`。** 规定的目录是 `target/`，以及各平台脚本和 README 固定下来的 `target/<platform>-cargo`（`macos-cargo`、`android-cargo`、`ohos-cargo` 等）。原生工程的构建目录同理只用 README 和 `scripts/verify-local.sh` 固定的那一个：macOS 的 CMake 构建目录是 `target/macos-isolated`（`MSIME_MACOS_BUILD` 的默认值，`platforms/macos/README.md` 和 `launch-platform-host` skill 都用它）。它是 CMake 目录，不要拿它当 `CARGO_TARGET_DIR`，也不要在它旁边再另起一个 macOS 构建目录。每多一个目录，整棵依赖树就要从头再编一遍、再占几个 GB。2026-09-24 有一个 worktree 为不同平台和子任务分别建了 `build/rust-local-asr`、`build/macos-local-asr`、`build/tauri-local-asr`、`build/macos-crossfix`、`build/ios-local-asr`，单它一个就堆到 34 GB；另一个在 `target/macos-cargo` 旁边又建了 `target/macos-isolated`，比规定目录还大一倍。这类目录和另外五六个并行的 worktree 一起，一小时内把 461 GB 的盘写满了三次。产物目录里的东西坏了（典型是 `platforms/macos/README.md` 说的过程宏 dylib），删掉坏的那部分让它重编，不要换一个新目录绕开它。
- **起新的构建之前先看本机磁盘还剩多少，不够就不要在本机编。** 一个 worktree 的第一次完整构建就要占 6–24 GB，几个会话同时在各自的 worktree 里起构建，盘会在一小时内被写满，写满之后所有会话的编译、测试和 git 操作一起失败，连带别的项目也停摆。动手前用 `df -h ~` 看剩余空间：低于 50 GB 时不要在本机起新的构建树，先清理自己留下的产物目录（按下文的检查确认没有别的会话在用），或者改用远端编译机（维护者机器上的远端编译方式见各自的全局规则），不要指望编到一半再说。2026-10-18 本机盘在几个小时里被并行的构建写满了三次，2026-10-19 又写到只剩 141 MB。清理别的 worktree 的产物时，`lsof +D` 和 `pgrep` 要查整个 worktree 目录，不能只查 `target/`：`scripts/verify-local.sh` 这类脚本是在 worktree 里以相对路径运行的，进程的命令行里不带 worktree 的路径，在两次编译步骤之间 `target/` 下也可能暂时没有打开的文件，只查 `target/` 会把正在跑的验证误判成空闲。

清理不是可选的杂务。一个残留的 worktree 会让它完整的构建树一直活着——`target/`、`node_modules/` 和 `gradle-home/` 各自都是几个 GB——几十个被遗忘的 worktree 足以填满一块盘。

删除前先确认安全：分支已并入 `main`（是 `origin/main` 的祖先，或者 `git cherry origin/main <branch>` 报告每个提交都已应用），并且 `git status --porcelain` 没有已跟踪文件的修改。其它情况一律不动，可能还有别的会话在里面工作。
