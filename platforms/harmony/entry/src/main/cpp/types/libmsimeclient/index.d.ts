/**
 * Type surface of platforms/harmony/native/client_napi.cpp.
 *
 * Every method takes and returns UTF-8 JSON as an ArkTS string, mirroring the shared C ABI in
 * crates/host-api. Responses carry {"ok":true,"value":...} or {"ok":false,"error":...}; callers parse
 * them rather than relying on exceptions, exactly as the Android NativeClient does.
 */

/** Native ABI revision. The host refuses to run against a version it does not know. */
export const abiVersion: () => number;

/** 离线单字笔画识别，在工作线程上返回标准 `{ok,value:{candidates}}` 封装。 */
export const handwriting: (request: string) => Promise<string>;

/** Capabilities for a named platform, e.g. "harmony". Drives what the shared settings UI renders. */
export const hostCapabilities: (platform: string) => string;

/**
 * Simplified to Traditional through the shared phrase-level OpenCC s2t tables, the conversion the Windows, macOS, Linux and Android hosts use. Unlike the methods around it this answers with the converted text itself rather than a JSON response, and with null for text the C ABI refuses (an embedded NUL), in which case the caller keeps its own text.
 */
export const simplifiedToTraditional: (text: string) => string | null;
/** 通过共享的短语级 OpenCC t2s 表把繁体转换为简体。 */
export const traditionalToSimplified: (text: string) => string | null;

export const loadPreferences: (directory: string) => string;
export const skinCatalog: (directory: string) => string;
/** The global theme picker: `{themes:[{id,title,appearance,preview,candidate,keyboard}],default}` in picker order. */
export const themeCatalog: () => string;
/**
 * `{global_theme,custom_theme?,dark,layout,skins_directory}` in; `{id,source,appearance,candidate,keyboard,candidate_skin}` out. `skins_directory` reads the applied package from disk, so resolve on a theme, appearance or package change and never while drawing.
 */
export const resolveTheme: (request: string) => string;
/**
 * 应用主题选择器：按选择器顺序（`siji`、`chunya`、`xiayin`、`qiushan`、`dongxue`）返回 `{app_themes:[{id,title,season,seasonal,light,dark}],default:"siji"}`。`light` 和 `dark` 是 `{accent,accent_soft,on_accent,background,card,hair,candidate_accent}`；`siji` 的 `season` 为 null、`seasonal` 为 true，并绘制为秋杉，因此目录不随时钟变化。
 */
export const appThemeCatalog: () => string;
/**
 * 输入 `{app_theme,month?,dark}`，其中 `month` 是宿主的本地日历月份（1-12，仅 `siji` 使用；省略时取 UTC 月份）；输出 `{id,season,accent,accent_soft,on_accent,background,card,hair,candidate_accent}`，`season` 为实际绘制的季节，`candidate_accent` 是触屏候选条首选的字色（浅色加深到 WCAG AA，深色等于 `accent`）。纯函数，可以在主线程上运行。
 */
export const resolveAppTheme: (request: string) => string;
/** Staged engine resources in; `{profile,sourceCommit}` from the packaged dictionary manifest out. */
export const dictionaryManifest: (resources: string) => string;
/** 九键双拼方案的表、问题和每个数字键的键面；请求为 `{profile, table?}`。 */
export const nineKeyShuangpinLayout: (request: string) => string;
/** 26 键双拼方案的表、问题和字母键提示；请求为 `{profile, table?}`。 */
export const shuangpinCustomLayout: (request: string) => string;
/** 共享触屏双拼目录和选择事务，不落盘。 */
export const touchShuangpinSettings: (request: string) => string;
/** 计算全拼纠错有效值和单项编辑的字段补丁，不读写文件。 */
export const quanpinAutocorrect: (request: string) => string;
/** JSON resource request; returns a structured response containing contentType and byte values. */
export const skinResource: (request: string) => string;
export const skinToolbarImageLayout: (request: string) => string;
/** JSON stylesheet request; returns a nullable stylesheet in the structured response. */
export const skinToolbarStylesheet: (request: string) => string;
/** `{source,directory}` validates and atomically imports a picked skin folder off the UI thread. */
export const skinImport: (request: string) => Promise<string>;
/** 复制已打开的目录，原生层先复制 fd，后台逐级校验并暂存。 */
export const stageSkinFolder: (sourceFd: number, destinationFd: number) => Promise<boolean>;
/** 皮肤页「制作皮肤」，在工作线程上执行：`{operation:"check",package_id,manifest,files}` 回复扫描会列出的那一项；`{operation:"create",directory,package_id,manifest,files,replace}` 安装并回复 `{id,replaced}`。失败为 `{ok:false,error,detail?}`。 */
export const candidateSkinEditor: (request: string) => Promise<string>;
/**
 * `{directory}` reads the named custom touch-keyboard designs; adding `{action}` applies one change
 * first. Both answer with the whole library. Takes the library's file lock, so call it off the UI
 * thread when the design carries a photo.
 */
export const customSkinLibrary: (request: string) => Promise<string>;
/** `{directory,action:{operation:"finish",id,keep}}` or `{operation:"restore_pending"}`. */
export const keyboardSkinTrial: (request: string) => string;
/**
 * `{file,action:{operation:"load"|"save_reply"|"remove",...}}` over the reply templates the user
 * kept. Every operation answers with the whole library; the keyboard process rereads the same file.
 */
export const communityResourceLibrary: (request: string) => Promise<string>;
export const savePreferences: (
  directory: string,
  expectedRevision: number,
  snapshot: string,
) => string;
export const dictionary: (request: string) => string;
/** `{directory,options}`：只清除本机学习并保存账号屏障，不联网；失败不回退到无屏障清除。 */
export const dictionaryLearningReset: (request: string) => string;
export const updatePreferences: (handle: number, snapshot: string) => string;
/** `{directory,action}`; a `record` action answers `{recorded,milestone}`, where milestone is the commit count just passed while achievements are switched on, else null. */
export const typingStatistics: (request: string) => string;
/** 与 `typingStatistics` 相同的请求和应答，在工作线程上执行；设置应用以这种方式发送 `summary` 和 `record_skin`。 */
export const typingStatisticsAsync: (request: string) => Promise<string>;
/**
 * `{state_root,sound_packs,pack}` in, all paths absolute; the validated files of that sound pack out: `{id,name,license,builtin,mode,sounds:{default,space,enter,backspace,commit,achievement},sequence:{sample,semitones,advance}|null,max_sample_millis,melody_idle_reset_millis}` with absolute paths. Reads the pack from disk: not for the key path.
 */
export const keySoundPack: (request: string) => string;
/**
 * `{state_root,sound_packs,pack}` in, as for `keySoundPack`; the validated tracks of that music pack out: `{id,name,license,tracks,max_track_seconds}`, the tracks as absolute paths in play order. Reads the pack from disk: not for the key path.
 */
export const musicPack: (request: string) => string;
/**
 * The 扩展 page's pack store: `{state_root,sound_packs,action}` in, with `action.operation` one of `catalog`, `import` `{source}` (an absolute path inside this sandbox), `remove` `{kind,id}`, `load_mentions` and `save_mentions` `{entries}`. Answers `{ok,value}` or `{ok:false,error,detail?}`, the error one of the desktop shell's codes and the detail the rule a refused pack or name broke.
 */
export const plugins: (request: string) => string;
/**
 * `plugins` on a worker thread, for an `import`, which extracts or copies up to a music pack's size and validates it before swapping it into place. Resolves with the same answer `plugins` returns; rejects only when the worker produced no answer.
 */
export const pluginsAsync: (request: string) => Promise<string>;
/**
 * 在工作线程上处理键盘的常用语（不带编码）：`{directory,action:{operation:"load"|"add"{text}|"remove"{id}|"replace"{id,text}|"move"{id,index}|"install_pack"{resource}|"remove_pack"{id}}}`，其中 `directory` 是偏好目录的绝对路径。每个操作都以 `{ok,value}` resolve，value 是整个文档 `{phrases:[{id,text,pack}],packs:[{id,name,revision}],skipped?}`；或以 `{ok:false,error}` resolve，error 是某个 `common_phrases_*` 错误码；只有工作线程没有给出应答时才 reject。设置进程和键盘进程在锁下共享该文件。
 */
export const commonPhrases: (request: string) => Promise<string>;
/**
 * The settings page's explicit 修复配置文件 for the absolute preferences `directory`, on a worker thread: a document load refuses, a newer build's included, is copied aside as `preferences.json.corrupt-<time>` and replaced by the settings this schema still accepts over the defaults. Resolves with `{ok,value:{recovered,snapshot,backup_path?,backup_name?,salvaged?}}` or `{ok:false,error}`; a readable or missing document is left untouched (`recovered:false`).
 */
export const repairPreferences: (directory: string) => Promise<string>;
/**
 * Registers the device's anonymous MSIME account under `directory` (an absolute path; `anonymous-account.json` and `anonymous-session.json`) unless a session is already there, on a worker thread. Resolves with `{ok,value}` or `{ok:false,error}`; rejects only when the worker produced no answer.
 */
export const ensureAnonymousAccount: (directory: string) => Promise<string>;
/**
 * `msime_client_ensure_anonymous_account_with_agent` 在工作线程上：`{directory, client_agent?}`，已有会话时只读一次文件、不联网。以 `{ok,value:true}` 或 `{ok:false,error}`（账号错误码）resolve；只有工作线程没有给出应答时才 reject。
 */
export const ensureAnonymousAccountWithAgent: (request: string) => Promise<string>;
/** `msime_client_client_agent`：`{platform, version, device?, system?, edition}` 拼成宿主自报的 User-Agent，纯函数，同步调用。 */
export const clientAgent: (request: string) => string;
/** 昵称草稿的纯计算，直接返回共享 C 接口的成功或失败信封。 */
export const accountName: (request: string) => string;
/**
 * `msime_client_account` 在工作线程上：`{directory, client_agent?, action}`，操作见 C 头文件。会阻塞网络，或要等同一目录上另一次刷新放开 `account-refresh.lock`。
 */
export const account: (request: string) => Promise<string>;
/** 与 `account` 相同的请求，但在自己的线程上跑，给最长阻塞 125 秒的 `chat`，不占工作线程池。 */
export const accountThread: (request: string) => Promise<string>;
/** 目录模式的 `{operation:"status"}`，参数是账号目录的绝对路径本身（不是 JSON）。只读本地会话文件、不联网，同步调用。 */
export const accountStatus: (directory: string) => string;
/** `msime_client_community` 在工作线程上：`{directory, state_root?, action}`。 */
export const community: (request: string) => Promise<string>;
/** `msime_client_cloud_dictionary` 在工作线程上：列表、目录、增删改、导入这些短请求。 */
export const cloudDictionary: (request: string) => Promise<string>;
/** 与 `cloudDictionary` 相同的请求，但在自己的线程上跑，给要下载或上传整份快照、导出词库文件的操作。 */
export const cloudDictionarySnapshot: (request: string) => Promise<string>;
/** `msime_client_account_cloud_clipboard` 在工作线程上：`{directory, device_name?, action}`。 */
export const accountCloudClipboard: (request: string) => Promise<string>;
/** `msime_client_cloud_clipboard_source`：参数是偏好目录的绝对路径本身（不是 JSON），回答 `{ok,value:{source:"account"|"relay",backend?,revision}}`。只读偏好、不联网，同步调用。 */
export const cloudClipboardSource: (directory: string) => string;
/** `msime_client_relay_cloud_clipboard` 在工作线程上：`{preferences_directory, expected_revision?, directory, device_name?, create_identity?, action}`，经偏好里配置的自建中继或 WebDAV 网盘答一个动作。 */
export const relayCloudClipboard: (request: string) => Promise<string>;
/** `msime_client_cloud_clipboard_webdav_probe` 在工作线程上：`{url, username, password, directory?}`，WebDAV 设置的「测试连接」，大约二十个请求。 */
export const cloudClipboardWebDavProbe: (request: string) => Promise<string>;
/** `msime_client_dictionary_sync` 在工作线程上：`{options, directory, device_name?, action}`，「我的词条」经 WebDAV 网盘同步的一个动作。只有设置应用调用，键盘扩展不调。 */
export const dictionarySync: (request: string) => Promise<string>;
/** `msime_client_settings_sync` 的原生设置应用入口，连接读写、设备管理及手动同步在工作线程上执行。 */
export const settingsWebDavSync: (request: string) => Promise<string>;
/** `msime_client_account_harmony_settings_export` 在工作线程上：`{preferences_directory, feedback, schema, cloud?}`，不联网、不读会话。 */
export const harmonySettingsExport: (request: string) => Promise<string>;
/** `msime_client_account_harmony_settings_apply` 在工作线程上：`{preferences_directory, cloud, schema, feedback}`，按读到的修订号比较并交换写回偏好。 */
export const harmonySettingsApply: (request: string) => Promise<string>;
/**
 * `msime_client_ai_skin_generate` 在自己的线程上：`{directory, request_id, prompt}`，最长约 5 分钟。`onProgress` 每完成一张插画在 ArkTS 线程上收到一次已完成的张数（1 到 3）。以 `{ok,value:[三套方案]}` 或 `{ok:false,error}` resolve。
 */
export const aiSkinGenerate: (
  request: string,
  onProgress?: (completed: number) => void,
) => Promise<string>;
/** `msime_client_ai_skin_cancel`：`{request_id}`，立即返回，生成随后以 `ai_skin_cancelled` 结束。 */
export const aiSkinCancel: (request: string) => string;
/**
 * Starts the usage-reporting session at keyboard start: `{directory,platform,version,preferences_directory}` in, `{enabled,crash_record_path?,previous_session_crashed?,crashes?}` out. Closes the previous session (`session_crash` only when it left a crash record), queues crash records and today's `active`, writes the new session marker. With `usage_reporting` off it clears instead. Small files only, no network.
 */
export const telemetryBegin: (request: string) => string;
/** 正常主线程路径以共享层返回的原路径和记录头武装原生采集；空值同步停写。 */
export const telemetryNativeCapture: (path: string, header: string) => boolean;
/** 按需加载的原生库（sherpa-onnx 语音运行库）加载后重建原生崩溃记录器的模块快照，崩溃帧才能对上模块名与 build-id；枚举失败保留旧快照。不联网。 */
export const telemetryNativeRefreshModules: () => void;
/** `{directory,edition?}`：读取并原子确保共享偏好的持续授权代次；不联网。 */
export const telemetryConsent: (request: string) => string;
/** `{directory}`: the keyboard is shutting down normally; queues the `session` event. No network. */
export const telemetryEnd: (request: string) => string;
/** `{directory,message,stack}` from the crash observer: writes the running session's crash record, sent on the next start. No network. */
export const telemetryRecordCrash: (request: string) => string;
/** The same request as `telemetryBegin`; queues today's `active` and sends the queue on a worker thread. Resolves with `{ok,value:{enabled,sent,dropped,remaining,deferred}}`. */
export const telemetryFlush: (request: string) => Promise<string>;
/** `{directory}`: the user just turned usage reporting off; drops the queue, the session marker and crash records. */
export const telemetryClear: (request: string) => string;
/**
 * `{directory,platform,channel?}` in; `{items:[{id,title,body,html,targets,channels,published_at}]}` out on a worker thread, newest first, without dismissed ones. `html` is the Markdown body rendered with raw HTML escaped and only http, https and mailto links kept. Fetched at most once a minute; the cached copy answers otherwise.
 */
export const notices: (request: string) => Promise<string>;
/** `{directory,id}`: remembers that the user dismissed notice `id`. */
export const noticeDismiss: (request: string) => string;
/**
 * 传入 `{platform,current_version,edition?,arch?}`；在工作线程上根据 GitHub 上 `platform` 最新的已发布版本，返回 `{ok,value:{status:"available"|"current",update:{version:{display,parts},release_url,installer_name,installer_sha256,signed}}}` 或 `{ok,value:{status:"none"}}`。最多等网络十秒。
 */
export const updateCheck: (request: string) => Promise<string>;
/**
 * Decodes the WAV sample at `sample` once per semitone and writes each note to `<directory>/note-<index>.wav` at 48 kHz, pitched as a playback rate. Resolves with the files in semitone order; rejects a sample that is not WAV, lasts longer than `maxMillis`, or decodes past its declared length.
 */
export const keySoundRenderNotes: (
  sample: string,
  semitones: number[],
  directory: string,
  maxMillis: number,
) => Promise<string[]>;
/** The statistics master switch under an absolute state directory: 1 on, 0 off or never written, -1 for an invalid directory or unreadable document. */
export const typingStatisticsEnabled: (directory: string) => number;
export const vocabularyReview: (request: string) => Promise<string>;
/** 「加入生词本」：msime_client_personal_wordbook_add，在工作线程上执行。 */
export const personalWordbookAdd: (request: string) => Promise<string>;
/** 设置应用导入键盘发布的生词本：msime_client_personal_wordbook_merge，请求里是文件路径，同步执行（共享沙箱的导入本来就在主线程上同步进行）。 */
export const personalWordbookMerge: (request: string) => string;
/** 「朗读」要读的英文：msime_client_read_aloud_text，请求是 {candidate,gloss?}，应答的 value 是要读的文字或 null。纯函数，同步执行。 */
export const readAloudText: (request: string) => string;
/** 键盘清走设置应用已经并过的词：msime_client_personal_wordbook_drain，请求里是文件路径，同步执行（在键盘获得焦点时的共享沙箱同步里）。 */
export const personalWordbookDrain: (request: string) => string;
/** Locked mobile history operations; every mutation answers with the latest complete entry list. */
export const mobileClipboardHistory: (request: string) => string;
export const emojiCatalog: (query: string, resources: string) => string;
export const candidateGlosses: (request: string, resources: string) => string;
/** 英文候选或英文释义首个词组的离线音标（`msime_client_pronunciation_request`）：请求为 `{generation,items:[{text,language:"en"}]}`，读 resources 旁的 `pronunciations/en-phonetic.db`，没装时回答空列表。同步查本机表，不联网。 */
export const candidatePronunciations: (request: string, resources: string) => string;
/** Close the calling thread's cached candidate-gloss databases and drop its parsed custom translations; the next query reopens them. Call on the thread that queries glosses (the UI thread). */
export const releaseGlossCaches: () => void;
/** `{prefix,limit}` against the packaged English dictionary; no session, safe off the UI thread. */
export const englishCompletions: (request: string, resources: string) => string;
/** Clear the session's Engine candidate cache and refresh its view. */
export const resetCache: (handle: number) => string;
/** 停顿重排（`msime_client_start_settled_rerank`）：会话选项写了 `pause_rerank` 且这台设备跑不进逐键预算时，带着整句联想「增强」的模型重解当前组字的一片。回 `{status:'done'|'continue'|'pending', token?, moved?, current?, view?}`；`continue` 时先让排队的输入走，没有新按键再调。收到 `view` 就更新候选身份，即使 `moved` 为假。必须在会话线程（UI 线程）调用。 */
export const startSettledRerank: (handle: number) => string;
/** 轮询后台评分；新按键或失焦后以 `accept=false` 轮询到结束，只归还模型、不发布旧候选。句柄销毁后不再轮询。 */
export const pollSettledRerank: (handle: number, token: number, accept: boolean) => string;
export const translationGlossSave: (request: string, userData: string) => string;
export const translationPlan: (request: string) => string;
/** Google 登录的回环判定（`msime_client_google_loopback`）：operation 为 target、plan 或 reply，请求与返回值见头文件。设置应用自己监听 127.0.0.1、打开浏览器、经系统 HTTPS 栈申请 challenge 和提交授权码。 */
export const googleLoopback: (request: string) => string;
export const tencentTranslationHttpRequest: (request: string) => string;
export const niuTransTranslationHttpRequest: (request: string) => string;
export const customTranslationHttpRequest: (request: string) => string;
export const aiTranslationHttpRequest: (request: string) => string;
export const parseTencentTranslationResponse: (body: string, expected: number) => string;
export const parseNiuTransTranslationResponse: (body: string) => string;
export const parseCustomTranslationResponse: (body: string) => string;
export const parseAiTranslationResponse: (body: string) => string;
export const translationQuery: (handle: number) => string;
export const onlineQuery: (handle: number) => string;
export const cloudRequestUrl: (query: string) => string;
/** AI 辅助接口地址的检查，规则在 Rust：成功时 value 是 `{origin,problem,hint}`，origin 是 `ai_assistant.tokens` 里存 Token 的来源键（不能用时为 null），problem 是 null、`invalid` 或 `cleartext_public`。不做 I/O。 */
export const aiEndpointCheck: (endpoint: string) => string;
export const aiRequestForQuery: (handle: number, query: string) => string;
export const aiHttpRequest: (request: string) => string;
export const parseAiResponse: (body: string, limit: number) => string;
export const aiCandidateProtocol: (request: string) => string;
export const applyCloudResponse: (handle: number, query: string, body: string) => string;
export const applyOnlineCandidates: (
  handle: number,
  query: string,
  candidates: string,
  source: number,
) => string;
/** `msime_client_resolve_online_candidates`：AI 回答为空、失败或被拒时调用（source 只认 1）。共享内核已经不放 AI 占位行，这个调用答 applied:false、不改候选列表；调用和接口留着不变。应答 `{ok, value: {applied, view}}`。 */
export const resolveOnlineCandidates: (handle: number, query: string, source: number) => string;
export const personalDictionarySync: (options: string) => string;
/** 同一个排空放在工作线程上，给设置应用排空它自己的队列用：API 12 起键盘读的是自己沙箱里的队列，设置应用排进去的词只能由设置应用写进它的词库，再经「我的词条」交换到键盘。 */
export const personalDictionarySyncAsync: (options: string) => Promise<string>;
/**
 * `{options,action}` against the queued personal dictionary rather than the Engine.
 *
 * The Engine route needs the maintenance lock and so needs the keyboard not to hold a session;
 * this one writes a queue the keyboard drains at its next session start. Used for importing a
 * file, where "maintenance busy" is not an answer to "add these words".
 */
export const personalDictionaryRequest: (request: string) => string;
/**
 * `{options,action}` against the named dictionaries under `<preferences_directory>/DictionaryCollections`: `action.operation` is `load`, `create`, `rename`, `delete`, `set_enabled`, `add_words`, `remove_words`, `import`, `install_community`, `queue_words`, `flush` or `third_party_matches`. Answers `{ok,value}` with the collections view, or `{ok:false,error}` with a stable code. Synchronous; the keyboard uses it only for the small `flush` after each personal-dictionary drain.
 */
export const dictionaryCollections: (request: string) => string;
/** The same request on a worker thread, for the settings page: an import parses up to 16 MiB and every operation rewrites files under a lock. */
export const dictionaryCollectionsAsync: (request: string) => Promise<string>;
/** `{bytes_base64}` of a Sogou cell dictionary (`.scel`) answered as `{ok,value:{name,category,entries,text}}`, where `text` is the standard TSV the desktop form then imports, or `{ok:false,error}` with a `dictionary_scel_*` code. Pure, on a worker thread. */
export const dictionaryScelTextAsync: (request: string) => Promise<string>;
/** `msime_client_user_words_mirror`：设置应用和键盘之间交换「我的词条」，请求 `{operation:"sync"|"publish", side, options, directory, theirs?, publish?, max_changes?}`，应答 `{ok, value:{captured, applied, rejected, deferred, held_deletions, words, theirs, published}}` 或 `{ok:false, error}`（`user_words_*`）。同步版只给键盘在建会话之前用。 */
export const userWordsMirror: (request: string) => string;
/** 同一个请求放在工作线程上：设置应用的 `sync` 和键盘失去焦点时的 `publish`。 */
export const userWordsMirrorAsync: (request: string) => Promise<string>;
export const prepareHost: (options: string) => string;

export const snapshotVersion: (options: string) => string;
export const snapshotInspect: (file: string) => string;
export const snapshotQueue: (request: string) => string;
/** Revalidates and streams a private snapshot from a native worker thread. */
export const snapshotRestore: (request: string, file: string) => Promise<string>;
export const snapshotPrepare: (request: string, file: string) => string;
export const snapshotDiscard: (handle: number) => string;
export const snapshotActivate: (handle: number, expected: string) => string;

export const create: (options: string) => string;
export const destroy: (handle: number) => string;
export const focus: (handle: number, focused: boolean) => string;
export const setNineKeyMode: (handle: number, enabled: boolean) => string;
/** 换引擎的组码网格：0 关，1 九键，2 全拼 14 键；只在组字结束后调用，答复的 value 是 View，`key_grid` 是权威状态。 */
export const setKeyGrid: (handle: number, grid: number) => string;
export const setEnglishMode: (handle: number, enabled: boolean) => string;
/** Whether ASCII is committed as its fullwidth twin, which Ctrl+Shift+F toggles. */
export const setCharacterWidth: (handle: number, fullwidth: boolean) => string;
/** `msime_client_set_private_session`：把会话标记为私密（隐私模式），`host-api` 因此不再为它统计候选位置。学习本身仍跟随会话的 `learning` 偏好。应答 `{ok, value: enabled}`。 */
export const setPrivateSession: (handle: number, enabled: boolean) => string;

export const character: (handle: number, ascii: number, shift: boolean) => string;
/** `msime_client_set_key_geometry`：触屏 26 键双拼的键位几何，`geometry` 是 `{"id":u32,"keys":[[cx,cy,w,h] x 26，按 a..z],"semicolon":[cx,cy,w,h] 或 null,"duplicates":[["g",cx,cy,w,h],...]}`（不超过 16384 字节，拒绝未知键）。只在布局变了时调用；空串或 id 为 0 清除。答复的 value 是 View；`ok` 为假时整份被拒，原几何不变。 */
export const setKeyGeometry: (handle: number, geometry: string) => string;
/** `msime_client_touch_character`：带按下点的一键，只给 26 键双拼的字母键和微软双拼的 `;`。`geometry` 是已注册几何的 id，`x`、`y` 与几何同一坐标系。代次不符、坐标不是有限数或当前不是 26 键双拼时与 `character` 逐字节相同；答复同 `character`。 */
export const touchCharacter: (
  handle: number,
  ascii: number,
  shift: boolean,
  geometry: number,
  x: number,
  y: number,
) => string;
/** `msime_client_grid_key`：14 键的一键，送这一组的首字母（ASCII 码）；答复同 `character`。不在 14 键下、26 键正在组字、专用英文或本地模式时 `handled` 为假，会话不变。 */
export const gridKey: (handle: number, letter: number) => string;
/**
 * `msime_client_glide` 接收一笔滑行：`keys` 是 26 个字母中心，`key_width` 和 `key_height` 是键宽高，`points` 是 2 至 1024 个 `[x,y,ms]`。粤语双拼额外传入 `semicolon: [x,y]`。请求限 65536 字节。回复与 `character` 一致，`handled` 为假时丢弃整笔，宿主不再补发经过的按键。
 */
export const glide: (handle: number, request: string) => string;
export const punctuationWithContext: (handle: number, ascii: number, preceding: number) => string;
/** 确认双击间隔及原空格前的字符后，返回替换文本或 null。 */
export const doubleSpacePeriod: (elapsed: number, preceding: number, english: boolean) => string;
export const balancePairedPunctuationAfterAutoClose: (handle: number, opening: number) => string;
export const command: (handle: number, command: number) => string;
/**
 * `msime_client_typing_effect`: count one key or commit into the session's combo and answer what to draw, packed into one integer. `event` bits 0-7 are 0 any other key, 1 space, 2 enter, 3 backspace, 4 commit, 5 a delete by another route; 0x100 marks an auto-repeat, 0x200 keeps the tier-up sound quiet. The answer's bits 0-15 are the combo count, bit 16 a tier-up, bits 17-19 the style (0 off, 1 flash, 2 sparks, 3 power mode) and bit 20 a tier-up sound this host plays itself; `TypingEffectPolicy.decode` unpacks it. 0 while the effect and the combo counter are both off. No disk, no allocation: safe on the key path.
 */
export const typingEffect: (handle: number, event: number) => number;
/**
 * `msime_client_typing_effect_settings`: the session's resolved typing effect, `{ok, value: {pack, issue, style, intensity, colors, duration_ms, particles, combo_counter}}`. With an effect pack selected its parameters replace the preference values; a pack that does not load answers style off with `issue` saying why. Read it after the preferences change or a field gains focus, not per key.
 */
export const typingEffectSettings: (handle: number) => string;

export const select: (handle: number, generation: number, index: number) => string;
export const selectChecked: (
  handle: number, generation: number, index: number, text: string, source: number,
) => string;
export const selectEdge: (
  handle: number,
  generation: number,
  index: number,
  edge: number,
) => string;
export const selectAnyCandidate: (handle: number, generation: number, index: number) => string;
export const selectAnyCandidateChecked: (
  handle: number, generation: number, index: number, text: string, source: number,
) => string;
export const pinCandidate: (handle: number, generation: number, index: number) => string;
export const fixCandidatePosition: (
  handle: number,
  generation: number,
  index: number,
  position: number,
) => string;
export const clearCandidatePosition: (handle: number, generation: number, index: number) => string;
export const removeCandidate: (handle: number, generation: number, index: number) => string;
export const chooseNineKeySpelling: (handle: number, generation: number, index: number) => string;
/** 九宫格候选筛选：只留单字，并按首字笔顺前缀（`hspnz`，<=64 字节，空串不按笔画）筛选；答复同其他输入调用。 */
export const setNineKeyFilter: (
  handle: number,
  singleCharacter: boolean,
  strokes: string,
) => string;

export const view: (handle: number) => string;
export const allCandidates: (handle: number) => string;
export const applyTranslations: (
  handle: number,
  generation: number,
  translations: string,
) => string;
/** Start/cancel the shared voice generation used to reject stale asynchronous recognition. */
export const voiceStart: (handle: number) => string;
export const voiceCancel: (handle: number) => string;
export const voiceApply: (handle: number, generation: number, text: string) => string;
/** The user's own pinyin words as recognizer hotwords. Reads the dictionary store on a native worker thread. */
export const voiceHotwords: (request: string) => Promise<string>;
export const voiceHotwordCorrect: (request: string) => string;
/** `{text, kind}` -> `{text}`：本地模型最终文本里的汉字数字改写成数字，只改写不自带 ITN 的 kind，其他原样返回。 */
export const voiceNormalizeNumbers: (request: string) => string;
/** `{text, mode}` -> `{text}`：按共享语音标点偏好处理最终识别结果。 */
export const voicePunctuation: (request: string) => string;
export const voiceLocalModels: (request: string) => string;
/** Downloads and installs one catalog model on a native worker thread; `progress` receives each `{id,stage,downloaded,total}` document on the JS thread. */
export const voiceLocalModelInstall: (
  request: string,
  progress?: (document: string) => void,
) => Promise<string>;
export const voiceLocalModelCancel: (request: string) => string;
export const voiceLocalModelRemove: (request: string) => Promise<string>;
export const resourcePacks: (request: string) => string;
export const resourcePackInstall: (
  request: string,
  progress?: (document: string) => void,
) => Promise<string>;
/** 在工作线程按锁校验旧文件并改名收编，不复制资源。 */
export const resourcePackAdopt: (request: string) => Promise<string>;
export const resourcePackCancel: (pack: string) => void;
export const resourcePackRemove: (request: string) => string;

export interface DoubaoFrameResult {
  last: boolean;
  payload: string;
}

/** Native gzip framing keeps the ArkTS WebSocket adapter free of credential or transcript logging. */
export const doubaoEncodeFrame: (
  messageType: number,
  flags: number,
  sequence: number,
  payload: ArrayBuffer,
) => ArrayBuffer;
export const doubaoDecodeFrame: (frame: ArrayBuffer) => DoubaoFrameResult | null;
/** `doubaoDecodeFrame` 返回 null 时用它读错误帧；返回共享解帧的 JSON 应答，由 DoubaoErrorPolicy 解读。 */
export const doubaoDecodeError: (frame: ArrayBuffer) => string;

/** 自定义双拼编辑、导入和选择的共享事务。 */
export const customShuangpinSettings: (request: string) => string;
