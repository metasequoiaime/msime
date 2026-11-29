# Agent Note: Windows 检出把内置词表转成 CRLF，模型安装必报长度不符

Status: implemented

## Problem

2026-11-22 真机反馈（KaihongOS）：语音模型「从文件导入」报「下载失败：传输中途断开，文件没有下载完整」，与下载失败同话；用户已按上一轮交付的本地副本（逐字节核对过 SHA-256）导入仍然失败。排查证明导入链路本身没有毛病：宿主把选择器给的文档 URI 复制进缓存，Rust 按长度认出文件、SHA-256 校验通过、解压全部完成，死在 `install_model` 最后写内嵌 `bpe.vocab` 之前的长度核对（extra 循环里 `bytes.len() != extra.size`）：目录钉 69594 字节，编译进 HAP 的却是 74594 字节。

多出的 5000 字节正好是词表的 5000 行：本机 `core.autocrlf=true` 把这个纯文本文件检出成 CRLF，`include_bytes!` 在这台 Windows 构建机上把 CRLF 版本编了进去。仓库里 `resources/voice-models/` 没有任何 `.gitattributes` 规则；同类坑此前已在拆字表、语音语言目录等处各修过一次，这次新增的词表漏标了。Linux/macOS 检出（CI、桌面发版机）永远是 LF，所以桌面和 CI 从不触发，只有本机出的鸿蒙 HAP 中招；下载路径若哪天真传输完成，也会死在同一处——两个症状是同一个根因。

## Decision

- `.gitattributes` 给 `resources/voice-models/*.vocab` 补 `text eol=lf`：提交时归一成 LF，检出时强制 LF，和其他按字节校验的资源同一待遇。只圈 `*.vocab` 不圈整个目录——将来放进来的 onnx 之类真二进制不该被强制按文本处理。
- 本机工作区强制重新检出（删除后 `git checkout`），恢复 LF 字节再编 HAP；词表的 blob 从未变过，提交内容只有 `.gitattributes`。
- 页面侧 `localModelImportErrorMessage` 补 `local_model_size_mismatch` 的说法：导入的文件按长度认出、整份校验过才可能走到这个码，此时「传输中途断开」必然是撒谎——改为「应用内置的模型数据不完整，请更新输入法后重试」。下载路径的说法（传输中途断开）保持不变，那里它仍然是真话。

**修订（2026-11-28，上游 PR #11967 review 后）**：上面的前提「导入时长度不符一定是内嵌数据的问题」不严格——导入路径上 `SizeMismatch` 还有第二个来源：`LocalFileFetcher::matching_sources` 按长度选中文件之后，复制时还会再核对一次长度，所选文件在这之间被改动（网盘同步之类）同样报这个码，那时「请更新输入法后重试」就把人引错方向。另外各宿主对这个码的处理是**有意归一**的：Windows 原生设置 `ModelErrorMessages.h` 把它归成 `local_model_checksum_mismatch`（有测试断言「导入保留专属校验提示」），上游鸿蒙 `LocalVoiceModelPolicy` 同样映射，Tauri 桌面在 Rust 侧的 `local_model_error_code` 也归一。按 review 意见改为：

- 内嵌资源核对（extra 循环）单独返回新错误变体 `EmbeddedResourceMismatch`，错误码 `local_model_embedded_mismatch`；只有这个码说「应用内置的模型数据不完整，请更新输入法后重试」，下载和导入两条路都说（下载校验全过之后死在内嵌核对也会报这个码，原来的「传输中途断开」在那里同样撒谎）。
- 导入路径残留的 `local_model_size_mismatch`（复制再核对那处）改成如实描述：「所选文件和选中时大小不符，可能正在被同步或修改，请重新选择后再导入」。
- 各宿主一起补新码：Tauri 归一函数、Windows `ModelErrorMessages.h`（`error_code` 对未知码原样透传，只需给 `error_message` 加新句子）、上游鸿蒙的 `LocalVoiceModelPolicy`（Android 的同名类只管行状态和操作，不经手错误码，无需改动）；Windows 导入对 `size_mismatch` 的既有归一化保持不动（那条「导入保留专属校验提示」的断言继续有效）。

**二次修订（2026-11-29，#11967 合并后 review 收尾）**：

- 内嵌资源核对里长度相同、SHA-256 不符的那条分支仍返回 `ChecksumMismatch`——用户看到的还是「下载的文件校验不通过」去重下自己的文件，但此时对不上的只可能是编进二进制的字节被改过。改与长度不符同一个码 `EmbeddedResourceMismatch`，并补一条 fixture 测试（长度钉对、摘要钉错，断言报嵌入式码且目录清空）。
- iOS 和 Android 的消息表补新码分支：iOS `LocalSpeechModelStore.message`、`LocalSpeechModelsView.importMessage`，Android `ResourcePackService.reason`——不认识这个码会落到兜底，把原始错误码露给用户；统一说「应用内置的模型数据损坏，请更新应用后重试」。iOS/Android 现有测试没有钉这些文案，无需同步。
- `packages/ui` 导入分支里的 `local_model_size_mismatch` 保留：上游 Tauri 归一后它确实钉不到，但鸿蒙 ArkWeb 路径（我们 fork 的安装形态）把原始码直接交给页面，这个分支在那里是活的。

## Alternatives considered

- **改目录，把 `bpe.vocab` 钉成 74594 字节 / CRLF 版本的摘要**——最强理由是不动 `.gitattributes` 一行就能让校验通过。否掉：那是把被检出环境污染的字节写进正册，Linux 检出编出来的二进制（69594 字节）反过来又挂；目录钉的必须是仓库里唯一确定的字节（LF blob），不是某台机器检出后的样子。
- **宿主绕过：鸿蒙导入不走共享 `install_model`，自己拼目录产物**——否掉：内嵌资源核对是共享层唯一守这里的地方，绕过它等于两条路各养一份安装逻辑，目录一改两边漂移。
- **只修本机不改 `.gitattributes`**（检出后手动转一次 LF）——否掉：换机器、重克隆立刻复发，没有任何东西守着。

## Consequences

- 这台机器此后检出词表保持 LF，HAP 内嵌字节与目录一致，下载和从文件导入都能真正装完；桌面与 CI 行为不变（它们本来就绿）。
- 现有守卫 `the_embedded_catalog_is_complete_and_its_resources_match_their_checksums`（client-providers）在检出被换行转换污染的机器上会转红——测试本来就在，这次让它在本机也被跑过。
- 其余 `include_str!` 资源都是解析后使用，CRLF 无害；内嵌且按字节校验的只有这一份词表，不扩面。

## Verification

- 本机重新检出后：`resources/voice-models/x-asr-zh-en-bpe.vocab` 69594 字节、SHA-256 `28fc94d6…f914`、0 个 CRLF，与目录钉值一致；上游归档（2026-06-05）里没有 `bpe.vocab`，目录的 extra 从初版提交起就与 LF blob 一致。
- `apps/desktop` 的 `local-voice-models.test.tsx` 补断言：导入的 `local_model_size_mismatch` 印新句子，28 项全绿；`tsc --noEmit` 干净；`pnpm run verify-notes` 随提交执行。
- 守卫测试在本机也跑过一次：本机默认 msvc 工具链没有链接环境（无 Visual Studio），改用 gnu 工具链跑 `cargo test -p msime-client-providers --lib the_embedded_catalog`，1 通过——重新检出后的内嵌字节与目录钉值一致；全套 local_models 测试与 CI 的 Linux 运行为准。
- 真机验收（KaihongOS，待办）：新包上重试「从文件导入」，中英流式应能装上并出现在已安装列表。
