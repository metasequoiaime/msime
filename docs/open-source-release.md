# 开源发布清单

这份清单描述仓库可以公开发布的源代码范围，以及生成二进制或平台安装包时要走的检查。每次发布源码或产物前按这几节逐条过一遍。

## 源码树检查

- 只提交源代码、锁文件、构建脚本、测试夹具和必要的许可证/通知文件；`target/`、`node_modules/`、Xcode `Pods/`、HarmonyOS `entry/libs/`、本机配置和临时报告由 `.gitignore` 排除。
- 不提交真实输入、账号资料、访问令牌、私钥、证书、签名配置或包含私人路径的运行时 JSON。测试使用合成值，并在日志和诊断中去除输入正文。
- 输入引擎是仓库内的 `crates/engine`，构建时不再从外部拉取引擎源码。旧检出里残留的 `vendor/` 目录已无用处，仍被 `.gitignore` 排除。
- 提交前检查 `git status --short`、`git diff --check`、冲突标记和敏感文件列表；只暂存明确路径。
- 改动涉及出网路径时，同步核对[网络请求与数据流向](../PRIVACY.md)：新增或改变了发送内容、目的地、默认开关的，必须在那份文档里同时更新，并确认与 <https://msime.app/privacy/> 的隐私政策不冲突。

## 许可证与通知

根目录 `LICENSE` 是 GPL-3.0-only。Rust workspace、Linux 元数据和共享客户端默认使用同一许可证，但上游代码、Gradle、ML Kit、Engine 资源、词库、模型和系统 SDK 仍以各自许可证和通知为准。例外目录有自己的 `LICENSE`：输入引擎 `crates/engine` 和 `crates/path-trust` 是 MPL-2.0（不附 Exhibit B），脚本插件 SDK、模板、脚本插件合集和官方短语表是 MIT，见[第三方组件清单](third-party.md#本项目)。整个输入法产品的安装包和发行版元数据仍写 GPL-3.0-only。

单独发布引擎库（crate 或将来的 C ABI 二进制）时，对外的说法是「引擎 MPL-2.0，数据按各自许可证」：库只带代码和 `crates/engine/README.md` 列出的几张内嵌小表，这些表连同改编代码的许可证全文要随库一起分发；运行时读的词库和模型不随库发布，由采用方自己选。msime 默认的中文词库和全拼、双拼、五笔都要的 `msime-english.db` 含 rime-ice 的 GPL-3.0 数据（只用日文、韩语、越南语、藏文、粤语、注音、笔画时可以不带它），n-gram 表的计数是 CC-BY-SA-4.0，不能当作宽松许可的数据推荐给 App Store 等非 GPL 的采用方。

用了谁、各自什么许可、通知文件在哪，汇总在[第三方组件清单](third-party.md)；下面几条是它没有覆盖的发布动作。

- 每个平台的安装包都要带上根目录 `LICENSE` 的 GPL-3.0 全文（产品本身和 `msime-pinyin.db` 里 rime-ice 的数据都是 GPL-3.0），编进引擎的平台还要带上 `resources/licenses/MPL-2.0.txt`。各平台的文件名和位置见[第三方组件清单](third-party.md#本项目)；三个移动端由 `scripts/test-language-data-notices.py` 检查。
- Android Gradle wrapper 的 Apache-2.0 文本在 `platforms/android/gradle-app/gradle/LICENSE-2.0.txt`，来源说明在同目录 `NOTICE.md`。
- iOS ML Kit 依赖通知在 `platforms/ios/SharedResources/MLKit-NOTICES.txt` 和 `MLKit-Dependencies.txt`，Google 登录依赖通知在 `GoogleSignIn-Dependencies.txt`。
- Windows 依赖通知由 `platforms/windows/Collect-Notices.ps1` 生成；使用说明和限制见 `platforms/windows/Notices.md`。生成器不是完整许可证审计，不能用空通知文件代替上游材料。
- 引擎移植所源自的 C++ MSIME-Engine、每个固定词库和离线模型都必须在发布包中保留对应的版权、许可证和来源说明。资源锁文件只校验内容，不授予额外分发权。
- 日文词库 `msime-japanese.dat` 的许可证要求是硬性的：IPAdic 与 ICOT 的条款都规定许可证文本必须随词库分发，所以发布物中必须包含 `msime-mozc_dictionary_oss_README.txt`；Mozc 自身的三条款 BSD 同样要求随二进制附上版权声明，所以也必须包含 `msime-mozc_LICENSE.txt`。`msime-english.db` 含 SCOWL 的词，发布物中还必须包含 `msime-scowl_Copyright.txt`。逐条构成见[第三方组件清单](third-party.md#日文词库的分发义务)。
- 自带的加加辅助码表 `resources/helpcodes/jiajia_helpcode.txt` 是这份清单里唯一一项带明确再分发限制的随包数据：它在 `crates/engine/src/assets.rs` 的 `HELPCODES` 里登记为第六套方案 `jiajia`，部分条目来自商业软件拼音加加安装包内的数据表，**本仓库的 GPL-3.0 不覆盖它的内容**。每次发布前单独确认它在目标渠道是否可接受；不可接受时从 `HELPCODES` 去掉 `jiajia` 那一行，并让该渠道的资源打包不再带上这张表，设置页会随之少一个选项，其余各套辅助码表不受影响。逐条依据见 [`resources/helpcodes/NOTICE.md`](../resources/helpcodes/NOTICE.md) 与[第三方组件清单](third-party.md#自带辅助码表resourceshelpcodes)。
- 非英语候选词的离线释义 `offline-glosses/zh-<lang>.db` 改编自英文维基词典，按 CC BY-SA 4.0 提供。随这些文件发布时必须带上生成器同时写出的 `offline-glosses-NOTICE.txt`（署名、dump 日期、Wiktextract 版本和改动说明），每行的来源英文页记在 `source` 列。发布前的准备和限制见[第三方组件清单](third-party.md#非英语离线释义resourcesoffline-glosseslockjson)。
- 法日西俄德韩释义行的读音表 `target-pronunciations/<lang>-phonetic.db` 同样改编自英文维基词典，按 CC BY-SA 4.0 提供。随这些文件发布时（macOS、Windows 安装包和鸿蒙 HAP 随包带着，Linux、Android、iOS 作为资源包下载）必须带上生成器同时写出的 `target-pronunciations-NOTICE.txt`，`scripts/test-language-data-notices.py` 检查锁和三个随包渠道都带着它。见[第三方组件清单](third-party.md#法日西俄德韩的读音表resourcestarget-pronunciationslockjson)。
- 整句重排模型的训练语料署名嵌在 `sentence-model.safetensors` 的 safetensors `__metadata__` 头里。原样分发该文件即满足要求；重新导出、量化或转换权重时必须把 `attribution` 字段带过去，见[第三方组件清单](third-party.md#整句重排模型的署名要求)。
- 引入新的上游代码、字体、图标、模型或服务 SDK 时，同时提交来源提交、许可证文本、通知位置和分发限制；不要只在 README 写一个链接。

## 验证

合并前执行 `bash scripts/verify-local.sh --quick`；发布前执行完整版，并把失败项与 `scripts/known-failures.txt` 对照。Rust 改动还需测试、fmt、clippy，UI 改动还需类型检查和构建。Pull Request 的 GitHub Actions 质量（workflow 校验）、依赖审查、macOS 和 iOS 检查也必须通过；改到某个原生平台或共享层时，Native Platform CI 的对应 job 同样必须通过。仓库文本契约（`scripts/` 下的 `test-*.py`）由 `scripts/run-checks.sh` 执行，`Core CI` 的 contracts job 在 Linux 上跑它，`scripts/verify-local.sh` 在本地跑同一份脚本；缺少所需工具或参考仓库的检查在 CI 上打印 skipped 并通过，所以提交前仍要自己跑过 `verify-local.sh --quick`。

平台产物的验证范围写清楚做的是哪一层：共享层单元测试、跨目标或容器构建、模拟器运行、真实设备与系统输入入口、安装与签名。发布记录里按平台注明本次实际走到哪一层，读的人不用去猜。

## 发布前人工确认

六个平台各有独立的发布工作流（`.github/workflows/release-<平台>.yml`），由推送到 `main` 上的平台 tag 触发，也可以在 `main` 上手动触发、把 `release` 下拉选成测试版或正式版，由工作流自己打 tag 发版，版本号取自 `platforms/<平台>/version.txt`，一个平台发版不牵动其余五个。`<平台>-vX.Y.Z` 是正式版；`<平台>-vX.Y.Z-beta.N` 是测试版，自动标为 prerelease；tag 里的版本号与被打 tag 的提交里的 `version.txt` 不一致、或那个提交不在 `main` 上时，工作流在构建前失败（规则见 [AGENTS.md](../AGENTS.md)「发版」）。推 tag 或手动发版前按下面五条逐项确认。

输入引擎的 crate 与 C 接口各有自己的 tag：两者一起改版本号时，先推 `msime-engine-vX.Y.Z`、等它的发布运行成功，再推 `msime-engine-capi-vX.Y.Z`，顺序反过来或同时推，C 接口那次运行会失败（规则见 [AGENTS.md](../AGENTS.md)「发版」）。

发布说明由 `scripts/generate-release-notes.py` 按平台 tag 和实际改动路径筛选，只传入目标平台与纯共享改动，并按 PR 归并提交、经 `gh` 取回 PR 的作者、正文和关闭的 issue。所有平台的发布说明都按 [`scripts/release-notes-example.md`](../scripts/release-notes-example.md) 的格式写：标题 `## vX.Y.Z 更新内容`，分组依次是可选的专题、✨ 新功能、⚡ 性能、🐛 问题修复、🔧 开发与构建、⚠️ 升级须知、🙏 感谢，每条末尾标注 `(感谢 @作者，#PR，修复 #issue)`，维护者（脚本里的 `MAINTAINERS`）自己的 PR 和自提的 issue 不进致谢。要改格式就改这份样例。配置仓库 Secret `EVERYAPI_RELEASE_NOTES_TOKEN` 后，会把样例和改动交给 EveryAPI 的模型生成说明；模型不可用、或返回的标题不是 `## vX.Y.Z 更新内容` 时，自动用同一批改动按相同分组生成确定性说明。可选的仓库变量 `EVERYAPI_RELEASE_NOTES_MODEL` 用来指定模型，默认是 `claude-sonnet-5-5`。

1. 确认远端默认分支、待发布平台的 `version.txt` 和变更日志与待发布提交一致。
2. 重新检查 `README.md`、各平台 README、`docs/implementation.md` 和本清单中的路径、命令与当前目录一致。
3. 生成对应平台的第三方通知和资源许可汇总，确认不包含本机绝对路径、凭据或未授权模型/词库。
4. 对每个平台分别记录构建工具版本、签名状态、安装方式和验证过的设备与编辑器范围；开发签名、测试账号和测试资源不得进入正式发布物。
5. 发布源代码时附带 `LICENSE`、第三方通知和固定上游来源；发布二进制时同时提供对应的源代码、许可证和重新构建说明。

安全问题通过 [安全策略](../.github/SECURITY.md) 的私下报告入口提交，不要在公开 issue、PR 或发布附件中披露秘密或真实输入。
