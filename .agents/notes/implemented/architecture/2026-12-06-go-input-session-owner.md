# Agent Note: Go core 输入会话生命周期边界

Status: implemented

## Problem

NSGo 的 Go core 已有 `engine-go` 绑定，但输入会话的创建、关闭和跨调用串行化还没有进入共享 Go 包。各宿主如果自行保存 `*engine-go.InputSession`，就会重复实现关闭失败后的重试和会话编号管理，也容易绕过 `msime_engine_input` 的 owner 线程约束。

这次切片需要先固定 Go core 的会话所有权，同时保留 `libmsime_engine` 对 SQLite、词库代次和组字算法的所有权。它不承诺已经迁移 Rust 输入算法。

## Decision

`core/engine` 暴露 `NewInputSession`、`NewInputSessionWithTables`、`NewInputRegistry`、`NewInputRegistryWithTables` 和 `FlushInputSessions`，原始 `host_json` 和表快照继续交给 `engine-go` 与 `libmsime_engine` 校验。`NewInputRegistry` 同时注册两种构造方式，供 `input_session_open` 按 `tables_json` 是否存在选择，两种会话使用同一组编号。`core/input.Registry` 为会话分配非零编号，复制创建文档，逐会话串行执行操作，并在关闭成功前保留注册项。所有 G1、G2 会话操作都通过编号提供类型化入口，宿主不需要借出底层 `Session`。

`Registry.Do` 在会话锁内运行回调，`Close` 使用同一把锁等待在途操作。底层关闭返回错误时，注册项和 worker 都保留，调用方可以修复存储后再次关闭。关闭成功后才从注册表移除编号。会话操作通过 `Session` 接口依赖 `engine-go` 的正式 G1 类型，这样测试可以使用合成会话而无需加载本地动态库。Go 装饰层实现基础 `Session`，最外层同时保留同一 Engine 句柄的 `OnlineSession` 和 `SettledSession`。因此注册表可在同一把锁内执行在线回包和停顿重排，Go 的按键及候选投影规则继续经装饰层执行。

本切片承接总设计 [nsgo Go core](../../proposed/architecture/2026-11-15-nsgo-go-core.md) 中的 G1 线程和生命周期约束。它只提供共享生命周期 façade，宿主接线和逐步 golden 回放继续由后续切片完成。

## Alternatives considered

直接在每个平台宿主中保存 `*engine-go.InputSession` 可以少一层代码，但会把关闭重试和并发规则复制到多个进程，并且没有统一的会话编号边界，因此不采用。

把 Rust `InputSession` 逻辑完整翻译到 Go 可以立即减少 Rust 行数，但会重复数据库访问、脚本和组字状态，无法在没有完整 golden 回放时证明等价，因此不采用。

## Consequences

Go core 获得了可以被宿主复用的输入会话 owner，关闭失败可恢复且不会丢失句柄。测试可以在纯 Go 环境验证会话生命周期和调用串行化。

Android 的 `runtime-options.json` 是 `HostOptions` 平铺文档，而独立输入会话协议要求 `paths`、`preferences`、`surface` 和 `statistics` 等字段。`InputSessionTransport` 在调用 Go Core 前经 `HostOptionsPolicy.coreInputHostJson` 重组文档，四个引擎目录进入 `paths`，状态目录进入 `paths.state`，当前偏好封装成 `preferences.doc` 快照，触屏宿主显式打开短语预编辑与停顿重排，并关闭重复的选词统计和逐键重排。没有绝对路径、偏好对象或共享状态目录时转换失败，现有 JNI 回退仍负责该会话。

AI 在线候选也经共享 dispatch 路由。Go 侧从独立会话的偏好目录读取当前偏好，只把与查询一致的配置交给 `core/providers/ai.BuildHTTPDescriptor`，Android 继续只执行返回的 HTTP 描述符。注册表保留创建时的宿主文档副本，重载偏好不会把它替换成不完整的快照。

Android 候选翻译回包复用同一条 `input_session_apply_online`，以 `OnlineTranslation` 的 kind 和翻译数组交给 Engine。这样 Core 会话不再因为 `applyTranslations` 走到固定的 unsupported 分支，JNI 回退路径仍保持原有入口。

候选读音查询复用同一条 Core 连接调用 `pronunciation_request`。Android 的资源目录和补充资源路径仍由宿主解析，Go service 只负责把请求交给已注入的 Engine 读音窄接口，Core 失败时保持原 JNI 查询。

候选释义查询复用同一条 Core 连接调用 `candidate_gloss_request`。`msime-engine-capi` 的 ABI 1.28 增加 `msime_engine_candidate_gloss`，Engine 继续独占英文和非英文离线释义数据库，Go service 通过 `CandidateGlossProcessor` 注入并封装返回信封。Android 在 Core 能力不可用时把同一份请求交回 JNI，避免显示型释义影响输入会话。

滑行输入复用同一条 Core 连接调用 `input_session_glide`。`msime-engine-capi` 的 ABI 1.29 增加 `msime_engine_input_glide`，轨迹解析和 `Action::Glide` 仍在 Engine runtime 的 owner 线程执行，Android 在 Core 能力不可用时继续使用原生 JNI 会话。

Android 的表情、颜文字、符号和插件符号目录查询复用 `emoji_catalog_request`，手写后的拼音查码复用 `dictionary_hans_entries`。这些查询在 Android Core 进程内直接走已注入的 Engine service，宿主仅在连接或请求失败时回退 JNI。

常用语的读写操作复用 Go Core 的 `common_phrases`，Android 继续在宿主侧维护工作线程、同步脏标记和结果展示，Core 不可用时回退 JNI。

英文候选边界纠错复用同一条 `english_completions_request` service，Android 只把 `correction` 查询结果用于替换边界前的候选文本，Core 不可用时保留原 JNI 查询。

九键双拼键面查询复用 `nine_key_shuangpin_layout`，Android 继续负责请求缓存和无结果时的数字键面回退，Core 不可用时回退 JNI。

候选朗读文本和加入生词本分别复用 Go Core 的 `read_aloud_text` 与 `personal_wordbook_add`，Android 继续拥有系统语音引擎和提示展示，Core 不可用时回退 JNI。

打字统计记录、刷新和开关读取复用 Go Core 的 `typing_statistics` 与 `typing_statistics_enabled`，Android 继续拥有异步队列、隐私门禁和界面反馈，Core 不可用时回退 JNI。

双拼键提示、主题解析和主题目录查询复用 Go Core 的 `shuangpin_key_hints`、`resolve_theme`、`theme_catalog`，Android 继续负责缓存和视觉回退，Core 不可用时回退 JNI。

简繁转换复用 Go Core 的 `convert_to_traditional`，Android 继续决定是否适用于当前方案和输出场景，Core 不可用时回退 JNI。

个人词库同步复用 Go Core 的 `personal_dictionary_sync`，Android 继续负责启动阶段的异步队列、提示和后续批次触发，Core 不可用时回退 JNI。

剪贴板历史的分类、固定、增删和读取复用 Go Core 的 `mobile_clipboard_history`，Android 继续持有模式目录、模型转换和界面状态，Core 不可用时回退 JNI。

语音识别时长记录复用 `typing_statistics` 的 `record_voice` 操作，Android 继续负责识别生命周期和隐私门禁，Core 不可用时回退 JNI。

Android 设置页切换语音识别或润色服务复用 `voice_provider_update`。Go Core 返回的成功 envelope 在 Android 侧解包后仍经过原有字段完整性校验，Core 连接失败时回退 JNI，错误 envelope 不重复提交旧宿主。

Android 的语音配置解析复用 `mobile_voice_configuration`。设置页、键盘和识别窗口都把已有偏好目录交给 Go Core，Core 返回错误 envelope 时保留“未配置”语义，连接不可用时回退 JNI 查询。

Android 语音设置的服务策略、凭据校验、接口地址提示和状态文案复用 `mobile_voice_policy`、`voice_credential_issue`、`voice_endpoint_issue`、`mobile_voice_status` 与 `mobile_voice_polish_status`。成功或失败 envelope 都由原有严格字段解析器处理，Core 连接失败才回退 JNI。

Android 语音最终标点处理复用 `voice_punctuation`。识别窗口、离线识别和键盘入口把当前 `Context` 交给 Core，失败 envelope 保留原文，连接失败时回退 JNI。

豆包流式识别的 WebSocket 地址描述复用 `voice_websocket_endpoint`。Core 成功 envelope 继续由原有字段约束解析，连接失败时回退 JNI。

本地语音最终热词纠正和数字规范化复用 `voice_hotword_correct`、`voice_normalize_numbers`。Core 返回不可用或连接失败时保留原文本，并继续使用 JNI 回退。

设置页的英文朗读预览和插件目录查询分别复用 `read_aloud_text`、`plugins`，Core 连接失败时回退 JNI。

插件编辑器的目录、导入、删除和 authoring 操作也复用 `plugins`，错误 envelope 保持原有错误结果，连接失败才回退 JNI。

Android 词库集合页的集合读写、学习记录重置、同步队列、内置词库操作和个人词库入队复用 `dictionary_collections`、`dictionary` 与 `personal_dictionary_request`。共享调用 helper 统一保留 JNI 回退，词库锁、队列和同步状态仍由原有宿主流程维护。

Android 设置页的词库更新检查、下载和状态动作也复用 `personal_dictionary_request`。设置页继续组装 `HostOptions` 与动作、解析状态并展示错误，Core 返回业务失败 envelope 时直接保留失败结果，只有连接或协议不可用时才回退 JNI。

Android 主进程通过 `resource_packs` 读取资源包目录状态，Core 失败时回退 JNI；安装、取消和收编仍保留原有进度与线程约束，等待独立迁移切片。

键盘候选皮肤在无会话重载和实时偏好读取时复用 `load_preferences`，Core 连接失败时回退 JNI；皮肤资源与候选主题解析仍按现有资源缓存流程处理。

候选皮肤的主题解析、画布清单和图片资源读取进一步复用 `resolve_theme`、`skin_package` 与 `skin_resource`，资源缓存和图片解码仍由 Android 持有，Core 连接失败时回退 JNI。

背单词页的状态、答题和导入操作复用 `vocabulary_review`，页面仍负责文件选择、模型转换和展示，Core 连接失败时回退 JNI。

云同步和本地备份共用的词库快照导出、词数读取经 `CloudSync.dictionaryValue` 复用 `dictionary`，Core 连接失败时回退 JNI。

Android 剪贴板导出在生成文件前读取隐私开关时复用 `load_preferences`。导出流程仍由 Android 持有文件选择、快照生成和二次隐私检查，Core 返回业务失败时保留读取失败语义，只有连接或协议不可用时才回退 JNI。

Android 快照队列的迁移、状态读取、排队、取消和激活在带 `Context` 的宿主路径上复用 `snapshot_queue`，Core 连接失败时回退 JNI；目录安全检查、账号归属和激活时序仍由 Android 保持。

本地备份的输入习惯导出、备份条目校验、学习记录统计和恢复合并复用 `dictionary`，Core 连接失败时回退 JNI。

键盘空闲时合并待处理学习记录也优先调用 `dictionary`，不改变原有失败后下次重试策略。

OCR 模块校验及主进程资源包卸载、收编在带 `Context` 的路径上复用 `resource_pack_verify`、`resource_pack_remove`、`resource_pack_adopt`，进度安装和无上下文 Bootstrap 收编仍保留旧入口。

文本编辑按键顺序的“恢复默认”操作复用 `default_preferences`，Core 不可用时回退 JNI。

开发者页的恢复默认设置操作复用 `restore_default_preferences`，偏好版本冲突和 Android 本地设置恢复仍由原页面处理。

统计页的用户词条数量查询复用 `dictionary`，Core 连接失败时回退 JNI。

语音设置页的本地模型目录查询和删除复用 `voice_local_models`、`voice_local_model_remove`，安装进度和下载取消暂保留原宿主回调路径。

应用主题季节和种子解析复用 `resolve_app_theme`，设置页与键盘着色路径均优先调用 Go Core，Core 不可用时回退 JNI。

AI 设置页的服务目录、切换补丁和模型列表查询复用 `ai_provider_catalog`、`ai_provider_update`、`ai_models`，连接失败时回退 JNI。

WebDAV 词库同步在设置页和键盘带 `Context` 的路径上复用 `dictionary_sync`，连接失败时回退 JNI；设备身份、目录锁、网络编排和错误展示仍由现有 Android 层维护。

设置页共享的打字统计操作复用 `typing_statistics`，Core 连接失败时回退 JNI。

云剪贴板中继的 WebDAV 探测、交换请求和控制动作在带 `Context` 的 Android 路径上复用 `cloud_clipboard_webdav_probe`、`relay_cloud_clipboard_exchange`、`relay_cloud_clipboard`，连接失败时回退 JNI。

候选选中色彩补丁复用 `candidate_color_update`，设置页保存仍由 `KeyboardSheets` 负责，Core 连接失败时回退 JNI。

Android 旧键位设置迁移在读取共享偏好修订号时复用 `load_preferences`，迁移写入复用 `migrate_android_key_layout`，旧键删除时序保持不变，Core 连接失败时回退 JNI。

社区目录、插件下载和举报等 `community` 操作在 Android 主进程带 `Context` 的路径上优先经 Go Core，账号会话和匿名重试逻辑仍由 `RustAccount` 维护，Core 连接失败时回退 JNI。

账号客户端标识和昵称规范化分别复用 Go 的 `client_agent`、`account_name`，账号会话注册、网络请求和匿名身份仍由原有 `AccountStore` 管理；昵称与客户端标识的 Android 带 `Context` 路径不再回退 JNI。

云同步和本地备份的设置文档导出、应用复用 `account_settings_export`、`account_settings_apply`，Android 本地反馈、皮肤库和本地设置仍由宿主写回。

Android 的自动云同步状态、开关、旧状态迁移、脏标记、词库重置和同步轮次优先经 Go Core 的 `cloud_sync` 路由。请求仍由 `RustCloudSync` 组装并保留账号会话、快照队列和宿主写回边界，`SyncSignals` 在带 `Context` 的真实宿主路径上也使用同一条路由；Core 连接失败才回退 JNI，失败 envelope 不重复执行旧入口。无 `Context` 的纯 JVM/设备冒烟辅助入口继续直接调用 JNI，以保持既有测试隔离。

输入法进程中皮肤、简繁输出、键盘布局、输入方案和面板设置的偏好写回统一复用 `save_preferences`。Go Core 返回的业务失败 envelope 继续交给各自的修订号和界面错误处理，连接或协议不可用时才回退 JNI，避免同一次写入重复执行旧宿主。
Android 文本编辑面板的触控板开关读写复用 `load_preferences` 与 `save_preferences`。面板仍在 `preferencesWorker` 上串行读取、按修订号写回并把成功快照交回输入服务，Core 返回业务失败 envelope 时直接沿用原有失败提示，只有连接或协议不可用时才回退 JNI。
设置页带 `Context` 的键盘主题解析复用 `resolve_theme`，自定义皮肤库和种子配色仍由 Android 宿主组合。

Android 设置页的主题目录、内置皮肤预览和账号页皮肤名称读取复用 `theme_catalog`。无上下文的 JVM 预览入口继续使用 JNI，带 `Context` 的原生设置路径优先使用 Go Core，业务失败 envelope 保留为空目录语义，只有连接或协议不可用时才回退 JNI。

翻译设置页的自定义服务请求可构造性检查复用 `custom_translation_http_request`，Core 连接失败时回退 JNI。

五笔查码页的 `wubi_codes` 查询复用 `personal_dictionary_request`，Core 连接失败时回退 JNI。

Android 候选释义的请求描述和响应解析复用 `account_gloss` Go service。网络传输和令牌获取仍由 `BackendTranslationClient` 持有，Core 连接失败时回退 JNI，错误 envelope 直接交给原有账号错误处理。

Android AI 接口地址校验在设置页和键盘配置读取的带 `Context` 路径上优先复用 `ai_endpoint_check`，Go 返回的错误 envelope 直接按无效地址处理，Core 连接失败时回退 JNI；无上下文的策略和 JVM 冒烟入口保持原有 checker。

Android 主进程的流式账号对话和 AI 皮肤生成使用 Core 的 `job.start`、`events.poll`、`job.result` 和 `job.cancel`，增量与完成进度从同一连接交给页面，任务失败 envelope 直接保留原有账号错误处理；Core 连接或协议不可用时回退 JNI。账号会话存储、取消把手和匿名账号策略仍由宿主维护。

Android 用户自定义候选翻译的请求描述与响应解析复用 `custom_translation_http_request`、`niutrans_translation_http_request`、`aliyun_translation`、`tencent_translation_http_request` 以及对应的 Go 解析路由。网络传输、缓存和退避仍由 `UserTranslationClient` 持有，Core 连接失败时回退 JNI。

Android 匿名诊断上报的同意读取、会话开始与结束、队列清理、刷新和系统退出记录在带 `Context` 的路径上优先复用对应 Go telemetry 路由。即将崩溃线程上的最后一条现场记录仍直接写 JNI，崩溃处理器安装、原生现场捕获和系统退出摘要仍由 Android 保留，Core 连接失败时回退 JNI。

Android 本地语音模型安装和取消通过 `CoreJobClient` 使用 Go 的 `voice_local_model_install` 任务及 `voice_local_model_cancel`，把 `phase/done/total` 映射回现有前台服务进度回调。模型目录读取和删除保持已有路由，Core 任务连接不可用时回退 JNI。

Android 资源包安装和取消也通过 `CoreJobClient` 使用 Go 的 `resource_pack_install` 任务及 `resource_pack_cancel`，保留现有前台服务的阶段和进度回调，OCR 安装完成后的只读封存仍由 Android 执行，Core 任务连接不可用时回退 JNI。

Android 阿里云翻译设置页的目录、字段校验和选路在带 `Context` 的路径上优先使用 `aliyun_translation` Go service，连接失败时回退 JNI；无上下文的共享策略入口保持原有行为。

本地语音从用户词库读取热词复用 `voice_hotwords`，热词不可用时继续按原有最佳努力语义返回空列表。

账号访问令牌刷新复用 `account_access_token`，Rust 回退路径仍保留会话存储和错误处理。

九键双拼设置页的内置、自定义和导入表校验复用 `nine_key_shuangpin_layout`，Core 连接失败时回退 JNI。

智能标点的 arm/decide 旁路也进入 Go Core。`core/input/smartpunct` 按共享运行时的代次、前文、候选数、2 秒重复窗口和空格转换规则计算结果，`input_session_smart_punctuation_*` 从当前会话偏好与视图读取开关和组合状态，Android Core 会话不再固定返回 unsupported。

英文补全和纠错查询也复用 Core service 的 `english_completions_request`。Android 继续由宿主提供资源目录与前缀，Go service 调用已注入的 Engine 查询接口，Core 失败时回退原 JNI。

桌面 daemon 和 Android 的 cgo 服务都经 `core/input/dispatch` 注册 RPC，参数解码和返回信封由同一组测试覆盖。Rust 引擎仍执行底层组字和数据库访问。Android 产品的 HostOptions 转换、会话应答投影和设备上的编辑器交互需要各自的行为验收。
Android 云剪贴板的中继/账号选路使用 `cloud_clipboard_source` Go service。路由表把 Android 纳入该纯本地配置查询，端到端加密传输和 AndroidKeyStore 仍由宿主持有，Core 连接失败时回退 JNI。

Android 带 `Context` 的中继打开路径也优先通过 `load_preferences` Go route 读取配置，设备冒烟和无上下文兼容入口继续使用旧读取路径。

Android 键盘的双拼键提示、主题解析和主题目录在收到 Go Core 的失败 envelope 时直接保留失败结果，不重复提交 JNI；只有连接或协议不可用时才回退 JNI。

Android 键盘的朗读文本和生词本写入在 Core 返回完整 envelope 时直接消费成功或失败结果，不把业务失败 envelope 重复提交 JNI；只有连接或协议不可用时才回退 JNI。

Android 开发者页导出诊断包优先复用 `diagnostic_bundle` Go service，诊断目录扫描、脱敏和 zip 写入仍由共享服务完成，Android 只负责目标路径和文件存在性检查，Core 连接失败时回退 JNI。

Android 词库更新页的检查、下载和状态动作在带 `Context` 的路径上优先复用 `personal_dictionary_request` Go service，更新状态展示和宿主排期保持不变，Core 连接失败时回退 JNI。

Android 键盘和翻译设置页的 AI 候选翻译选路在带 `Context` 的路径上优先使用 `ai_endpoint_check`，无上下文的 JVM 与兼容入口继续使用原策略。

Android 在线候选的实际传输校验也在键盘带 `Context` 的路径上复用 `ai_endpoint_check`，避免描述器执行阶段再次直接调用 JNI；无上下文的传输测试入口保持原策略。
