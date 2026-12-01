# Agent Note: 内置剪贴板 `/` 指令（`/jtb`、`/clip`）

Status: implemented

## Problem

用户在 [issue #12031](https://github.com/metasequoiaime/msime/issues/12031) 提出希望在输入法中快捷唤出并检索剪贴板历史；维护者在回复中明确要求做成内置的 `/` 指令（触发词为 `jtb` 与 `clip`，标题为「剪贴板」），而不是占一个字母快打模式，也不向 WASM 脚本插件开放读取剪贴板历史的能力。

共享 Rust 层原本已经有 `ClipboardHistoryStore` 管理桌面与移动端的剪贴板历史持久化（`clipboard_history.json`），以及 `/uuid` 这类脚本插件 `/` 指令的行注入与隐私排除基础设施（见 [脚本插件在自己的 `/` 指令里出候选](../architecture/2026-10-13-script-plugin-command-rows.md)）。但此前 `/` 指令要么由引擎独立算出（如 `/rq`、`/sj`），要么由外部 WASM 插件提供行，缺乏「只在宿主 Rust 层读取本机剪贴板历史、只向当前会话返回截断预览与完整原文」的内置通路。

## Decision

在共享 Rust 四层（`msime-engine`、`msime-client-services`、`msime-input-runtime`、`msime-host-api`）中实现内置剪贴板 `/` 指令，与脚本插件 `/` 指令保持结构对称，同时物理隔离在脚本沙箱之外：

1. **内置清单与让位规则（`crates/engine/src/local/command.rs`、`crates/client-services/src/plugins/script_pack.rs`）**：
   - 将 `("jtb" / "clip", "剪贴板")` 加入 `BUILTINS`（第 11 项，同步更新 `client-services` 的 `BUILTIN_COMMAND_TRIGGERS` 与 `BUILTIN_COMMAND_TITLES`），使现有插件触发词冲突检查、命令列表展示自动覆盖它们。
   - `clipboard_command_source` 在 `table.iter().any(|e| e.trigger.starts_with(code))` 时让位给用户自定义指令表；触发词后仅允许小写 ASCII 字母作为子串筛选关键字。
2. **预览整理与完整原文映射（`crates/engine/src/local/command.rs`、`crates/engine/src/session/clipboard_commands.rs`）**：
   - `format_clipboard_preview`（限制 `CLIPBOARD_PREVIEW_MAX_UTF16 = 48`）拒绝含 NUL、纯空白条目，折叠空白、移除控制字符，并在 UTF-16 字符边界安全截断加 `…`。
   - `InputSession::clipboard_rows: Option<(String, Vec<(WordItem, String)>)>` 缓存当前预编辑串下的引擎候选与对应完整原文；按完整原文 `commit` 去重而不按截断后的 `preview` 去重，确保两条前缀相同但尾部不同的长记录都保留并上屏各自原文。
   - 复用 `CandidateSource::Plugin = 14`，引擎注释格通过 `builtin_command_title(&item.pinyin)` 填入「剪贴板」；`SelectEdge`（以词定字）对剪贴板行直接消费按键不上屏，避免从预览末尾切出 `…`。
3. **运行时隔离（`crates/input-runtime/src/clipboard_commands.rs`、`runtime.rs`、`transform.rs`）**：
   - 新增全平台 `ClipboardCommandProvider` trait 与 `Runtime::set_clipboard_command_provider`，只在 `dispatch_live`（派发类调用）中且引擎无当前预编辑串缓存时询问一次，旁路调用与导航复用缓存不重复读盘。`Runtime::dispatch` 用持有运行时可变借用的 `DispatchGuard` 在 `Drop` 中复位 `dispatch_live`，正常返回、报错和 panic 展开都走同一清理路径，不为复位新增一层 `catch_unwind`。
   - `selection_fact` 与 `record_selection` 使用剪贴板完整原文匹配 `result.commit` 才能记下 `source = 14` 的选中事实：以此保证选中剪贴板行时 `commit_context.plugin_row = true`、`typing_statistics = false`，且不进入 `ai_context`、不走重排上文。
   - `commits_clipboard_row` 额外关掉 `OutputContext::script_conversion` 与 `View::script_conversion`，确保简繁切换开启时也原样粘贴剪贴板原文。
   - `transform.rs` 的 `plugin_row_annotation` 改为仅在 `plugin_command_title(trigger)` 返回 `Some` 时写入 `script_annotation`，避免把内置剪贴板行的 `"剪贴板"` 重复画到插件注释格。此修正也使没有指令标题的脚本插入行不再生成空的 `Some("")` 注释，而是返回 `None`；真正的插件指令行都有标题，显示保持原样。
   - `Action::FinishOnFocusLoss`（命令 20）延续来源 14 的规则：失焦时原样上屏 `/jtb...`，避免无意间把剪贴板历史写进刚切走的窗口。
4. **宿主提供者与隐私门控（`crates/host-api/src/clipboard_command.rs`、`ffi/`、`lib.rs`）**：
   - `HostClipboardProvider` 读取 `clipboard_history_path`（未指定时回退到 `preferences_directory/clipboard_history.json`），按 `ClipboardHistoryStore` 的置顶优先、最新优先顺序与 ASCII 大小写不敏感子串筛选构造最多 `msime_engine::COMMAND_RESULT_LIMIT`（当前 18）条预览；上限从引擎 crate 根导出，宿主不再复制常量。
   - `ClipboardCommandState` 按历史文件的 `(path, mtime, len)` 缓存一次 `ClipboardHistoryStore` 解析结果，连续输入筛选字母时只检查文件元数据、在内存里筛选。路径或元数据变化时重载；容量或开关变化、隐私门控不允许查询时清除缓存；文件消失、损坏、权限检查失败或读取期间发生替换时不沿用旧行。缓存命中也检查文件及父目录的符号链接，沿用共享存储的访问边界。
   - 门控独立于 `msime_client_scripts_enable`，当会话为 `SessionUse::Preview`、`msime_client_set_private_session(true)`、`preferences.clipboard_history == false`，或附加了 lifecycle 且当前字段为 `TRAIT_SECURE` / `TRAIT_PRIVATE` / `TRAIT_ELEVATED` 或未确认（未收到 `TRAIT_KNOWN` / 普通字段前）时一律不返回任何行，由引擎保留原样兜底行 `/jtb...`。

## Alternatives considered

1. **做成字母快打模式（例如类似 `V` 模式）**
   - 最强理由：按键更少（一两个字母即可呼出），无需先按 `/` 进入指令模式，对习惯双拼/全拼下用单个快捷键呼出面板的用户更直觉。
   - 为什么不用：会抢占现有拼音/快打字母前缀并引入新的本地模式状态机及跨平台设置开关；维护者在 #12031 中明确指出应走内置 `/` 指令方案（`/jtb`、`/clip`），与日期、时间等指令统一入口，不新增设置项。
2. **把剪贴板历史能力暴露给 WASM 脚本插件**
   - 最强理由：不用在 `engine` / `input-runtime` 里再接一套 `ClipboardCommandProvider` / `ClipboardCommandRow` 通道，只要给脚本插件加一个能力即可复用 `CommandProvider`。
   - 为什么不用：剪贴板是高敏数据，暴露给第三方脚本运行时即使有授权模型也显著扩大攻击面与合规风险，且内建功能不应要求用户额外安装并启用脚本系统；维护者已明确拒绝此方向。
3. **为剪贴板行分配全新的 `CandidateSource` 枚举值（而不是复用 `CandidateSource::Plugin = 14`）**
   - 最强理由：可以从候选来源编号上彻底把内置剪贴板与第三方脚本插件区分开，不必依赖触发词归属或 `clipboard_rows` 缓存区分简繁转换与注释。
   - 为什么不用：`CandidateSource` 与宿主 FFI / 脚本 ABI / `source_gets_no_gloss` / 学习与 AI 上文排除谓词广泛耦合，新增枚举值需要同步修改多处宿主解析与断言；而剪贴板与脚本 `/` 行共享全部隐私排除语义（不学习、不进个人日志、不进 AI 上文、不查翻译释义、失焦原样上屏），仅在「保留原文不转繁简」与「引擎注释格显示 `"剪贴板"`」两处略有差异，复用 14 号来源并用 `clipboard_rows` 区分风险最小、改动最收口。
4. **整段 `/` 组字只读一次历史**
   - 最强理由：后续筛选完全不访问文件系统，输入线程的工作量最小。
   - 为什么不用：用户在筛选途中复制、删除或置顶记录时要等下一段组字才看到变化。按元数据缓存仍能避免每个字母重新解析大文件，同时让下一次筛选感知普通宿主写入。

## Consequences

- **正效应**：支持 `/` 指令模式的宿主（Linux IBus/Fcitx5、macOS、Windows 等桌面宿主与后续兼容宿主）开启已有的指令模式和剪贴板历史后获得 `/jtb` 与 `/clip` 剪贴板检索上屏，且满足严格隐私与不学习约束。
- **既有平台差异记录（Linux IBus）**：在 Linux IBus `platforms/linux/src/core/ClientEngine.cpp` 第 4805 行，`fullwidth_text` 仅按输入方案是否属于窄字符方案判断（因为 `OutputContext::plugin_row` 为 `#[serde(skip)]`），这是既有脚本插件 `/` 行共有的行为；本改动已确保共享 C ABI `commit` 与 `commit_context.plugin_row` 正确，Linux IBus 宿主侧的全角兜底不在本次共享 Rust 改动中顺带修改。
- **使用与复验前提**：`local_modes.command` 与 `clipboard_history` 出厂都关闭。先在「输入 → 快捷模式 → 指令(/ 模式)」和「剪贴板历史」里分别开启；在中文标点、全拼/双拼/五笔的空组字状态下输入 `/jtb` 或 `/clip`。历史关闭或为空时只留原样兜底行，本改动不改变默认值。
- **筛选边界**：触发词之后仅收小写 ASCII 字母，对完整原文做 ASCII 大小写不敏感子串匹配；暂不支持中文参数或拼音筛选。关键字可能位于 48 个 UTF-16 码元的预览截断处之后，所以匹配行的预览可能看不到关键字，选中仍提交完整原文。
- **缓存代价**：每个会话保留至多一个容量受已有偏好限制的解析快照，每次新筛选仍需元数据查询。若外部同时保留文件大小和修改时间改写内容，需一次偏好变化或会话重建才强制重载；本缓存不提供文件身份或内容摘要级变化检测。
- **维护注意**：`BUILTINS` 现为 11 项、触发词共 23 个，后续在 `engine` 或 `client-services` 增删内置指令触发词时需保持两边清单及 `docs/plugins.md` 的 11 组触发词、11 个标题同步（已有单测保证代码清单一致）。

## Verification

- `crates/engine` 单测（`crates/engine/src/local/command.rs`、`crates/engine/src/session/tests.rs`）：验证触发词匹配与用户表让位、预览规范化与 UTF-16 边界截断（含 emoji 代理对）、相同预览长文本各自保留完整原文、缓存与失效、注释 `"剪贴板"`、不触发 `SelectEdge`、不学词/不记日志。
- `crates/input-runtime` 单测（`crates/input-runtime/src/tests/clipboard_commands.rs`）：验证派发时查询一次与旁路不重查、多种选词方式均上屏完整原文、不进 `ai_context`、`plugin_row = true`、`typing_statistics = false`、`script_conversion = false`、失焦提交原文 `/jtb`、`page_requests_translations() == false`。
- `crates/host-api` 集成测试（`crates/host-api/src/tests/clipboard_commands.rs`）：经 C ABI 端到端验证置顶/最新排序、ASCII 大小写不敏感筛选（含截断后文本）、全角/繁体模式保留原文、密码/隐私/提权/未确认字段/隐私会话/预览会话与开关关闭的隐私门控、关闭脚本总开关仍可用、`msime_client_translation_query` 返回 `null`、`clipboard_history_path` 优先级。

- **异步学习测试边界**：剪贴板“不学习”用例先上屏普通输入「你好」以建立个人上文。取日志基线前用 `flush_journal` 写完该夹具的队列，并确认普通输入已留下记录；剪贴板上屏后再写完队列并比较。否则前一次普通输入可能在基线之后异步落盘，把 `0 → 1` 误判成剪贴板学习；操作后也必须 flush，才能发现剪贴板误加入延后队列的真实回归。学习开关、个人上文及词频设置保持原有用例的启用状态。
- 修补回归测试：宿主提供者验证连续关键字仅解析一次、仅 mtime/仅长度变化重载、路径/偏好/隐私变化失效、文件损坏/删除/符号链接替换不返回旧行；运行时验证提供者 panic 后派发标记复位，旁路不查询，下一次派发仍可用。
- 本次 Linux 本机验证：`cargo test --locked -p msime-engine clipboard --lib`（3 条）、`cargo test --locked -p msime-input-runtime clipboard --lib`（4 条）、`cargo test --locked -p msime-host-api clipboard_command --lib`（6 条）全部通过；三个 crate 的 `cargo clippy --all-targets -- -D warnings`、Rust 格式检查、`pnpm run verify-notes` 和 `git diff --check` 通过。
- `bash scripts/verify-local.sh --quick` 已运行但未通过：共享 Rust workspace 检查通过，Linux 设置壳缺少 GTK 3 的 `gdk-3.0.pc`，原生宿主 CMake 配置缺少 `cairo`。Android 设备测试入口因本机没有固定版本 NDK `28.2.13676358` 停止，未在模拟器验证文件读取；Linux 真实编辑器与其他平台设备验收也未完成，不能把上述单测视为设备验收。

- CI 竞态修补验证：未等待普通输入的学习队列时，强制在比较前写盘可稳定复现 `1 != 0`；补齐基线前后同步后，`cargo test --locked -p msime-engine --lib` 默认并行整套通过（3342 条通过、59 条忽略）。
