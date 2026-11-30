//! Versioned, thread-confined C interface for native IME hosts.
//! A handle registry rejects stale and wrong-thread handles without dereferencing them.

// The workspace denies unsafe code; this crate is the C ABI native hosts link against, so every handle,
// pointer and string it accepts crosses a boundary the compiler cannot check.
// The exemption is stated here rather than left implicit by opting out of
// the workspace lint table, which would also silently drop every other lint
// the workspace adds later.
#![allow(unsafe_code)]

// 过渡期从同一份宿主库导出引擎 ABI，避免设置进程加载两份引擎。
use msime_engine_capi as _;

use msime_client_core::edition::Edition;
use msime_client_core::host_surface::{HostCapabilities, HostPlatform, SurfaceRoute};
use msime_client_providers::ai::AiSuggestionRequest;
use msime_client_services::dictionary::access::DictionaryAccess;
/// 按用户的设置打一串键看候选，给 `msime-mcp candidates` 用。
pub mod candidate_preview;
pub mod clipboard_history;
pub mod cloud_clipboard;
pub mod cloud_dictionary;
pub mod mcp_clients;
pub mod settings_dictionary;
pub mod system_fonts;
use msime_client_core::preferences::{
    InputScheme, NineKeyShuangpinProfile, Preferences, PreferencesSnapshot, PreferencesStore,
    ShuangpinCustomProfile,
};
// 测试经 `use super::*` 引用这些类型；使用它们的运行时代码已迁到 engine-runtime。
#[cfg(test)]
use msime_client_core::preferences::{
    CantoneseInputMethod, KoreanLayout, KoreanPreferences, MultilingualLanguage, ShuangpinProfile,
    TouchKeyboardLayout, TouchKeyboardScheme, TouchShuangpinLayout, TouchWubiLayout,
    VietnameseInputMethod, VietnamesePreferences, VietnameseToneStyle,
};
use msime_client_core::resources::{ResourceSet, ResourceStore, VerifiedMarker};
use msime_client_providers::resource_packs::{self, ResourcePack};
use msime_client_providers::voice::doubao_frame::{
    audio_frame, decode_error_code, decode_json_frame, start_frame,
};
use msime_client_services::typing_statistics::{
    CommitEfficiency, TypingSource, TypingStatisticsStore, RANKS,
};
use msime_engine::host::{
    check_nine_key_shuangpin_table, nine_key_shuangpin_builtin_table,
    nine_key_shuangpin_table_key_hints, release_gloss_caches, Command, EngineOptions,
};
use msime_engine::{
    release_idle_personal_models, release_japanese_dictionary_cache,
    validate_nine_key_shuangpin_table, CandidateEdge, NineKeyShuangpinKeyHint, SchemeSet,
    SchemeType,
};
#[cfg(test)]
use msime_engine::{ShuangpinCustomProfileError, ShuangpinCustomTablePart, TextConversion};
use msime_engine_runtime::rerank::session::SessionRerankOptions;
use msime_engine_runtime::rerank::RerankLocations;
use msime_engine_runtime::session::host::SessionHost;
use msime_engine_runtime::session::online::SessionAiCredential;
use msime_engine_runtime::session::state::InputSession;
#[cfg(test)]
use msime_engine_runtime::session::statistics::selected_position;
use msime_engine_runtime::session::statistics::{
    spelling_keys, StatisticsHost, COUNTS_COMMIT_EFFICIENCY,
};
#[cfg(unix)]
use msime_input_runtime::TranslationQuery;
#[cfg(unix)]
use msime_input_runtime::UnixSocketProvider;
use msime_input_runtime::{
    Action, CandidateId, GlideKeyboard, GlidePoint, OnlineQuery, Runtime, TranslationService,
};
#[cfg(test)]
use msime_input_runtime::{CharacterWidth, KeyGrid, Transition};
use msime_input_runtime::{EmojiPanelQuery, HandwritingQuery};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::cell::RefCell;
use std::collections::HashMap;
use std::ffi::{c_char, CString};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};
// Only the Unix socket streaming entry point takes raw callback context.
#[cfg(unix)]
use std::ffi::c_void;
use std::panic::{catch_unwind, AssertUnwindSafe};
/// `msime_client_account` 在 #8201 新增的操作。
mod account_ops;
mod bounded_file;
mod chinese_english_spacing;
/// 多分类自动云同步的驱动；C 入口在 `ffi::cloud_sync`。与 `cloud_dictionary` 一样和 C 入口模块同名，所以公开，免得遮住 `ffi` 的同名模块。
pub mod cloud_sync;
mod dictionary;
/// 「我的词条」经 WebDAV 网盘同步的宿主入口，见 `msime_client_dictionary_sync`。公开 [`dictionary_webdav::request_json`]，给直接链接这个 crate 的 Tauri 设置应用用，免得它绕一圈 C ABI。
pub mod dictionary_webdav;
/// 同一台设备上两个各有一份个人词库的进程之间交换「我的词条」，见 `msime_client_user_words_mirror`。
mod user_words_mirror;
// The exports live in `ffi`, but Rust consumers - this crate's own tests and
// examples, and anything linking the rlib - have always reached them at the
// crate root. Re-exported so moving the file changes no caller.
/// Largest preference document a host may hand to the C ABI, in bytes.
///
/// A valid document carries the custom touch-keyboard skin, whose photo alone may be 682,668 base64 characters; at the 16 KiB every other buffer uses, a document holding a photo could never be written back, which failed every later preference write from that host.
pub(crate) const PREFERENCES_DOCUMENT_LIMIT: usize = 1 << 20;
/// Largest serialized HostOptions document accepted by native entry points.
/// Preferences may carry a base64 custom keyboard photo, so the old 16 KiB
/// ABI limit rejected valid saved preferences before a session could start.
pub(crate) const HOST_OPTIONS_DOCUMENT_LIMIT: usize = PREFERENCES_DOCUMENT_LIMIT;
/// Largest dictionary-management request: one HostOptions document plus the
/// bounded personal-dictionary import payload and a small amount of framing.
pub(crate) const DICTIONARY_REQUEST_LIMIT: usize = HOST_OPTIONS_DOCUMENT_LIMIT + 1_200_000;

pub(crate) fn valid_sha256(value: &str) -> bool {
    msime_client_core::is_ascii_hex(value, 64)
}

pub(crate) fn valid_uuid_string(value: &str) -> bool {
    value.len() == 36
        && value.bytes().enumerate().all(|(index, byte)| {
            if matches!(index, 8 | 13 | 18 | 23) {
                byte == b'-'
            } else {
                byte.is_ascii_hexdigit()
            }
        })
}

mod ffi;
pub use ffi::*;
pub mod dispatch;
pub mod local_session;

mod doubao_auth;
#[cfg(not(any(target_os = "android", target_env = "ohos")))]
mod handwriting_cells;
pub use doubao_auth::msime_client_doubao_auth_headers;
mod learned_translation;
mod niutrans_translation;
mod pronunciation;
mod supplementary_glosses;
mod tencent_translation;
mod word_breakdown;
pub use dictionary::{
    dictionary_request_json, dictionary_words, edit_dictionary_word, edit_user_quick_phrase,
    import_dictionary_words, lookup_candidates, msime_client_dictionary,
    msime_client_dictionary_import_entries, msime_client_dictionary_scel_text,
    msime_client_dictionary_validate, msime_client_personal_dictionary_request,
    msime_client_personal_dictionary_sync, personal_dictionary_request_json, scel_text_json,
    user_quick_phrases, CandidateOrigin, DictionaryOptions, LookupCandidate, LookupScheme, NewWord,
    QuickPhrase, QuickPhraseEdit, QuickPhrasePage, Word, WordEdit, WordImport, WordKind, WordPage,
};
mod diagnostics;
pub use diagnostics::{msime_client_set_diagnostic_sink, DiagnosticSink};
mod dictionary_snapshot;
mod dictionary_updates;
mod key_sound;
// 生命周期核心；`pub` 是为了让集成测试（零分配断言）直接调用纯推导函数。
pub mod lifecycle;
mod plugin_tables;
// 对共享状态目录没有写权限的宿主怎么准备运行时（iOS 键盘没有完全访问，#10945）。
mod read_only_state;
// 脚本插件：进程开关、每会话的实例和进程级的模块缓存、熔断。移动端是空壳。
mod scripts;
mod typing_preferences;
mod voice_capture;
pub use dictionary_snapshot::{
    inspect_snapshot_json, msime_client_snapshot_discard, msime_client_snapshot_inspect,
    msime_client_snapshot_prepare, msime_client_snapshot_queue, msime_client_snapshot_restore,
    msime_client_snapshot_version, snapshot_queue_json,
};

// 偏好到 EngineOptions 的换算在 engine-runtime；这里接回会话、`ffi` 和测试按名字用的那些项，路径解析和插件表留在本库。
pub use msime_engine_runtime::session::options::nine_key_shuangpin_kind;
use msime_engine_runtime::session::options::{
    self as session_options, engine_nine_key_shuangpin_table, host_ai_candidate_limit, scheme_code,
    EnginePaths, LanguageDictionaries, OptionInputs,
};
#[cfg(test)]
use msime_engine_runtime::session::options::{
    engine_shuangpin_custom_table, shuangpin_helpcode_modes, CARET_EDIT_SUFFIX_HOST,
    TOUCH_KEYBOARD_HOST,
};
use typing_preferences::{edition_typing, typing_preferences};

/// Capture endpoint identities paired with labels. Neither belongs in logs.
pub fn voice_capture_devices() -> Vec<(String, String)> {
    voice_capture::capture_devices()
}

/// A device listing as the shared settings page's 「可用录音设备」 reads it: `[{backend, id, label}]` in listing order, `backend` the value `voice_input.capture_backend` takes when the user picks the device and `id` the one `voice_input.capture_device` takes. The Tauri settings shell (Windows and macOS) and `msime_client_voice_capture_devices` both shape their listing here.
pub fn voice_capture_device_values(backend: &str, devices: Vec<(String, String)>) -> Vec<Value> {
    devices
        .into_iter()
        .map(|(id, label)| json!({"backend": backend, "id": id, "label": label}))
        .collect()
}

/// Capture bounded mono 16 kHz PCM for a platform host.
pub fn voice_capture_pcm(milliseconds: u32) -> Result<Vec<f32>, &'static str> {
    if !(1..=60_000).contains(&milliseconds) {
        return Err("invalid voice capture duration");
    }
    let samples = voice_capture::capture_audio(milliseconds);
    if samples.is_empty() {
        return Err("voice capture unavailable");
    }
    Ok(samples)
}

/// Run the optional offline Engine handwriting recognizer for a panel host. The caller must provide a trusted absolute model path. The shared panel uses a 420 by 420 canvas, which is also the coordinate space passed to the Engine. This path needs no provider socket, so every host can use it.
pub fn handwriting_local_candidates(
    model_path: &str,
    query: &HandwritingQuery,
) -> Result<Vec<String>, &'static str> {
    if !std::path::Path::new(model_path).is_absolute() {
        return Err("model path must be absolute");
    }
    engine_handwriting_candidates(model_path, query, 420.0, 420.0)
}

#[cfg(not(any(target_os = "android", target_env = "ohos")))]
fn engine_handwriting_candidates(
    model_path: &str,
    query: &HandwritingQuery,
    width: f32,
    height: f32,
) -> Result<Vec<String>, &'static str> {
    let mut strokes = Vec::with_capacity(query.strokes.len());
    strokes.extend(query.strokes.iter().map(|stroke| {
        let mut points = Vec::with_capacity(stroke.len());
        points.extend(stroke.iter().map(|point| (point.x, point.y)));
        points
    }));
    let recognize = |strokes: &[Vec<(f32, f32)>]| {
        msime_engine::handwriting_recognize(model_path, strokes, width, height)
            .map_err(|_| "local handwriting recognizer unavailable")
    };
    // The Engine classifies one character per call and normalises each call's own bounding box, so a written line is split into character cells and each cell is classified on its own, as the Windows Ink recognizer segments a line into a multi-character candidate.
    let cells = handwriting_cells::segment_handwriting_cells(&strokes);
    if cells.len() < 2 {
        return recognize(&strokes);
    }
    let mut per_cell = Vec::with_capacity(cells.len());
    for cell in &cells {
        let mut cell_strokes = Vec::with_capacity(cell.len());
        cell_strokes.extend(cell.iter().map(|&index| strokes[index].clone()));
        per_cell.push(recognize(&cell_strokes)?);
    }
    let combined = handwriting_cells::combine_cell_candidates(per_cell);
    if combined.is_empty() {
        return recognize(&strokes);
    }
    Ok(combined)
}

#[cfg(any(target_os = "android", target_env = "ohos"))]
fn engine_handwriting_candidates(
    _model_path: &str,
    _query: &HandwritingQuery,
    _width: f32,
    _height: f32,
) -> Result<Vec<String>, &'static str> {
    // 共享桌面面板入口在移动端禁用；Android 注入 ML Kit，鸿蒙原生手写板通过 msime_client_handwriting 调用引擎的单字识别器。
    Err("local handwriting recognizer unavailable")
}

thread_local! {
    static SESSIONS: RefCell<HashMap<u64, HostSession>> = RefCell::new(HashMap::new());
}

/// 一个宿主会话：engine-runtime 的每键状态 [`InputSession`]（`input`，生命周期状态也在它上面），加上只有宿主才有的东西：完整偏好、插件表、音效、统计和租约。
///
/// `input` 声明在最前面，Engine 先于租约放手。完整的 `applied` 和 `requested` 仍留在这里：服务步骤、`preferences_response` 和 [`session_preferences_differ`] 要读打字子集以外的字段；`input` 里的打字子集每次换时都经 [`SessionHost`] 跟着它换。
struct HostSession {
    input: InputSession,
    applied: Preferences,
    requested: Option<PreferencesSnapshot>,
    /// 只用来看候选的会话（`ffi::session::SessionUse::Preview`）：在任何平台上都不记选词位置和上屏效率。
    preview: bool,
    /// 宿主在会话选项里写了 `selection_statistics: false`：选词由另一个会话记，这个会话不记选词位置和上屏效率。
    statistics_recorded_elsewhere: bool,
    /// Committing candidate selections counted but not yet written to typing statistics, indexed by one-based position minus one, with every position past a page in the last slot. See `SELECTION_BATCH`.
    pending_selections: [u64; RANKS + 1],
    /// 还没写进打字统计的上屏，和 `pending_selections` 一起写。只在 engine-runtime 的 [`COUNTS_COMMIT_EFFICIENCY`] 时计；读音在写入时于后台线程查，不在输入线程上查。
    pending_efficiency: Vec<EfficiencyCandidate>,
    /// 本进程所知的打字统计开关（`TypingStatisticsStore::known_enabled`），每次交出选词时更新；`None` 是本进程还没读过统计文件，下次要计效率时再问。统计关闭时效率一项都不查。
    statistics_enabled: Option<bool>,
    /// Where this session's plugin packs, command tables and name list are read from.
    plugin_roots: key_sound::PluginRoots,
    /// The key sound, melody, commit, achievement and music settings of the newest preferences, which take effect at once rather than waiting for the composition to end: none of them is Engine state.
    sound: key_sound::SessionSound,
    /// The command-table and name-list files `options` was filled from.
    plugin_tables: plugin_tables::PluginTables,
    /// 按需下载资源包所在的状态目录（HostOptions 的 `preferences_directory`），不是绝对路径时为空。
    state_root: Option<PathBuf>,
    /// HostOptions 记录的 `language_dictionaries` 目录：资源包里没有某个词库时退回这里的那份。
    recorded_language_dictionaries: Option<PathBuf>,
    /// 测试挂在生命周期上的消费者（记录事件或故意 panic），和内置消费者一起交给 `input.lifecycle`，见 `lifecycle::HostFeedback`。
    #[cfg(test)]
    lifecycle_probe: Option<lifecycle::Probe>,
    // Declared after input so the Engine is dropped before releasing access.
    /// 只读宿主在只读布局下（词库就是随包资源，没有谁维护）不取租约，为 `None`；其余会话都持着。
    _dictionary_access: Option<DictionaryAccess>,
    /// 资源是下载的词库代次时占用它，设置宿主回收旧版本时不会删掉会话还在读的目录；同样放在 input 之后，Engine 先关掉文件再放手。
    _generation_lease: Option<msime_client_providers::dictionary_updates::GenerationLease>,
}

/// Transitional: host-api code and tests still reach the per-key fields and methods as `session.runtime`, `session.options`, `session.punctuation_context(..)`, `session.lifecycle_begin(..)` and so on. The dispatch body and the lifecycle wiring are `InputSession` methods since P1C-24; this goes once the C entry points that still read per-key state through a `HostSession` are gone. Code that borrows an `input` field together with a host field in one expression names `session.input` explicitly.
impl std::ops::Deref for HostSession {
    type Target = InputSession;
    fn deref(&self) -> &InputSession {
        &self.input
    }
}

impl std::ops::DerefMut for HostSession {
    fn deref_mut(&mut self) -> &mut InputSession {
        &mut self.input
    }
}

/// 会话在 engine-runtime 里应用偏好时交回宿主的那一半：[`HostSession`] 里除 `input` 以外这些步骤要读写的字段的借用，见 [`SessionHost`]。
struct SessionSteps<'a> {
    applied: &'a mut Preferences,
    requested: &'a mut Option<PreferencesSnapshot>,
    /// `update` 收到、还没记成 `requested` 的快照，由 [`SessionHost::requested_replaced`] 记下。
    incoming: Option<PreferencesSnapshot>,
    preview: bool,
    plugin_roots: &'a key_sound::PluginRoots,
    sound: &'a mut key_sound::SessionSound,
    plugin_tables: &'a mut plugin_tables::PluginTables,
    /// [`SessionHost::stamp_plugin_tables`] 打好、等新 Engine 换上后记下的戳。
    stamped_plugin_tables: Option<plugin_tables::PluginTables>,
    state_root: Option<&'a Path>,
    /// 派发里记打字统计的那几个字段，见 [`StatisticsHost`]。
    statistics: Statistics<'a>,
    /// 测试挂在生命周期上的消费者，派发时和内置消费者一起交出去。
    #[cfg(test)]
    probe: &'a mut Option<lifecycle::Probe>,
}

impl SessionSteps<'_> {
    /// 这次要应用的完整偏好：请求过的那份，没有时是已应用的那份，与 `InputSession::apply_pending` 选打字子集的办法相同。
    fn preferences(&self) -> &Preferences {
        self.requested
            .as_ref()
            .map(|snapshot| &snapshot.preferences)
            .unwrap_or(self.applied)
    }
}

impl SessionHost for SessionSteps<'_> {
    fn dictionaries(&self, options: &EngineOptions) -> LanguageDictionaries {
        LanguageDictionaries::of_options(options)
    }

    fn collocation_model(
        &self,
        preferences: &msime_client_core::preferences::SentenceAssociationPreferences,
    ) -> PathBuf {
        collocation_model(preferences, self.state_root)
    }

    fn stamp_plugin_tables(&mut self, options: &mut EngineOptions) {
        let plugin_root = self.plugin_roots.installed.as_deref();
        let plugin_tables = plugin_tables::PluginTables::stamp(
            plugin_root,
            self.plugin_roots.builtin_packs.as_deref(),
            options,
            &self.preferences().plugins,
        );
        plugin_tables.fill(self.plugin_tables, plugin_root, options);
        self.stamped_plugin_tables = Some(plugin_tables);
    }

    fn commit_plugin_tables(&mut self) {
        if let Some(plugin_tables) = self.stamped_plugin_tables.take() {
            *self.plugin_tables = plugin_tables;
        }
    }

    fn preferences_applied(&mut self) {
        if let Some(snapshot) = self.requested.as_ref() {
            *self.applied = snapshot.preferences.clone();
        }
    }

    fn sound_packs(&self) -> Option<&Path> {
        self.plugin_roots.builtin_sounds.as_deref()
    }

    fn state_root(&self) -> Option<&Path> {
        self.state_root
    }

    fn report_settled_model(&self, session: &InputSession) {
        if self.preview || !session.runtime.settled_rerank_enabled() {
            return;
        }
        report_settled_model(
            &session.options.resources,
            self.state_root,
            session.rerank.settled_model.as_deref(),
            session.rerank.settled_model_attached,
        );
    }

    fn cancel_local_translation(&mut self) {
        let previous_preferences = self
            .requested
            .as_ref()
            .map_or(&*self.applied, |previous| &previous.preferences);
        let snapshot = self
            .incoming
            .as_ref()
            .expect("update hands over a snapshot");
        if previous_preferences.local_translation.enabled
            && !snapshot.preferences.local_translation.enabled
        {
            // 安全：空指针/零长度是该入口定义的取消全部并卸载操作，不读取内存。
            unsafe { msime_client_local_translation_cancel(std::ptr::null(), 0) };
        }
    }

    fn requested_replaced(&mut self) {
        *self.requested = self.incoming.take();
    }

    fn update_key_sound(&mut self) {
        let requested_preferences = &self
            .requested
            .as_ref()
            .expect("requested snapshot exists")
            .preferences;
        self.sound.update(key_sound::SoundSettings::new(
            &requested_preferences.plugins,
            self.plugin_roots,
        ));
    }

    fn restamp_key_sound(&mut self) {
        self.sound.restamp();
    }
}

/// 派发在今天的时点交回宿主的打字统计步骤，记在本会话的统计字段上（[`Statistics`]）。
impl StatisticsHost for SessionSteps<'_> {
    type Efficiency = EfficiencyCandidate;

    fn efficiency_candidate(
        &mut self,
        session: &InputSession,
        action: &Action,
    ) -> Option<EfficiencyCandidate> {
        self.statistics.efficiency_candidate(session, action)
    }

    fn count_efficiency(&mut self, candidate: EfficiencyCandidate) {
        self.statistics.count_efficiency(candidate);
    }

    fn count_selection(&mut self, session: &InputSession, position: usize) {
        self.statistics.count_selection(session, position);
    }
}

/// 派发里的生命周期事件交给本会话的内置消费者，同 `lifecycle::HostFeedback`。
impl lifecycle::FeedbackConsumer for SessionSteps<'_> {
    fn emit(
        &mut self,
        state: &msime_engine_runtime::lifecycle::LifecycleState,
        event: lifecycle::LifecycleEvent,
    ) -> Option<u32> {
        self.feedback().emit(state, event)
    }

    fn release_music(&mut self, state: &msime_engine_runtime::lifecycle::LifecycleState) {
        self.feedback().release_music(state);
    }
}

impl SessionSteps<'_> {
    /// 本会话的内置消费者，借着这里的声音（和测试的探针）。
    fn feedback(&mut self) -> lifecycle::HostFeedback<'_> {
        lifecycle::HostFeedback {
            sound: &*self.sound,
            #[cfg(test)]
            probe: &mut *self.probe,
        }
    }
}

/// 一个会话记打字统计的那几个字段的借用：派发里经 [`StatisticsHost`] 记选词位置和上屏效率，失焦、销毁和 `flush_all` 经 [`HostSession::flush_selections`] 交出去。
struct Statistics<'a> {
    /// 只看候选的会话（`preview`），或宿主在会话选项里写了 `selection_statistics: false`（`statistics_recorded_elsewhere`）：在任何平台上都不记，见 `InputSession::private_session`。
    recorded_elsewhere: bool,
    pending_selections: &'a mut [u64; RANKS + 1],
    pending_efficiency: &'a mut Vec<EfficiencyCandidate>,
    enabled: &'a mut Option<bool>,
    /// 打字统计目录，即 HostOptions 的 `preferences_directory`（`state_root`）：各宿主记字数和按键、统计页和上传读的都是这里的 `typing-statistics.json`，选词位置和上屏效率要写进同一份。`user_data` 是 Engine 的个人词库目录，没有宿主在那里读写统计。不是绝对路径时为 `None`，这时什么都不记。
    directory: Option<&'a Path>,
}

impl Statistics<'_> {
    /// Count a committing selection in memory, and hand the batch to the store once it is `SELECTION_BATCH` long.
    fn count_selection(&mut self, session: &InputSession, position: usize) {
        // Android 的隐私模式与不学习输入框、鸿蒙和 iOS 的隐私模式不统计选词位置。
        if session.private_session(self.recorded_elsewhere) {
            return;
        }
        // Positions are one-based; zero is not a position, and the store has always refused it.
        let Some(slot) = position.checked_sub(1) else {
            return;
        };
        let slot = &mut self.pending_selections[slot.min(RANKS)];
        *slot = slot.saturating_add(1);
        if self.pending_selections.iter().sum::<u64>() >= SELECTION_BATCH {
            self.flush_selections(&session.options);
        }
    }

    /// 选中的候选在派发前的样子，供上屏后计效率：不记统计的会话、统计关闭、非 Android 宿主或找不到这个候选时为 `None`。
    fn efficiency_candidate(
        &mut self,
        session: &InputSession,
        action: &Action,
    ) -> Option<EfficiencyCandidate> {
        if !COUNTS_COMMIT_EFFICIENCY || session.private_session(self.recorded_elsewhere) {
            return None;
        }
        let id = match action {
            Action::Select(id) | Action::SelectAnyCandidate(id) => *id,
            _ => return None,
        };
        if !self.statistics_enabled()? {
            return None;
        }
        let view = session.runtime.view();
        let candidate = view
            .candidates
            .into_iter()
            .find(|candidate| candidate.id == id)?;
        Some(EfficiencyCandidate {
            prediction: candidate.code.is_empty() && view.preedit.is_empty(),
            sentence: msime_engine::CandidateSource::from_u8(candidate.source)
                .is_some_and(msime_engine::CandidateSource::is_sentence_learning),
            typed_keys: candidate
                .code
                .chars()
                .filter(char::is_ascii_alphanumeric)
                .count() as u64,
            text: candidate.text,
        })
    }

    /// 统计开关，只看本进程所知的（上次读写统计文件时看到的），不在输入线程上读文件：这里在每次选词的路上，读一次就要取文件锁、先把本进程攒着的整批写出去再 fsync。本进程还没读过统计文件时当作打开，效率照攒，写入时统计文件自己的开关作数，关着就整批丢掉。没有统计目录时当作关闭。
    fn statistics_enabled(&mut self) -> Option<bool> {
        if let Some(enabled) = *self.enabled {
            return Some(enabled);
        }
        let enabled = match self.directory {
            Some(directory) => TypingStatisticsStore::new(directory).known_enabled(),
            None => Some(false),
        };
        *self.enabled = enabled;
        Some(enabled.unwrap_or(true))
    }

    /// 记下一次上屏，等下一次写统计时一起算。上限 [`EFFICIENCY_BATCH_LIMIT`]，超出的不计。
    fn count_efficiency(&mut self, candidate: EfficiencyCandidate) {
        if self.pending_efficiency.len() < EFFICIENCY_BATCH_LIMIT {
            self.pending_efficiency.push(candidate);
        }
    }

    /// Hand the selections counted since the last flush to the process's pending typing-statistics batch for the statistics directory. `options` are the session's Engine options at this moment, which the efficiency batch looks readings up with.
    ///
    /// 只加内存里的计数，不取统计文件锁、不碰磁盘（`TypingStatisticsStore::queue_selections`）：这里在宿主的输入线程上跑（满一批、失焦和销毁会话时），macOS 的 IMK 主线程、Linux 的 GLib 主循环和移动宿主的 UI 线程都不能整份读写统计文件再 fsync，也不能等统计工作线程手里那次写。攒着的选词和宿主经 `record` 攒的上屏一起写出：失焦和销毁随后的 `flush_typing_statistics`（Windows 失焦和桌面销毁在当前线程上，其余在后台线程上）、满间隔的 `record`，以及读统计的任何操作。尽力而为：统计不能成为按键失败的原因，store 拒收的批次丢掉，不报出去。统计开关由 store 在写出时自己看，这里不另查，免得两处不一致。
    fn flush_selections(&mut self, options: &EngineOptions) {
        let pending = std::mem::take(&mut *self.pending_selections);
        let Some(directory) = self.directory.map(Path::to_path_buf) else {
            return;
        };
        let mut batch = Vec::with_capacity(RANKS);
        batch.extend(
            pending
                .iter()
                .enumerate()
                .filter(|(_, count)| **count > 0)
                .map(|(slot, count)| (slot + 1, *count)),
        );
        let enabled = TypingStatisticsStore::new(&directory)
            .queue_selections(&batch)
            .ok()
            .flatten();
        let commits = std::mem::take(&mut *self.pending_efficiency);
        if !commits.is_empty() {
            // 查读音要打开词库，放到后台线程，不占输入线程；测试里同步写，好断言结果。
            if cfg!(test) {
                record_efficiency(options, &directory, &commits);
            } else {
                record_efficiency_in_background(options.clone(), directory, commits);
            }
        }
        // 用户可能在设置里关掉或打开了统计：换成本进程此刻所知的开关，它随每次写统计更新。不在输入线程上为一个开关读文件。
        *self.enabled = enabled;
    }
}

/// 请求的偏好与会话已应用的是否不同到需要重建 Engine。持续上报授权的历史（`usage_reporting_consent`）不算：它只属于本机，由上报观察线程自己从偏好文件读（`ffi/reporting.rs`），Engine 和会话都不用；宿主交来的选项文档多半不带它，算进去会让每个新会话第一次读偏好时白白排上一次重建，这次重建落在第一次上屏之后，把刚出来的上屏后联想清掉（Linux IBus 上实测）。
fn session_preferences_differ(requested: &Preferences, applied: &Preferences) -> bool {
    if requested.usage_reporting_consent == applied.usage_reporting_consent {
        return requested != applied;
    }
    let mut requested = requested.clone();
    requested.usage_reporting_consent = applied.usage_reporting_consent;
    requested != *applied
}

/// 选中的语法模型装好后的文件路径（[`session_options::engine_sentence_association`] 的 `collocation_model`），在 `state_root` 下的资源包里找。
fn collocation_model(
    preferences: &msime_client_core::preferences::SentenceAssociationPreferences,
    state_root: Option<&std::path::Path>,
) -> PathBuf {
    // 选中的语法模型装好后才有文件路径；选中但没装（或包装在别处的 state_root 下没发布）时留空，引擎逐字节退回无模型基线。
    let pack = match preferences.grammar_model {
        msime_client_core::preferences::GrammarModel::None => None,
        msime_client_core::preferences::GrammarModel::Wanxiang => {
            Some(ResourcePack::GrammarWanxiang)
        }
        msime_client_core::preferences::GrammarModel::BaguwenWord => {
            Some(ResourcePack::GrammarBaguwen)
        }
        msime_client_core::preferences::GrammarModel::BaguwenCompact => {
            Some(ResourcePack::GrammarBaguwenCompact)
        }
        msime_client_core::preferences::GrammarModel::Baishuang => {
            Some(ResourcePack::GrammarBaishuang)
        }
    };
    state_root
        .zip(pack)
        .and_then(|(root, pack)| {
            pack.set()
                .artifacts
                .first()
                .and_then(|artifact| resource_packs::installed_file(root, pack, &artifact.name))
        })
        .unwrap_or_default()
}

/// [`session_options::engine_sentence_association`] with the collocation model looked up under `state_root`.
fn engine_sentence_association(
    preferences: &msime_client_core::preferences::SentenceAssociationPreferences,
    state_root: Option<&std::path::Path>,
) -> msime_engine::SentenceAssociationOptions {
    session_options::engine_sentence_association(
        preferences,
        collocation_model(preferences, state_root),
    )
}

/// [`session_options::keyboard_reranker_enabled`] for a client-core edition.
#[cfg(test)]
fn keyboard_reranker_enabled(
    preferences: &msime_client_core::preferences::SentenceAssociationPreferences,
    edition: &Edition,
) -> bool {
    session_options::keyboard_reranker_enabled(preferences, edition_typing(edition))
}

/// 会话的重排模型在哪些目录里找（[`RerankLocations`]）：`options` 的随包资源目录和 `helpcode_fallback_resources`、内置音效包目录（`PluginRoots::builtin_sounds`）和状态目录。
fn rerank_locations<'a>(
    options: &'a EngineOptions,
    sound_packs: Option<&'a Path>,
    state_root: Option<&'a Path>,
) -> RerankLocations<'a> {
    RerankLocations {
        resources: &options.resources,
        bundle: options.helpcode_fallback_resources.as_deref(),
        sound_packs,
        state_root,
    }
}

/// [`session_options::engine_schemes`] for a client-core edition.
fn engine_schemes(edition: &Edition) -> SchemeSet {
    session_options::engine_schemes(edition_typing(edition))
}

// ---- 只给测试用：旧签名（`Preferences`、`Edition`、`HostPlatform`）上的 `session_options` 函数 ----

#[cfg(test)]
fn english_minimum_prefix_for(platform: HostPlatform, stored: u8) -> u8 {
    session_options::english_minimum_prefix_for(platform.into(), stored)
}

#[cfg(test)]
fn force_cantonese_shuangpin_for(
    platform: HostPlatform,
    scheme: InputScheme,
    preferences: &Preferences,
) -> bool {
    session_options::force_cantonese_shuangpin_for(
        platform.into(),
        scheme,
        &typing_preferences(preferences),
    )
}

#[cfg(test)]
fn cantonese_output_conversion(preferences: &Preferences) -> Option<TextConversion> {
    session_options::cantonese_output_conversion(&typing_preferences(preferences))
}

#[cfg(test)]
fn multilingual_languages_for(
    preferences: &Preferences,
    edition: &Edition,
    has_japanese_model: bool,
) -> Vec<msime_engine::multilingual::Language> {
    session_options::multilingual_languages_for(
        &typing_preferences(preferences),
        edition_typing(edition),
        has_japanese_model,
    )
}

#[cfg(test)]
fn apply_local_mode_resource_gates(options: &mut EngineOptions, edition: &Edition) {
    session_options::apply_local_mode_resource_gates(options, edition_typing(edition))
}

#[cfg(test)]
mod session_options_platform_tests {
    use super::*;

    /// engine-runtime 的换算按平台给出的答案与 client-core 的 `HostPlatform` 相同：两边各写了一份。
    #[test]
    fn the_platform_answers_match_client_core() {
        for platform in msime_engine_runtime::platform::Platform::ALL {
            let host = HostPlatform::from(platform);
            assert_eq!(
                session_options::is_desktop(platform),
                host.is_desktop(),
                "{platform:?}"
            );
            assert_eq!(
                session_options::reads_mixed_input_minimum_prefix(platform),
                host.reads_mixed_input_minimum_prefix(),
                "{platform:?}"
            );
            assert_eq!(
                session_options::fixed_ai_candidate_limit(platform),
                host.fixed_ai_candidate_limit(),
                "{platform:?}"
            );
        }
    }
}

/// 资源包卸载前摘掉引擎进程内的 `.gram` 映射，避免 Windows 删除目录时仍被文件句柄占用。
pub fn evict_grammar_model(path: &std::path::Path) {
    msime_engine::octagram::GramDb::evict_shared(path);
}

impl HostSession {
    /// 这个会话是否不记统计，见 `InputSession::private_session`：只看候选的会话（`preview`）和宿主声明由别的会话记统计的会话（`statistics_recorded_elsewhere`）在任何平台上都不计。
    #[cfg(test)]
    fn private_session(&self) -> bool {
        self.input
            .private_session(self.preview || self.statistics_recorded_elsewhere)
    }

    /// 借出 `input` 和本会话记打字统计的字段（[`Statistics`]）。
    fn statistics(&mut self) -> (&InputSession, Statistics<'_>) {
        let HostSession {
            input,
            preview,
            statistics_recorded_elsewhere,
            pending_selections,
            pending_efficiency,
            statistics_enabled,
            state_root,
            ..
        } = self;
        (
            input,
            Statistics {
                recorded_elsewhere: *preview || *statistics_recorded_elsewhere,
                pending_selections,
                pending_efficiency,
                enabled: statistics_enabled,
                directory: state_root.as_deref(),
            },
        )
    }

    /// Hand the selections counted since the last flush to the process's pending typing-statistics batch, see `Statistics::flush_selections`. Focus-out, destroy and `msime_client_flush_all` call it; a full batch inside a dispatch is handed over by `Statistics::count_selection`.
    fn flush_selections(&mut self) {
        let (input, mut statistics) = self.statistics();
        statistics.flush_selections(&input.options);
    }

    /// 借出 `input` 和交回宿主的那一半（[`SessionSteps`]）。`incoming` 只有 `update` 给。
    fn split(
        &mut self,
        incoming: Option<PreferencesSnapshot>,
    ) -> (&mut InputSession, SessionSteps<'_>) {
        let HostSession {
            input,
            applied,
            requested,
            preview,
            statistics_recorded_elsewhere,
            pending_selections,
            pending_efficiency,
            statistics_enabled,
            plugin_roots,
            sound,
            plugin_tables,
            state_root,
            #[cfg(test)]
            lifecycle_probe,
            ..
        } = self;
        let state_root = state_root.as_deref();
        (
            input,
            SessionSteps {
                applied,
                requested,
                incoming,
                preview: *preview,
                plugin_roots,
                sound,
                plugin_tables,
                stamped_plugin_tables: None,
                state_root,
                statistics: Statistics {
                    recorded_elsewhere: *preview || *statistics_recorded_elsewhere,
                    pending_selections,
                    pending_efficiency,
                    enabled: statistics_enabled,
                    directory: state_root,
                },
                #[cfg(test)]
                probe: lifecycle_probe,
            },
        )
    }

    /// Rebuild the Engine for the requested preferences once the composition is idle, see `InputSession::apply_pending`. The `Ok` value is why the preferred scheme was not the one applied, when it was not. The library reaches it through `complete_transition` and `update`; the tests call it by this name.
    #[cfg(test)]
    fn apply_pending(&mut self) -> Result<Option<String>, String> {
        let (input, mut host) = self.split(None);
        input.apply_pending(&mut host)
    }

    /// 输入框获得焦点时，让 `/` 指令表、K 模式短语表、辅助码表、`@` 名单和脚本插件的 `/` 指令跟上插件目录：设置页可能刚导入了表、改了名单或改了授权。没有文件变动时什么都不读。换表失败只报告，不让聚焦失败。
    fn refresh_plugin_tables(&mut self) {
        let root = self.plugin_roots.installed.as_deref();
        let tables = plugin_tables::PluginTables::stamp(
            root,
            self.plugin_roots.builtin_packs.as_deref(),
            &self.input.options,
            &self.applied.plugins,
        );
        // 指令表、`@` 名单和短语表换不上也不算聚焦失败。这三个 setter 都是先把表交给 Engine，再刷新打开着的那个模式的列表；除了代次耗尽（那时随后的 `runtime.focus` 同样失败），报错只来自这次刷新，典型是 K 模式开着而数据库短语查不了。此时 Engine 已经用上新表，所以照样记进 `options`（重建的 Engine 从这里开始），戳也照常更新；把错误往上抛会让这次和之后每一次聚焦都失败（戳没更新，下次又会重试）。
        if tables.commands_differ(&self.plugin_tables) {
            let table = tables.command_table(root);
            if let Err(error) = self.input.runtime.set_command_table(&table) {
                diagnostics::report("command table view not refreshed", &error.to_string());
            }
            self.input.options.command_table = table;
        }
        if tables.mentions_differ(&self.plugin_tables) {
            let entries = tables.mention_entries(root, &self.input.options);
            if let Err(error) = self.input.runtime.set_mention_entries(&entries) {
                diagnostics::report("mention list view not refreshed", &error.to_string());
            }
            self.input.options.mention_entries = entries;
        }
        if tables.phrases_differ(&self.plugin_tables) {
            let table = tables.quick_phrase_table(root);
            if let Err(error) = self.input.runtime.set_quick_phrase_table(&table) {
                diagnostics::report("quick phrase view not refreshed", &error.to_string());
            }
            self.input.options.quick_phrase_table = table;
        }
        if tables.helpcode_differs(&self.plugin_tables) {
            let table = tables.helpcode_table(root, &self.input.options);
            // 辅助码表换不上不算聚焦失败：报错会让这次和之后每一次聚焦都失败（戳没更新，下次又会重试）。记下来，保留当前的表，照常更新戳。
            match self.input.runtime.set_helpcode_table(table.clone()) {
                Ok(()) => self.input.options.helpcode_table = table,
                Err(error) => {
                    diagnostics::report("helpcode table not replaced", &error.to_string())
                }
            }
        }
        self.plugin_tables = tables;
        // 脚本插件的 `/` 指令跟着授权文件走，它有自己的戳（`ScriptSet` 按戳重读授权），不进上面的表戳。
        self.refresh_plugin_commands();
    }

    /// 输入框获得焦点时，看设置应用是否在会话打开后装好（或移除）了日文、粤拼、注音、笔画、五笔的资源包和落定重排模型：只做几次 stat。词典路径有变就记下，等输入空闲时由 `apply_pending` 重建 Engine（重建时日文临时模式的开关按新路径重新判断）；五笔码表例外，还没并进工作主词库的码表这个会话不接，见下面的说明。落定重排模型的文件有变就起一个后台线程加载它（经 `sentence_model_settled` 的共享缓存），加载完之后由某次输入空闲的 `apply_pending` 换上。聚焦本身不读词典也不读模型文件，只在五笔码表换了路径时读一次主词库和码表的 schema。
    ///
    /// 资源包目录只在校验完、整体原子发布之后才出现，所以这里看到的文件都是完整的。
    fn refresh_resource_packs(&mut self) {
        let state_root = self.state_root.as_deref();
        let settled_model = settled_model_file(
            &self.options.resources,
            self.rerank.recorded_settled_model.as_deref(),
            state_root,
        );
        let input = &mut self.input;
        input.rerank.on_focus_refresh(
            settled_model,
            session_options::keyboard_reranker_enabled(
                &self.applied.sentence_association,
                input.edition,
            ),
            rerank_locations(
                &input.options,
                self.plugin_roots.builtin_sounds.as_deref(),
                state_root,
            ),
        );
        let downloaded = state_root.map(DownloadedDictionaries::new);
        let dictionaries = LanguageDictionaries::resolve(
            downloaded.as_ref(),
            self.recorded_language_dictionaries.as_deref(),
        );
        let cantonese = path_text(dictionaries.cantonese);
        let zhuyin = path_text(dictionaries.zhuyin);
        let stroke = path_text(dictionaries.stroke);
        let japanese = path_text(japanese_dictionary(downloaded.as_ref()));
        let wubi = path_text(wubi_dictionary(
            downloaded.as_ref(),
            Path::new(&self.options.resources),
        ));
        // 新出现（或换了路径）的五笔码表还没并进工作主词库时，这个会话不接它，五笔照旧按没有这份码表处理：接了就要在随后的 `apply_pending` 里、在输入线程上并表，142 MB 的码表在安卓模拟器上要 18–25 秒，就是 ANR。也不在后台线程里并：并表是对会话正在读的工作主词库的大事务，回滚日志模式下写者溢出页缓存后一直占着锁，这段时间里会话每条查询都要等满忙等时限再失败，照样卡住输入线程。所以留给下一次建会话，安卓在建会话之前的工作线程上并（`msime_client_prepare_session`）。别的会话已经并好了就照常接上；判断只读两个文件的 schema，读不了按还没并好算。
        let wubi = if wubi != self.options.wubi_dictionary
            && msime_engine::host::downloaded_wubi_merge_pending(&self.options, &wubi)
                .unwrap_or(true)
        {
            self.options.wubi_dictionary.clone()
        } else {
            wubi
        };
        let grammar_model =
            engine_sentence_association(&self.applied.sentence_association, state_root)
                .collocation_model;
        if cantonese == self.options.cantonese_dictionary
            && zhuyin == self.options.zhuyin_dictionary
            && stroke == self.options.stroke_dictionary
            && japanese == self.options.japanese_dictionary
            && wubi == self.options.wubi_dictionary
            && grammar_model == self.options.sentence_association.collocation_model
        {
            return;
        }
        self.options.cantonese_dictionary = cantonese;
        self.options.zhuyin_dictionary = zhuyin;
        self.options.stroke_dictionary = stroke;
        self.options.japanese_dictionary = japanese;
        self.options.wubi_dictionary = wubi;
        self.resources_pending = true;
    }

    /// 派发之后的收尾，见 `InputSession::complete_transition`。
    #[cfg(test)]
    fn complete_transition(&mut self, result: Transition) -> Transition {
        let (input, mut host) = self.split(None);
        input.complete_transition(&mut host, result)
    }

    fn update(&mut self, snapshot: PreferencesSnapshot) -> Result<Value, String> {
        if snapshot.format_version != 1 {
            return Err("unsupported preferences format".into());
        }
        // Android 键盘显示期间每秒把读到的偏好原样交来一次，绝大多数时候和上一份逐字相同。上一份已经校验过、所有 setter 已经按它设过（这些宿主状态只有偏好会改，`msime_client_set_multilingual_output` 的临时投影除外），`preferences_pending` 也一直等于「它与 `applied` 不同」，所以这里只补上会被别处改动的那几样，不再校验、比较整棵偏好、克隆偏好和重建音效设置。
        if self.requested_settled
            && self.requested.as_ref().is_some_and(|previous| {
                previous.revision == snapshot.revision && *previous == snapshot
            })
        {
            return self.update_unchanged();
        }
        snapshot.preferences.validate().map_err(|e| e.to_string())?;
        if let Some(previous) = &self.requested {
            if snapshot.revision < previous.revision
                || (snapshot.revision == previous.revision && snapshot != *previous)
            {
                return Err("stale or conflicting preferences revision".into());
            }
        }
        let preferences_pending = session_preferences_differ(&snapshot.preferences, &self.applied);
        let revision = snapshot.revision;
        let typing = typing_preferences(&snapshot.preferences);
        let (input, mut host) = self.split(Some(snapshot));
        let fallback = input.update(&mut host, revision, typing, preferences_pending)?;
        Ok(self.preferences_response(fallback))
    }

    /// `update` 收到与上一份逐字相同的快照：只做可能因别处改动而需要重做的事，回复与完整更新相同。
    fn update_unchanged(&mut self) -> Result<Value, String> {
        let (input, mut host) = self.split(None);
        let fallback = input.update_unchanged(&mut host)?;
        Ok(self.preferences_response(fallback))
    }

    /// `update` 的回复：宿主都会读其中的 `view`。
    fn preferences_response(&self, fallback: Option<String>) -> Value {
        let snapshot = self.requested.as_ref().expect("requested snapshot exists");
        let mut response = json!({ "revision": snapshot.revision, "deferred": session_preferences_differ(&snapshot.preferences, &self.applied), "view": self.runtime.view(), "floating_toolbar": { "enabled": snapshot.preferences.floating_toolbar.enabled, "english_mode": snapshot.preferences.floating_toolbar.english_mode, "scale_percent": snapshot.preferences.floating_toolbar.scale_percent, "font_size": snapshot.preferences.floating_toolbar.font_size, "fullwidth": snapshot.preferences.floating_toolbar.fullwidth, "punctuation": snapshot.preferences.floating_toolbar.punctuation, "character_set": snapshot.preferences.floating_toolbar.character_set, "emoji": snapshot.preferences.floating_toolbar.emoji, "screen_keyboard": snapshot.preferences.floating_toolbar.screen_keyboard, "settings": snapshot.preferences.floating_toolbar.settings } });
        // Applied at once, so no transition will carry the reason the preferred scheme was replaced; a deferred change reports it from `complete_transition` instead.
        if let Some(fallback) = fallback {
            response["diagnostic"] = fallback.into();
        }
        // 偏好里的方案缺词库时报出要补的资源包，宿主可以自己下载（macOS 输入法），不必等用户打开设置。按会话此刻的词典路径算，资源包装好、聚焦刷新之后就不再带它。
        if let Some(pack) = missing_scheme_pack(
            snapshot.preferences.scheme,
            &self.edition.offered_input_schemes(),
            &LanguageDictionaries::of_options(&self.options),
        ) {
            response["missing_resource_pack"] = pack.id().into();
        }
        response
    }
}

// 双拼表和错误投影只在引擎运行时保留一份；旧宿主调用路径保持不变。
pub use msime_engine_runtime::host_support::shuangpin::{
    builtin_shuangpin_custom_profile, custom_shuangpin_profile_problem,
    validate_custom_shuangpin_profile, ShuangpinCustomProblem, ShuangpinCustomProblemKind,
};

/// 偏好里的九键双拼自定义表能不能用，由 Engine 判定；不能用时是给日志和代理看的英文原因。MCP 等写偏好的一方保存之前用它校验。
pub fn validate_nine_key_shuangpin_custom_profile(
    profile: &ShuangpinCustomProfile,
) -> Result<(), String> {
    validate_nine_key_shuangpin_table(&engine_nine_key_shuangpin_table(profile))
        .map(|_| ())
        .map_err(|error| error.to_string())
}

/// 编辑中的九键双拼表有什么问题，能用时是 `None`。问题与 26 键自定义表同一个形状（只会出现 `unknown_unit`、`duplicate_unit`、`missing_unit` 和 `invalid_key` 四种），给设置页标出出错的那一格；用 Engine 不留存的检查，每改一个键问一次也不泄漏。
pub fn nine_key_shuangpin_custom_profile_problem(
    profile: &ShuangpinCustomProfile,
) -> Option<ShuangpinCustomProblem> {
    check_nine_key_shuangpin_table(&engine_nine_key_shuangpin_table(profile))
        .err()
        .map(ShuangpinCustomProblem::from)
}

/// 内置九键双拼方案写成自定义表的样子，作为编辑的起点；`Custom` 没有内置的表，返回 `None`。
pub fn builtin_nine_key_shuangpin_custom_profile(
    profile: NineKeyShuangpinProfile,
) -> Option<ShuangpinCustomProfile> {
    let table = nine_key_shuangpin_builtin_table(nine_key_shuangpin_kind(profile))?;
    let map = |pairs: Vec<(String, String)>| pairs.into_iter().collect();
    Some(ShuangpinCustomProfile {
        initials: map(table.initials),
        finals: map(table.finals),
        zero_initials: map(table.zero_initials),
    })
}

/// 九键双拼的一个数字键在键面上写什么：这个键上的声母、韵母（`ü` 开头的韵母写成 `ü`），以及零声母编码是否从这个键开始。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct NineKeyShuangpinKeyFace {
    pub key: String,
    pub initials: Vec<String>,
    pub finals: Vec<String>,
    pub zero_initial: bool,
}

impl From<NineKeyShuangpinKeyHint> for NineKeyShuangpinKeyFace {
    fn from(hint: NineKeyShuangpinKeyHint) -> Self {
        Self {
            key: hint.key.to_string(),
            initials: hint.initials,
            finals: hint.finals,
            zero_initial: hint.zero_initial,
        }
    }
}

/// 一个九键双拼方案在宿主看来的样子（`msime_client_nine_key_shuangpin_layout`）：输入法实际用的方案和它的表、键面，以及用户表的问题。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct NineKeyShuangpinLayout {
    /// 输入法实际用的方案：选了 `custom` 而表不能用时是默认的内置方案，与建会话时的回退相同。
    pub effective: NineKeyShuangpinProfile,
    /// `effective` 的表，按单位到数字的三个对象。
    pub table: ShuangpinCustomProfile,
    /// 选了 `custom` 时用户表的问题，能用时为空。
    pub problem: Option<ShuangpinCustomProblem>,
    /// 按电话键盘 1 到 9、0 的顺序，每个用到的数字键的键面。
    pub keys: Vec<NineKeyShuangpinKeyFace>,
}

/// 选了 `profile`（`custom` 时用 `custom` 这张表）时输入法用哪张九键双拼表、键面写什么。不留存任何东西，设置页每改一个键都可以问。
pub fn nine_key_shuangpin_layout(
    profile: NineKeyShuangpinProfile,
    custom: &ShuangpinCustomProfile,
) -> NineKeyShuangpinLayout {
    let problem = (profile == NineKeyShuangpinProfile::Custom)
        .then(|| nine_key_shuangpin_custom_profile_problem(custom))
        .flatten();
    let effective = match profile {
        NineKeyShuangpinProfile::Custom if problem.is_some() => NineKeyShuangpinProfile::default(),
        other => other,
    };
    let table =
        builtin_nine_key_shuangpin_custom_profile(effective).unwrap_or_else(|| custom.clone());
    let keys = nine_key_shuangpin_table_key_hints(&engine_nine_key_shuangpin_table(&table))
        .map(|hints| {
            hints
                .into_iter()
                .map(NineKeyShuangpinKeyFace::from)
                .collect()
        })
        .unwrap_or_default();
    NineKeyShuangpinLayout {
        effective,
        table,
        problem,
        keys,
    }
}

/// host-api 这一侧找语言词库的办法：读状态目录下已下载的词库更新和资源包、HostOptions 记录的随包目录，以及本平台发布包可以不带的文件组。类型本身、`serve` 和 `is_empty` 在 [`session_options::LanguageDictionaries`]。
pub(crate) trait LanguageDictionariesHost: Sized {
    fn trusted_regular_file(path: &Path) -> bool;
    fn resolve(downloaded: Option<&DownloadedDictionaries<'_>>, recorded: Option<&Path>) -> Self;
    fn in_directory(directory: &std::path::Path) -> Self;
    fn of_options(options: &EngineOptions) -> Self;
}

impl LanguageDictionariesHost for LanguageDictionaries {
    fn trusted_regular_file(path: &Path) -> bool {
        msime_path_trust::reject_symlinked_components(path).is_ok() && path.is_file()
    }

    /// 每个词库优先用状态目录（`downloaded`）下已下载的词库更新或资源包里的那份，没有时用 HostOptions 记录的 `recorded` 目录里的那份（随包内置或旧版本留下的），两处都没有就是缺席。
    fn resolve(downloaded: Option<&DownloadedDictionaries<'_>>, recorded: Option<&Path>) -> Self {
        let find = |name: &str| {
            downloaded
                .and_then(|downloaded| {
                    downloaded.updated_file(name).or_else(|| {
                        resource_packs::installed_file(
                            downloaded.root,
                            ResourcePack::LanguageDictionaries,
                            name,
                        )
                    })
                })
                .or_else(|| {
                    recorded
                        .filter(|directory| directory.is_absolute())
                        // 更新目录已在上面校验；校验失败不能再把它当作普通随包路径采用。
                        .filter(|directory| {
                            !downloaded.is_some_and(|downloaded| {
                                directory.starts_with(
                                    downloaded.canonical_root().join("dictionary-updates"),
                                )
                            })
                        })
                        .map(|directory| directory.join(name))
                        .filter(|path| Self::trusted_regular_file(path))
                })
        };
        LanguageDictionaries {
            cantonese: find("msime-cantonese.db"),
            zhuyin: find("msime-zhuyin.db"),
            stroke: find("msime-stroke.db"),
            wubi_missing: false,
        }
    }

    /// `msime-cantonese.db`, `msime-zhuyin.db` and `msime-stroke.db` in `directory`, each when it is a file.
    fn in_directory(directory: &std::path::Path) -> Self {
        let present = |name: &str| {
            let path = directory.join(name);
            Self::trusted_regular_file(&path).then_some(path)
        };
        LanguageDictionaries {
            cantonese: present("msime-cantonese.db"),
            zhuyin: present("msime-zhuyin.db"),
            stroke: present("msime-stroke.db"),
            wubi_missing: false,
        }
    }

    /// The dictionaries an Engine was configured with, where an empty path means none.
    fn of_options(options: &EngineOptions) -> Self {
        LanguageDictionaries::of_engine_options(options, ON_DEMAND_ARTIFACTS)
    }
}

/// 已下载的日文资源包里的 `msime-japanese.dat`。`None` 时 Engine 读资源目录里的那份（完整发布包或开发环境内置的）。
fn japanese_dictionary(downloaded: Option<&DownloadedDictionaries>) -> Option<PathBuf> {
    let downloaded = downloaded?;
    downloaded.updated_file("msime-japanese.dat").or_else(|| {
        resource_packs::installed_file(
            downloaded.root,
            ResourcePack::Japanese,
            "msime-japanese.dat",
        )
    })
}

/// 五笔码表 `msime-wubi.db` 的位置，资源目录 `resources` 里有它时为 `None`（Engine 读资源目录里的那份）。macOS 发布包和 Android 的 full、拼音版瘦包不带它，这时是词库更新里的那份或已下载的 `wubi` 资源包里的那份，都没有时为 `None`。
fn wubi_dictionary(
    downloaded: Option<&DownloadedDictionaries>,
    resources: &Path,
) -> Option<PathBuf> {
    let name = msime_engine::assets::WUBI_DICTIONARY;
    if resources.join(name).is_file() {
        return None;
    }
    let downloaded = downloaded?;
    downloaded
        .updated_file(name)
        .or_else(|| resource_packs::installed_file(downloaded.root, ResourcePack::Wubi, name))
}

/// 五笔方案此时有没有码表可读（[`session_options::wubi_dictionary_missing`]），按本平台发布包可以不带的文件组 [`ON_DEMAND_ARTIFACTS`]。
pub(crate) fn wubi_dictionary_missing(resources: &Path, wubi_dictionary: &str) -> bool {
    session_options::wubi_dictionary_missing(resources, wubi_dictionary, ON_DEMAND_ARTIFACTS)
}

/// 一次解析（一次聚焦刷新或一次建会话）里，状态目录 `root` 下已下载词库的查找。
///
/// 一次解析要找粤拼、注音、笔画、日文和五笔最多五个文件，它们出自同一份词库更新：版本记录、资源锁、选择记录（`installed.json` 和它的逐层符号链接检查）、每个代次目录的规范化与校验，以及 `root` 的规范化，在这里各只做一次，这次要找的每个文件共用；文件本身的路径检查和长度检查仍逐个做。每一项都是第一次用到时才做，没用到的不做，与逐个文件查找时做的事相同。
///
/// 它只活在一次解析里，不跨调用保留：下一次聚焦或建会话重新读、重新做全部路径检查，所以设置应用随时换掉的选择记录下一次就会看到，没有要失效的缓存。
pub(crate) struct DownloadedDictionaries<'a> {
    root: &'a Path,
    selection: std::cell::OnceCell<Option<msime_client_providers::dictionary_updates::Selection>>,
    /// 选择记录里桌面词库代次和语言词库代次的目录，校验通过时为 `Some`。
    verified: [std::cell::OnceCell<Option<PathBuf>>; 2],
    canonical_root: std::cell::OnceCell<PathBuf>,
}

impl<'a> DownloadedDictionaries<'a> {
    pub(crate) fn new(root: &'a Path) -> Self {
        DownloadedDictionaries {
            root,
            selection: std::cell::OnceCell::new(),
            verified: Default::default(),
            canonical_root: std::cell::OnceCell::new(),
        }
    }

    /// 已选中的词库更新里的 `name`。可选词库只读已经由设置宿主完整校验、原子发布的文件，不在聚焦输入框时联网。
    fn updated_file(&self, name: &str) -> Option<PathBuf> {
        let selection = self
            .selection
            .get_or_init(|| {
                let edition = Edition::recorded_in(self.root).unwrap_or_else(Edition::full);
                let baseline = edition.resource_set().ok()?;
                msime_client_providers::dictionary_updates::selected(self.root, &baseline)
            })
            .as_ref()?;
        let (set, verified) = [Some(&selection.desktop), selection.languages.as_ref()]
            .into_iter()
            .zip(&self.verified)
            .find_map(|(set, verified)| {
                set.filter(|set| set.artifacts.iter().any(|file| file.name == name))
                    .map(|set| (set, verified))
            })?;
        let directory = verified
            .get_or_init(|| {
                let directory =
                    msime_client_providers::dictionary_updates::directory(self.root, set).ok()?;
                dictionary_updates::verify(self.root, &directory, set)?;
                Some(directory)
            })
            .as_ref()?;
        msime_client_providers::dictionary_updates::generation_file(directory, set, name)
    }

    /// 规范化后的 `root`，规范化失败时是 `root` 本身。
    fn canonical_root(&self) -> &Path {
        self.canonical_root
            .get_or_init(|| std::fs::canonicalize(self.root).unwrap_or_else(|_| self.root.into()))
    }
}

/// EngineOptions 里的路径文本，没有路径（或路径不是 UTF-8）时为空。
fn path_text(path: Option<PathBuf>) -> String {
    path.and_then(|path| path.to_str().map(str::to_owned))
        .unwrap_or_default()
}

/// 内置辅助码表的只读回退根目录（`EngineOptions::helpcode_fallback_resources`）。
///
/// 辅助码表随安装包放在资源目录的 `helpcodes/` 下，不在词库发布里，所以装上在线词库更新、`resources` 换成下载的代次目录后，那里没有这些表，Engine 只得到空表，辅助码什么也筛不掉。文档记了回退目录时用它（macOS 输入法、`prepare_host_with_updates` 准备出的文档）；没记时取更新记录里的随包资源目录，覆盖只经 `refresh_host_options` 换过 `resources` 的旧文档。`resources` 自己带着 `helpcodes/` 时不需要回退，也就不读更新记录。
fn helpcode_fallback_resources(
    recorded: Option<String>,
    resources: &Path,
    state_root: Option<&Path>,
) -> Option<String> {
    if recorded.is_some() || resources.join("helpcodes").is_dir() {
        return recorded;
    }
    recorded_helpcode_bundle(state_root?)
}

/// 更新记录里第一个确实有 `helpcodes/` 的随包资源目录。
///
/// 记录里的随包目录只是位置，码表只需要一个带 `helpcodes/` 的目录，与词库是哪个版本无关，所以不按本版本编译进来的词库锁校验记录（见 [`msime_client_providers::dictionary_updates::recorded_bundled_directories`]）。覆盖安装换了随包词库锁时，刷新会因 `dictionary_outdated` 失败，落盘文档仍指着旧版本下载的代次，而旧版本留下的记录过不了新基线；按锁校验时这里就找不到随包目录，内置码表读成空表（Android 覆盖升级 0.6.0 → 0.7.1）。
fn recorded_helpcode_bundle(state_root: &Path) -> Option<String> {
    msime_client_providers::dictionary_updates::recorded_bundled_directories(state_root)
        .into_iter()
        .find(|bundled| bundled.join("helpcodes").is_dir())
        .and_then(|bundled| bundled.to_str().map(str::to_owned))
}

/// HostOptions 的 `preferences_directory`，只认绝对路径：按需下载的资源包装在它下面。
fn absolute_state_root(preferences_directory: Option<&str>) -> Option<PathBuf> {
    preferences_directory
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
}

/// [`session_options::effective_scheme`] over the full preferences, for the tests.
#[cfg(test)]
pub(crate) fn effective_scheme(
    preferences: &Preferences,
    supported: &[InputScheme],
    dictionaries: &LanguageDictionaries,
    default: InputScheme,
) -> (InputScheme, Option<String>) {
    session_options::effective_scheme(
        &typing_preferences(preferences),
        supported,
        dictionaries,
        default,
    )
}
/// 偏好里的方案本版本提供、却因为本机缺它的词库跑不了时（[`effective_scheme`] 因此回退），装上哪个资源包它就能跑：五笔是 `wubi`，粤拼、注音和笔画是 `language-dictionaries`。其余情况为 `None`。
pub(crate) fn missing_scheme_pack(
    preferred: InputScheme,
    supported: &[InputScheme],
    dictionaries: &LanguageDictionaries,
) -> Option<ResourcePack> {
    if !supported.contains(&preferred) || dictionaries.serve(preferred) {
        return None;
    }
    match preferred {
        InputScheme::Wubi => Some(ResourcePack::Wubi),
        InputScheme::Cantonese | InputScheme::Zhuyin | InputScheme::Stroke => {
            Some(ResourcePack::LanguageDictionaries)
        }
        _ => None,
    }
}

#[derive(Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct HostOptions {
    api_version: u32,
    resources: String,
    /// 当前宿主随包提供的内置辅助码回退资源根目录。macOS 输入法只在内存文档中注入；`prepare_host_with_updates` 在 `resources` 换成下载代次时写它；都没有时 `helpcode_fallback_resources()` 从更新记录里找。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    helpcode_fallback_resources: Option<String>,
    user_data: String,
    cache: String,
    dictionaries: String,
    preferences: Preferences,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    preferences_directory: Option<String>,
    /// The host draws a half-composed phrase itself: picking a candidate that covers only part of
    /// the input leaves the chosen piece in `view.phrase_prefix` instead of committing it, and the
    /// whole phrase commits at once when the composition ends. Absent means the previous behaviour,
    /// where each piece went to the document as it was picked, because a host that does not draw
    /// the field would otherwise show nothing for it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    phrase_preedit: Option<bool>,
    /// `false`：这个会话不记选词位置和上屏效率。给与另一个会话处理同一次选词的镜像会话用：Windows TIP 在应用进程里的宿主会话跟着 Server 选同一个词，两边都记就会算两遍，由 Server 的会话记。缺省照常记。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    selection_statistics: Option<bool>,
    /// `false`：这个会话不挂逐键重排（整句联想「增强」的模型），开关打开也不挂。给只跟着另一个会话选词的镜像会话用：Windows TIP 在每个打字的应用进程里各有一个宿主会话，候选窗是 Server 画的、顺序是 Server 的会话排的，TIP 按文字选中同一个词（`tsf/HostServerSelection.h`），自己再排一遍用不上，却要在每个进程里各加载一份模型（ONNX 大模型 31 MB）。缺省照常挂。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    keyboard_reranker: Option<bool>,
    /// 放两档 ONNX 逐键重排模型（`rerank-model/`、`rerank-model-small/`）的目录。缺省时在随包资源目录旁边找（[`ffi::rerank_models_root`]）。Windows 的 Server 在内存里写它：它的随包资源目录在 Program Files 的 `server\resources`，模型装在旁边，但 `helpcode_fallback_resources` 是 DataDir（辅助码表在那里），装了在线词库更新后 `resources` 又换成 DataDir 下的代次，两条都找不到安装包里的模型。鸿蒙的键盘同样在内存里写它：模型随 HAP 解压在扩展的 `resourceDir`，而资源目录是复制到 `filesDir/engine` 的那份（SQLite 打不开只读的安装目录），上一级找不到模型。不写进准备好的 runtime-options.json。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    rerank_models: Option<String>,
    /// `true`：宿主在用户停顿时调 `msime_client_start_settled_rerank`（鸿蒙的键盘在停顿 150 ms 后调）。这样的宿主上，跑不进逐键预算的设备不再干脆不挂整句联想「增强」的模型，而是延后到停顿时用它把当前组字重解一遍，见 [`ffi::RerankerMount::KeystrokeOrPause`]。缺省是不调：模型跑不进预算就不挂，与以前相同。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pause_rerank: Option<bool>,
    /// macOS 和 Linux 的两个宿主把普通组字里的快捷短语也作为候选显示；缺省关闭以保持其他宿主和旧文档的入口契约。建会话时写进 `EngineOptions`，偏好变更重建 Engine 时沿用同一份选项。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    quick_phrase_candidates: Option<bool>,
    /// 仅完成键盘接入的桌面宿主显式打开；缺字段时同步偏好仍按两套式运行。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    korean_romaja: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    clipboard_history_path: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    online_provider_socket: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    translation_provider_socket: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    cloud_dictionary_provider_socket: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    cloud_clipboard_provider_socket: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    voice_provider_socket: Option<String>,
    /// Absolute path to the candidate reranking model, when it is installed as its own artifact
    /// rather than placed beside the dictionaries.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    sentence_model: Option<String>,
    /// Absolute path to the larger model run once typing settles, for hosts that install one.
    ///
    /// Its own option rather than an entry in the dictionary lock, because the lock is shared by
    /// every platform and `ResourceStore::verify` requires a resource directory to match it
    /// exactly — a desktop-only artifact there would mean teaching the manifest, the Rust
    /// verifier, the PowerShell verifier, four staging scripts and a CMake parser what a platform
    /// is, all on the path that guarantees a shipped dictionary is intact. Twenty five megabytes
    /// inside an iOS keyboard extension is also precisely what the small preset exists to avoid.
    ///
    /// A host that wants the second model installs it where it likes and names it here; one that
    /// does not leaves this absent and behaves exactly as before. Today that is every host: the
    /// desktop platforms are the ones this is for, and they set it alongside shipping the file.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    settled_model: Option<String>,
    /// Absolute path to the bundle's built-in sound packs (`resources/sound-packs` in the repository), for a host whose bundle does not put them in `sound-packs` beside `resources`, the directory used when this is absent. Installed packs, command tables and the `@` name list are read from `plugins` under `preferences_directory`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    sound_packs: Option<String>,
    /// 桌面安装包随带的官方插件包目录（绝对路径，`<kind>/<id>/`，构建产物是 `target/plugin-packs`）。没有时取内置音效包目录旁边的 `plugin-packs`，那里也没有就没有官方包。macOS 的 bundle 和 Linux 的安装把它放在音效包旁边，不用写；Windows 的 Server 写它，因为那里的音效包在普通用户可写的数据目录里。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    plugin_packs: Option<String>,
    /// Absolute path to the directory holding `msime-cantonese.db`, `msime-zhuyin.db` and `msime-stroke.db`, for a host that installs any of them. Absent, or a directory missing one of them, means that scheme falls back as `effective_scheme` describes.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    language_dictionaries: Option<String>,
    /// 产品版本（`Edition::HOST_OPTIONS_KEY`）。只有不是 full 的版本才写：full 的文档因此与引入版本之前逐字节相同，旧版输入法（本结构拒绝未知键）照样能读。缺省就是 full；不是版本表里的 id 时整份文档被拒，而不是猜成 full。
    #[serde(default, skip_serializing_if = "Option::is_none", with = "edition_id")]
    edition: Option<&'static Edition>,
    /// `true`：宿主对共享状态目录（`preferences_directory`）没有写权限，只读地用别的进程准备好的代次，或者只读布局下的随包词库（iOS 键盘没有完全访问，#10945；见 [`read_only_state`]）。这样的会话不学习、不记选词统计和已载入的代次，词库租约只读打开已有的锁文件。只由 `msime_client_prepare_host` 在内存里交给宿主，不写进任何发布的 runtime-options.json：旧版输入法（本结构拒绝未知键）读不了带它的文档。缺省是能写。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    read_only_state: Option<bool>,
}

/// 宿主选项里的偏好副本用不了时，输入运行时改用的偏好：`preferences_directory` 下有实时的 preferences.json 就读它（读不了时在内存里救下认得的设置），没有就救副本自己的，默认值取文档记录的版本。文档里没有偏好副本、也没有实时文档时返回 `None`。读不了的偏好经诊断出口报告，盘上的文件不动。
fn runtime_preferences_for(document: &Value) -> Option<Preferences> {
    let directory = document
        .get("preferences_directory")
        .and_then(Value::as_str)
        .map(std::path::PathBuf::from)
        // load_for_runtime() 会创建传入的目录；从没在那里写过偏好的宿主没有可替代的内容。
        .filter(|directory| {
            directory.is_absolute() && directory.join("preferences.json").is_file()
        });
    if let Some(directory) = directory {
        if let Ok(runtime) = PreferencesStore::new(&directory).load_for_runtime() {
            report_unreadable_preferences(&runtime);
            return Some(runtime.snapshot.preferences);
        }
    }
    let copy = document.get("preferences")?.clone();
    // 副本本身没问题、是文档别处不对时照原样交回，不当成偏好读不了去报告。
    if let Ok(preferences) = Preferences::deserialize(&copy) {
        if preferences.validate().is_ok() {
            return Some(preferences);
        }
    }
    let edition = Edition::of_host_options(document)?;
    let (preferences, not_kept) =
        Preferences::salvaged_from(copy, edition_default_preferences(edition)).ok()?;
    crate::diagnostics::report(
        "runtime options preferences unusable",
        &format!(
            "the preferences copy in the runtime options does not validate and there is no live preferences.json; running on the settings that could be kept, settings not kept: {}",
            not_kept.join(", ")
        ),
    );
    Some(preferences)
}

/// `edition` 的默认偏好，与 [`PreferencesStore`] 修复损坏文件时垫底的相同。
fn edition_default_preferences(edition: &'static Edition) -> Preferences {
    if edition.is_full() {
        Preferences::default()
    } else {
        Preferences::for_edition(edition)
    }
}

/// 读得了时什么也不做；读不了时报告输入运行时改用了在内存里救下的设置。设置界面经严格读取看到同一个错误，修不修复由用户决定。
///
/// 只报告错误的种类和没能保留的设置键，不带 serde 的错误原文：类型不对时它会引出文档里的字符串取值，那可能是用户填的地址或密钥，而诊断日志会被打进诊断包发出去。
fn report_unreadable_preferences(runtime: &msime_client_core::preferences::RuntimePreferences) {
    use msime_client_core::preferences::PreferencesError;
    let Some(error) = &runtime.load_error else {
        return;
    };
    let kind = match error {
        PreferencesError::Json(_) => {
            "the document does not parse as this version's preferences".to_owned()
        }
        other => other.to_string(),
    };
    crate::diagnostics::report(
        "preferences document unreadable",
        &format!("{kind}; settings not kept: {}; typing continues on the settings that could be kept, the file is left untouched until it is repaired in settings or rewritten by a newer version", runtime.not_kept.join(", ")),
    );
}

/// HostOptions 的 `edition` 键与版本表条目之间的转换。
mod edition_id {
    use msime_client_core::edition::Edition;
    use serde::{Deserialize, Deserializer, Serializer};

    pub(super) fn serialize<S: Serializer>(
        edition: &Option<&'static Edition>,
        serializer: S,
    ) -> Result<S::Ok, S::Error> {
        match edition {
            Some(edition) => serializer.serialize_str(&edition.id),
            None => serializer.serialize_none(),
        }
    }

    pub(super) fn deserialize<'de, D: Deserializer<'de>>(
        deserializer: D,
    ) -> Result<Option<&'static Edition>, D::Error> {
        match Option::<String>::deserialize(deserializer)? {
            None => Ok(None),
            Some(id) => Edition::by_id(&id)
                .map(Some)
                .ok_or_else(|| serde::de::Error::custom(format!("unknown edition {id:?}"))),
        }
    }
}

impl HostOptions {
    /// 文档记录的版本，缺省是 full。
    fn edition(&self) -> &'static Edition {
        self.edition.unwrap_or_else(Edition::full)
    }

    /// 解析 HostOptions 文档。其中的 `preferences` 是准备运行时配置那一刻的副本，升级时被原样带下去（`refresh_options_file`）。#2830 退役 `autocorrect` 时，带着它的副本曾让会话、快照和词库请求全部被拒，macOS 每个按键都像在英文模式下一样直接交给应用；偏好结构现在不拒绝不认识的键，新增或退役一个键不会再让副本读不了，但取值的类型或格式变化、以及新版本校验更严（#9802 的文本编辑排列）仍会。副本解析不了或通不过校验时，改用 `preferences_directory` 下实时的 preferences.json——设置界面会保持它最新并负责修复，宿主在会话打开后本来也会应用它；实时文档也读不了时在内存里救下它认得的设置（[`PreferencesStore::load_for_runtime`]），没有实时文档时救副本自己的，都不改写任何文件。副本能用时照原样使用。
    pub(crate) fn from_document(mut document: Value) -> Option<Self> {
        if let Ok(options) = Self::deserialize(&document) {
            if options.preferences.validate().is_ok() {
                return Some(options);
            }
        }
        document["preferences"] = serde_json::to_value(runtime_preferences_for(&document)?).ok()?;
        Self::deserialize(&document).ok()
    }

    fn into_engine_options(self) -> EngineOptions {
        // 每个平台都这样查找；桌面宿主按发布包是否省略日文词典和语言词库决定是否从状态目录读取已下载资源。
        let state_root = absolute_state_root(self.preferences_directory.as_deref());
        let downloaded = state_root.as_deref().map(DownloadedDictionaries::new);
        let dictionaries = LanguageDictionaries::resolve(
            downloaded.as_ref(),
            self.language_dictionaries.as_deref().map(Path::new),
        );
        let japanese = japanese_dictionary(downloaded.as_ref());
        let wubi = path_text(wubi_dictionary(
            downloaded.as_ref(),
            Path::new(&self.resources),
        ));
        let dictionaries = LanguageDictionaries {
            wubi_missing: wubi_dictionary_missing(Path::new(&self.resources), &wubi),
            ..dictionaries
        };
        let edition = self.edition();
        let helpcode_fallback_resources = helpcode_fallback_resources(
            self.helpcode_fallback_resources,
            Path::new(&self.resources),
            state_root.as_deref(),
        );
        let has_japanese_model = japanese.as_deref().is_some_and(Path::is_file)
            || Path::new(&self.resources)
                .join("msime-japanese.dat")
                .is_file();
        let typing = typing_preferences(&self.preferences);
        let inputs = OptionInputs {
            preferences: &typing,
            edition: edition_typing(edition),
            dictionaries: &dictionaries,
            collocation_model: collocation_model(
                &self.preferences.sentence_association,
                state_root.as_deref(),
            ),
            quick_phrase_candidates: self.quick_phrase_candidates.unwrap_or(false),
            korean_romaja: self.korean_romaja.unwrap_or(false),
        };
        let paths = EnginePaths {
            resources: self.resources,
            user_data: self.user_data,
            cache: self.cache,
            dictionaries: self.dictionaries,
            helpcode_fallback_resources,
            // 用户自己的辅助码表放在状态根下（`msime_client_core::helpcode::user_helpcode_root`），`resources` 是安装包或词库代次，升级会换掉它。
            custom_helpcode_root: state_root
                .as_deref()
                .and_then(Path::to_str)
                .map(str::to_owned),
            cantonese_dictionary: path_text(dictionaries.cantonese.clone()),
            zhuyin_dictionary: path_text(dictionaries.zhuyin.clone()),
            stroke_dictionary: path_text(dictionaries.stroke.clone()),
            japanese_dictionary: path_text(japanese),
            wubi_dictionary: wubi,
            has_japanese_model,
        };
        session_options::engine_options(paths, &inputs)
    }
}

/// Bootstrap a new host using the reviewed desktop data and Engine-owned replay.
/// Call only while all sessions using state_root are stopped. Does not activate it.
/// The settled-rerank model installed beside a resource bundle, when one is there.
///
/// A sibling directory rather than a file inside `resources`, because that directory is verified
/// against `desktop-dictionary.lock.json` and must match it *exactly* — an extra file there fails
/// the check whose job is to prove a shipped dictionary is intact. The lock is also shared by all
/// six platforms, and this model is wanted by three: it buys 49 points of top-1 on the harvested
/// failure set and costs p95 153ms per keystroke, which is why it runs on the settle timer, and
/// why 25MB of it has no business inside an iOS keyboard extension.
///
/// Absence is the normal case and is not an error. A host that installs the model puts it here;
/// one that does not is left exactly as it was.
fn settled_model_beside(resources: &std::path::Path) -> Option<String> {
    let path = resources
        .parent()?
        .join("settled-model")
        .join("sentence-model-desktop.safetensors");
    path.is_file().then(|| path.to_str())??.to_owned().into()
}

/// 会话使用的落定重排模型文件：随包的优先，随包的不在时（Windows 和 macOS 的发布包不再内置它）用 `state_root` 下已下载的 `settled-model` 资源包，都没有时为 `None`。旧版本写下的 HostOptions 可能还记着已被升级删掉的随包路径，那个文件不在了也照样落到资源包。
pub(crate) fn settled_model_file(
    resources: &str,
    recorded: Option<&str>,
    state_root: Option<&Path>,
) -> Option<PathBuf> {
    msime_engine_runtime::rerank::bundled_settled_model(resources, recorded).or_else(|| {
        resource_packs::installed_file(state_root?, ResourcePack::SettledModel, SETTLED_MODEL_FILE)
    })
}

/// 把会话的落定重排模型接上了没有写进诊断日志：会话建立时、开关打开时和模型文件变了（资源包装好或移除）换上之后各一行，按键和评分路径上不写。只在「桌面神经联想」开着时由调用方报告，关着的用户不会看到这些行。
///
/// 没有这几行时，「没装模型」「装了但会话没拿到状态目录」「装了但读不了」在日志里一模一样，都是什么也没有（#10341）。macOS 的 `diagnostic.log` 和 Windows 的 `logs\server.log` 都只记冒号前的类别（写成 `host_api: <类别>`），路径只出现在没登记出口的 Linux stderr 里：
/// - `settled model attached`：模型已加载并挂在会话上；
/// - `settled model not loaded`：找到了模型文件却没能用上，原因在同一次加载报的 `sentence model unreadable` 或 `sentence model ignored` 里（同一个文件在本进程只加载一次，后来的会话只有这一行）；
/// - `settled model missing`：随包的和状态目录下的 `settled-model` 资源包都没有；
/// - `settled model missing without state directory`：没有随包的模型，而宿主没给绝对路径的 `preferences_directory`，所以根本没去找下载的资源包。
pub(crate) fn report_settled_model(
    resources: &str,
    state_root: Option<&Path>,
    model: Option<&Path>,
    attached: bool,
) {
    match (model, state_root) {
        (Some(model), _) if attached => {
            diagnostics::report("settled model attached", &model.display().to_string())
        }
        (Some(model), _) => {
            diagnostics::report("settled model not loaded", &model.display().to_string())
        }
        (None, Some(state_root)) => diagnostics::report(
            "settled model missing",
            &format!(
                "no settled-model pack under {}",
                resource_packs::root(state_root).display()
            ),
        ),
        (None, None) => diagnostics::report(
            "settled model missing without state directory",
            &format!("no absolute preferences_directory; resources {resources}"),
        ),
    }
}

/// HostOptions 文档（`host_options`）所描述的安装布局里随包的落定重排模型。设置应用据此决定要不要提供 `settled-model` 资源包的下载：有随包的模型时会话不会用下载的那份。
pub fn packaged_settled_model(host_options: &Value) -> Option<PathBuf> {
    msime_engine_runtime::rerank::bundled_settled_model(
        host_options.get("resources")?.as_str()?,
        host_options.get("settled_model").and_then(Value::as_str),
    )
}

/// HostOptions 文档（`host_options`）所描述的安装布局是否随包带齐了粤拼、注音和笔画词库，也就是 `language_dictionaries` 记录的目录里三个文件都在。设置应用据此决定 Windows 和 Linux 上要不要提供 `language-dictionaries` 资源包的下载：没带齐的安装（打包时没有词库、或不带它们的 Nix 包）只能靠它补上，会话里每个词库都优先用资源包里的那份。
///
/// 记录的目录是词库更新下载的语言代次（[`inside_dictionary_updates`]）时，代次本身不算：它和下载它时的词库锁绑在一起，升级换锁后会话就不再选用它。这时改看更新记录里原安装包旁边的 `language-dictionaries/`（[`recorded_bundled_resources`]），安装包本身带齐了就算带齐；找不到安装包目录（换锁后更新记录不再有效）时按没带齐处理，只有资源包能长期提供这几份词库。
pub fn packaged_language_dictionaries(host_options: &Value) -> bool {
    let recorded = host_options
        .get("language_dictionaries")
        .and_then(Value::as_str)
        .map(Path::new);
    let recorded = match (recorded, document_state_root(host_options)) {
        (Some(recorded), Some(state)) if inside_dictionary_updates(recorded, &state) => {
            recorded_bundled_resources(host_options, &state)
                .and_then(|bundled| language_dictionaries_directory(&bundled))
        }
        (recorded, _) => recorded.map(Path::to_path_buf),
    };
    let dictionaries = LanguageDictionaries::resolve(None, recorded.as_deref());
    dictionaries.cantonese.is_some()
        && dictionaries.zhuyin.is_some()
        && dictionaries.stroke.is_some()
}

/// HostOptions 文档（`host_options`）的资源目录本身是否带着五笔码表 `msime-wubi.db`（普通文件，路径上没有符号链接）。设置应用据此决定 macOS 上要不要提供并在启动时补下 `wubi` 资源包。
///
/// 资源目录是词库更新下载的代次（[`inside_dictionary_updates`]）时，代次里的码表不算随包：更新只在资源目录或资源包已有码表时才下载它的新版本，所以代次里的码表可能来自不带码表的发布包之前的那一版；代次又和下载它时的词库锁绑在一起，应用升级换锁后 `dictionary_updates::selected` 不再选用它，会话回到不带码表的发布包，五笔就回退到全拼。这时改看更新记录里的原安装包目录（[`recorded_bundled_resources`]）：发布包本身带着码表（水杉五笔）就算随包；找不到安装包目录（换锁后更新记录不再有效）时按不随包处理，只有 `wubi` 资源包能跨过换锁一直在。
pub fn packaged_wubi_dictionary(host_options: &Value) -> bool {
    let Some(resources) = host_options
        .get("resources")
        .and_then(Value::as_str)
        .map(Path::new)
        .filter(|resources| resources.is_absolute())
    else {
        return false;
    };
    let packaged = match document_state_root(host_options) {
        Some(state) if inside_dictionary_updates(resources, &state) => {
            recorded_bundled_resources(host_options, &state)
        }
        _ => Some(resources.to_path_buf()),
    };
    packaged.is_some_and(|resources| {
        LanguageDictionaries::trusted_regular_file(
            &resources.join(msime_engine::assets::WUBI_DICTIONARY),
        )
    })
}

/// 词库更新记录里、与文档版本（`edition`）当前词库锁对得上的那份原安装包资源目录，只认绝对路径下仍存在的目录。应用升级换锁后更新记录不再有效，这里为 `None`。
fn recorded_bundled_resources(host_options: &Value, state_root: &Path) -> Option<PathBuf> {
    let baseline = Edition::of_host_options(host_options)?
        .resource_set()
        .ok()?;
    msime_client_providers::dictionary_updates::bundled_resources(state_root, &baseline)
        .filter(|bundled| bundled.is_absolute() && bundled.is_dir())
}

/// HostOptions 文档的绝对 `preferences_directory`，按需下载的资源包和词库更新都在它下面。
fn document_state_root(host_options: &Value) -> Option<PathBuf> {
    absolute_state_root(
        host_options
            .get("preferences_directory")
            .and_then(Value::as_str),
    )
}

/// `path` 是否在状态目录 `state_root` 的 `dictionary-updates/` 下，也就是词库在线更新下载的代次。路径和状态目录各按字面和规范化后的写法比较，macOS 的 `/var` 与 `/private/var` 这类别名都认得出。
fn inside_dictionary_updates(path: &Path, state_root: &Path) -> bool {
    let canonical =
        |path: &Path| std::fs::canonicalize(path).unwrap_or_else(|_| path.to_path_buf());
    let paths = [path.to_path_buf(), canonical(path)];
    [state_root.to_path_buf(), canonical(state_root)]
        .iter()
        .map(|state| state.join("dictionary-updates"))
        .any(|updates| paths.iter().any(|path| path.starts_with(&updates)))
}

/// The offline gloss dictionary for one non-English target language installed beside a resource bundle, when one is there: `offline-glosses/zh-<language>.db`, built by `scripts/build_offline_glosses.py` and pinned by `resources/offline-glosses.lock.json`. A sibling of `resources` for the same reason as `settled_model_beside`: the resource directory must match the shared dictionary lock exactly, and a host ships only the languages it wants. Absence is the normal case.
pub(crate) fn offline_glosses_beside(
    resources: &std::path::Path,
    language: &str,
) -> Option<std::path::PathBuf> {
    if !OFFLINE_GLOSS_LANGUAGES.contains(&language) {
        return None;
    }
    let path = resources
        .parent()?
        .join("offline-glosses")
        .join(format!("zh-{language}.db"));
    path.is_file().then_some(path)
}

/// 一种非英文目标语言的离线释义词典：资源目录旁随包的那份优先，没有时用 `state_root` 下已下载的 `offline-glosses` 资源包里的那份（Android 的发布包不再内置它们，用户打开离线释义时下载），都没有时为 `None`。
pub(crate) fn offline_glosses_file(
    resources: &Path,
    state_root: Option<&Path>,
    language: &str,
) -> Option<PathBuf> {
    offline_glosses_beside(resources, language)
        .or_else(|| {
            let state = state_root?;
            let edition = Edition::recorded_in(state).unwrap_or_else(Edition::full);
            let original = msime_client_providers::dictionary_updates::bundled_resources(
                state,
                &edition.resource_set().ok()?,
            )?;
            offline_glosses_beside(&original, language)
        })
        .or_else(|| {
            if !OFFLINE_GLOSS_LANGUAGES.contains(&language) {
                return None;
            }
            resource_packs::installed_file(
                state_root?,
                ResourcePack::OfflineGlosses,
                &format!("zh-{language}.db"),
            )
        })
}

/// The Cantonese, Zhuyin and Stroke dictionaries installed beside a resource bundle: `language-dictionaries/msime-cantonese.db`, `language-dictionaries/msime-zhuyin.db` and `language-dictionaries/msime-stroke.db`, built by `msime-dict-builder`. A sibling of `resources` for the same reason as `settled_model_beside`: the resource directory must match the shared dictionary lock exactly, and only the hosts that offer these schemes ship them. Absence is the normal case.
pub(crate) fn language_dictionaries_beside(resources: &std::path::Path) -> LanguageDictionaries {
    language_dictionaries_directory(resources)
        .map(|directory| LanguageDictionaries::in_directory(&directory))
        .unwrap_or_default()
}

fn language_dictionaries_directory(resources: &std::path::Path) -> Option<std::path::PathBuf> {
    Some(resources.parent()?.join("language-dictionaries"))
}

/// The `language_dictionaries` value HostOptions records for `resources`: the directory beside them, only when it holds a dictionary, so a host without them writes the document it always did.
pub fn installed_language_dictionaries(resources: &std::path::Path) -> Option<String> {
    if language_dictionaries_beside(resources).is_empty() {
        return None;
    }
    language_dictionaries_directory(resources)
        .and_then(|directory| directory.to_str().map(str::to_owned))
}

/// The target languages an offline gloss dictionary can exist for; English is glossed from the packaged msime-english.db instead.
pub(crate) const OFFLINE_GLOSS_LANGUAGES: [&str; 6] = ["fr", "ja", "es", "ru", "de", "ko"];

/// Drop the `\\?\` prefix Windows canonicalisation adds.
///
/// The resource path is recorded in every HostOptions document this writes, and those documents have always held the plain drive form. Keeping it means an existing document and a freshly prepared one name the same directory the same way, and a native host reading the document gets the spelling it always got.
///
/// Only the drive form is unwrapped. `\\?\UNC\server\share` means something different from
/// `\\server\share` to the filesystem, so it is left alone rather than rewritten into a path that
/// happens to parse.
fn without_verbatim_prefix(path: std::path::PathBuf) -> std::path::PathBuf {
    let text = match path.to_str() {
        Some(text) => text,
        None => return path,
    };
    let stripped = match text.strip_prefix(r"\\?\") {
        Some(stripped) => stripped,
        None => return path,
    };
    let drive = stripped.as_bytes();
    if drive.len() >= 3 && drive[0].is_ascii_alphabetic() && drive[1] == b':' && drive[2] == b'\\' {
        return std::path::PathBuf::from(stripped);
    }
    path
}

/// Hash the resource set unless the last successful verification still describes what is on disk.
///
/// This runs at every Server start, and the desktop set is 169 MB: about half a second of SHA-256
/// before the first keystroke can be served, repeated at every login. `VerifiedMarker` records what
/// was verified so the repeat is skipped while the files are untouched.
///
/// The marker lives under the state root rather than beside the resources: on Windows the
/// resources are installed under Program Files, which the Server does not get to write to.
///
/// Failing to write the marker is not failing to start. The next launch hashes again, which is the
/// behaviour this function replaces, so the cost of that miss is the cost of doing nothing here.
fn reject_symlinked_state_root(path: &Path) -> Result<(), std::io::Error> {
    msime_path_trust::reject_symlinked_components(path).map_err(|error| {
        if error.kind() == std::io::ErrorKind::InvalidInput {
            std::io::Error::new(error.kind(), "state root contains a symbolic link")
        } else {
            error
        }
    })
}

/// 当前平台发布包可以不内置、改为按需下载的资源文件组：桌面、Android、鸿蒙和 iOS 是日文词典与它的两份 Mozc 许可文本、以及五笔码表。规则本身见 [`msime_client_core::resources::on_demand_artifacts`]，鸿蒙通过 `target_env = "ohos"` 选择规则。
#[cfg(target_env = "ohos")]
pub(crate) const ON_DEMAND_ARTIFACTS: &[&[&str]] =
    msime_client_core::resources::on_demand_artifacts("ohos");

#[cfg(not(target_env = "ohos"))]
pub(crate) const ON_DEMAND_ARTIFACTS: &[&[&str]] =
    msime_client_core::resources::on_demand_artifacts(std::env::consts::OS);

/// `resources` 实际按哪一份清单发货：`on_demand` 里每一组文件全部缺席时去掉这一组，否则这一组照锁文件要求。见 [`ResourceSet::as_shipped_in_groups`]。
pub(crate) fn shipped_specification(
    specification: &ResourceSet,
    resources: &Path,
    on_demand: &[&[&str]],
) -> ResourceSet {
    specification.as_shipped_in_groups(resources, on_demand)
}

fn verify_resources_once(
    resources: &std::path::Path,
    specification: &ResourceSet,
    state_root: &std::path::Path,
    on_demand: &[&[&str]],
) -> Result<(), Box<dyn std::error::Error>> {
    // 从内置日文词典的旧版本升级后，第一次启动时校验标记描述的清单变了，会重新哈希一次，这是有意的。
    let shipped = shipped_specification(specification, resources, on_demand);
    reject_symlinked_state_root(state_root)?;
    match std::fs::symlink_metadata(state_root) {
        Ok(metadata) if metadata.file_type().is_symlink() => {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                "state root is a symbolic link",
            )
            .into());
        }
        Ok(metadata) if !metadata.is_dir() => {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                "state root is not a directory",
            )
            .into());
        }
        Ok(_) => {}
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
        Err(error) => return Err(error.into()),
    }
    let marker_path = state_root.join("verified-resources.json");
    let current = VerifiedMarker::describe(resources, &shipped)?;
    if let (Some(current), Some(recorded)) = (&current, VerifiedMarker::read(&marker_path)) {
        if *current == recorded {
            return Ok(());
        }
    }
    ResourceStore::new(resources).verify(resources, &shipped)?;
    if let Some(current) = current {
        let _ = current.write(&marker_path);
    }
    Ok(())
}

/// 只读检查已准备配置所指向的资源；沿用宿主的版本锁、按需资源分组和校验标记，不创建输入会话。
pub fn runtime_resources_ready(document: &Value) -> bool {
    let check = || -> Option<bool> {
        let resources = Path::new(document.get("resources")?.as_str()?);
        let state = Path::new(document.get("preferences_directory")?.as_str()?);
        if !resources.is_absolute() || !state.is_absolute() {
            return Some(false);
        }
        let baseline = Edition::of_host_options(document)?.resource_set().ok()?;
        let selected = dictionary_updates::selected_resources(state, &baseline);
        let specification = selected
            .as_ref()
            .filter(|(path, _)| path == resources)
            .map(|(_, set)| set)
            .unwrap_or(&baseline);
        Some(runtime_resources_ready_with(
            resources,
            state,
            specification,
            ON_DEMAND_ARTIFACTS,
        ))
    };
    check().unwrap_or(false)
}

fn runtime_resources_ready_with(
    resources: &Path,
    state: &Path,
    specification: &ResourceSet,
    on_demand: &[&[&str]],
) -> bool {
    if reject_symlinked_state_root(state).is_err() {
        return false;
    }
    let shipped = shipped_specification(specification, resources, on_demand);
    if let (Ok(Some(current)), Some(recorded)) = (
        VerifiedMarker::describe(resources, &shipped),
        VerifiedMarker::read(&state.join("verified-resources.json")),
    ) {
        if current == recorded {
            return true;
        }
    }
    ResourceStore::new(resources)
        .verify(resources, &shipped)
        .is_ok()
}

pub fn prepare_host_configuration(
    resources: &std::path::Path,
    state_root: &std::path::Path,
) -> Result<String, Box<dyn std::error::Error>> {
    prepare_host_configuration_for_edition(resources, state_root, Edition::full())
}

/// 为 `edition` 准备宿主：[`prepare_host_configuration`] 就是 full 的这一个。
///
/// 不是 full 的版本在文档里记下 `edition`，之后的会话、[`refresh_host_options`] 和 `msime-mcp` 都从文档里读它；full 的文档不写这个键，与以前完全相同。状态目录也记下它属于哪个版本（[`Edition::record_in`]，full 不写）：各平台宿主经 C 接口、设置应用经自己的存储都只按目录读写偏好，并不知道版本，偏好文件不见了或被修复时靠这份记录回到本版本的默认偏好。状态目录里还没有偏好文件时，每个版本都会把此刻读到的偏好写成第一份偏好文件：不经偏好存储直接读文件的一方第一次读到的也是本版本的默认值；新装和从以前的版本升级也只在这一刻分得清（触屏键盘的默认方案不同，见 `PreferencesStore::write_first_document`），写下文件后结论就固定了。
pub fn prepare_host_configuration_for_edition(
    resources: &std::path::Path,
    state_root: &std::path::Path,
    edition: &'static Edition,
) -> Result<String, Box<dyn std::error::Error>> {
    prepare_host_configuration_for_edition_from(resources, state_root, edition, None)
}

/// 按给定的随包资源目录兜底准备宿主。Linux 的 `msime-linux-prepare` 会把用户
/// 暂存的旧词库作为显式输入，但覆盖升级后这份目录可能已经不再符合当前锁；此时
/// 应回到当前安装包的资源，而不是让新状态目录也无法建立。
pub fn prepare_host_configuration_for_edition_from(
    resources: &std::path::Path,
    state_root: &std::path::Path,
    edition: &'static Edition,
    bundled: Option<&std::path::Path>,
) -> Result<String, Box<dyn std::error::Error>> {
    let specification = edition.resource_set()?;
    prepare_host_with_fallback(resources, state_root, edition, &specification, bundled)
}

/// 把还留在资源目录里的自定义辅助码表（`helpcodes/custom`）复制到状态根下的同名目录，Engine 和设置页都先读那里（`msime_engine::load_helpcode_keymap_in`）。资源目录是安装包或词库代次，升级和在线词库更新会换掉或删掉它；准备和刷新运行时配置时各搬一次，表还在就不会跟着旧目录一起丢。只复制，不删源文件，状态根里已有同一主干的表不覆盖。
fn adopt_custom_helpcodes(state_root: &Path, sources: &[&Path]) {
    let Ok(state_root) = std::path::absolute(state_root) else {
        return;
    };
    let adopted = msime_client_core::helpcode::adopt_custom_helpcodes(&state_root, sources);
    if adopted > 0 {
        crate::diagnostics::report(
            "custom helpcode tables adopted",
            &format!("copied {adopted} table(s) from the resource directory into the state root"),
        );
    }
}

/// 安装选择与随包基线共用准备流程，测试用小型真实词库验证代次切换与日志回放。
#[cfg(test)]
fn prepare_host_with_updates(
    resources: &Path,
    state_root: &Path,
    edition: &'static Edition,
    specification: &ResourceSet,
) -> Result<String, Box<dyn std::error::Error>> {
    prepare_host_with_fallback(resources, state_root, edition, specification, None)
}

fn prepare_host_with_fallback(
    resources: &Path,
    state_root: &Path,
    edition: &'static Edition,
    specification: &ResourceSet,
    bundled: Option<&Path>,
) -> Result<String, Box<dyn std::error::Error>> {
    let selected_update = dictionary_updates::selected_resources(state_root, specification);
    // 调用方明确给出的安装包目录优先于旧更新记录。旧版本首次配置时记录的
    // `bundled_resources` 可能其实是用户下载目录，覆盖升级后不能把它当随包资源。
    let recorded_bundle = bundled
        .filter(|path| path.is_dir())
        .map(Path::to_path_buf)
        .or_else(|| {
            msime_client_providers::dictionary_updates::bundled_resources(state_root, specification)
        });
    let mut sources = vec![resources];
    sources.extend(recorded_bundle.as_deref());
    sources.extend(
        selected_update
            .as_ref()
            .map(|(updated, _)| updated.as_path()),
    );
    adopt_custom_helpcodes(state_root, &sources);
    if let Some((updated, selected)) = selected_update {
        if verify_resources_once(&updated, &selected, state_root, &[]).is_ok() {
            // 下载代次的 `<代次>.lock` 同理先建好，只读的宿主才取得到它的租约。
            drop(msime_client_providers::dictionary_updates::lease(
                state_root, &updated,
            ));
            let mut document: Value = serde_json::from_str(&prepare_shipped_host_configuration(
                &updated,
                state_root,
                &selected,
                &[],
                edition,
            )?)?;
            attach_bundle_beside_update(
                &mut document,
                resources,
                state_root,
                specification,
                edition,
            );
            return Ok(serde_json::to_string_pretty(&document)?);
        }
    }
    // 记录的 resources 已属于下载代次时，回退仍需回到安装包目录。
    // 先验证显式目录；只有它确实不是当前锁的资源时才使用随包目录。这样自定义
    // 的完整资源目录仍然优先，损坏或旧代次才会自动恢复到安装包。
    let source = if verify_resources_once(resources, specification, state_root, ON_DEMAND_ARTIFACTS)
        .is_ok()
    {
        resources.to_path_buf()
    } else if let Some(bundled) = recorded_bundle.as_deref().filter(|path| {
        verify_resources_once(path, specification, state_root, ON_DEMAND_ARTIFACTS).is_ok()
    }) {
        bundled.to_path_buf()
    } else {
        resources.to_path_buf()
    };
    prepare_shipped_host_configuration(
        &source,
        state_root,
        specification,
        ON_DEMAND_ARTIFACTS,
        edition,
    )
}

/// 资源换成下载代次时，把不属于主词库代次的随包内容（独立模型、音效、插件、辅助码表、语言词库）指回安装包。
fn attach_bundle_beside_update(
    document: &mut Value,
    resources: &Path,
    state_root: &Path,
    specification: &ResourceSet,
    edition: &'static Edition,
) {
    // 随包的独立模型、音效和插件不属于主词库代次，保留原有入口。
    let original =
        msime_client_providers::dictionary_updates::bundled_resources(state_root, specification)
            .filter(|p| p.is_dir())
            .unwrap_or_else(|| resources.to_path_buf());
    for (key, name) in [
        ("sound_packs", "sound-packs"),
        ("plugin_packs", "plugin-packs"),
    ] {
        if let Some(path) = original
            .parent()
            .map(|p| p.join(name))
            .filter(|p| p.is_dir())
        {
            document[key] = json!(path);
        }
    }
    if let Some(model) = settled_model_beside(&original) {
        document["settled_model"] = json!(model);
    }
    // 辅助码表也不在词库发布里，下载的代次目录没有 `helpcodes/`。这里直接记下当前安装包的目录：iOS 每次 App 更新都换安装路径，更新记录里的随包目录会失效，`helpcode_fallback_resources()` 只能从记录里找。
    if original.join("helpcodes").is_dir() {
        document["helpcode_fallback_resources"] = json!(original);
    }
    if let Some(languages) = dictionary_updates::languages(state_root, edition)
        .and_then(|p| p.to_str().map(str::to_owned))
        .or_else(|| installed_language_dictionaries(&original))
    {
        document["language_dictionaries"] = json!(languages);
    }
}

/// 状态目录里 `edition` 的偏好。还没有偏好文件时，先把此刻读到的偏好写成第一份文件（[`PreferencesStore::write_first_document`]），理由见 [`prepare_host_configuration_for_edition`]。必须在建用户词库代次之前调用：没有偏好文件时，状态目录有没有被准备过决定触屏键盘按新装还是按升级前的默认方案。
///
/// 已有的偏好文件读不了（更新的版本写的取值、本版本校验更严、写坏的字节）时不让准备失败，否则用户完全打不了字（#9802 那次 iOS 键盘、HarmonyOS 和 Windows 的 Server 都是这样）：改用在内存里救下的设置（[`PreferencesStore::load_for_runtime`]），文件不动，原因经诊断出口报告。只有存储本身出错时准备才失败。
fn edition_preferences(
    state_root: &Path,
    edition: &'static Edition,
) -> Result<Preferences, Box<dyn std::error::Error>> {
    let store = PreferencesStore::for_edition(state_root, edition);
    match store.write_first_document() {
        Ok(snapshot) => Ok(snapshot.preferences),
        Err(msime_client_core::preferences::PreferencesError::Io(error)) => Err(error.into()),
        Err(_) => {
            let runtime = store.load_for_runtime()?;
            report_unreadable_preferences(&runtime);
            Ok(runtime.snapshot.preferences)
        }
    }
}

/// [`prepare_host_configuration_for_edition`] 按给定的锁文件和按需下载清单准备；测试借它在各平台上检查 macOS 的发货规则。
fn prepare_shipped_host_configuration(
    resources: &std::path::Path,
    state_root: &std::path::Path,
    specification: &ResourceSet,
    on_demand: &[&[&str]],
    edition: &'static Edition,
) -> Result<String, Box<dyn std::error::Error>> {
    let resources = without_verbatim_prefix(std::fs::canonicalize(resources)?);
    let state_root = std::path::absolute(state_root)?;
    verify_resources_once(&resources, specification, &state_root, on_demand)?;
    // 偏好要在建 `user/dictionaries` 之前读：没有偏好文件时，以前的版本准备过的状态目录按升级前的默认方案，新装按现在的默认方案，建了代次目录就分不清了。
    let preferences = edition_preferences(&state_root, edition)?;
    // 用户词库日志读不出是数据库时，代次准备会把它改名挪开、从空日志开始，否则回放每次都失败、宿主永远起不来。在这里先挪，好经诊断出口报出来；准备代次时再查一遍只是空操作。
    let journal = state_root
        .join("user")
        .join(msime_engine::assets::USER_JOURNAL);
    if let Some(moved) = msime_engine::quarantine_corrupt_journal(&journal)? {
        crate::diagnostics::report(
            "user dictionary journal moved aside",
            &format!(
                "{} is not a database; learning starts again from an empty journal",
                moved.display()
            ),
        );
    }
    // 代次按本版本的方案准备：不含全拼、双拼、五笔的版本（日文、越南文、藏文）随包不带 msime-pinyin.db，代次里也没有它；full 的方案是全部，与以前相同。
    let prepared = msime_engine::host::prepare_options_for(
        resources.to_str().ok_or("non-UTF-8 resource path")?,
        state_root
            .join("user")
            .to_str()
            .ok_or("non-UTF-8 state path")?,
        state_root
            .join("cache")
            .to_str()
            .ok_or("non-UTF-8 cache path")?,
        // 代次按完整锁文件计算，不随发布包是否内置日文词典而变：user/dictionaries/<generation> 和 refreshed_host_options 都保持原样，升级后不会重新准备，仍在运行的旧版输入法也不会。
        &specification.generation()?,
        engine_schemes(edition),
    )?;
    // 两个租约锁文件在这里就建好：对状态目录没有写权限的宿主（iOS 键盘没有完全访问）只能只读打开已有的锁文件取租约，自己建不出来（#10945，见 `read_only_state`）。取到就放；正被维护占着时文件也已经在了。
    let _ = DictionaryAccess::try_session(
        Path::new(&prepared.user_data),
        Path::new(&prepared.dictionaries),
    );
    // 先记下状态目录属于哪个版本：之后只拿到这个目录的偏好存储（各平台的 C ABI、设置应用）靠它取本版本的默认偏好。full 什么也不写。
    edition.record_in(&state_root)?;
    Ok(serde_json::to_string_pretty(&prepared_host_options(
        prepared,
        &resources,
        &state_root,
        preferences,
        edition,
    )?)?)
}

/// 准备好的引擎路径上的宿主选项：可写的准备（[`prepare_shipped_host_configuration`]）和只读的准备（[`read_only_state`]）共用，`resources` 是校验过的资源目录。
fn prepared_host_options(
    prepared: msime_engine::host::EngineOptions,
    resources: &Path,
    state_root: &Path,
    preferences: Preferences,
    edition: &'static Edition,
) -> Result<HostOptions, Box<dyn std::error::Error>> {
    Ok(HostOptions {
        api_version: 1,
        resources: prepared.resources,
        helpcode_fallback_resources: None,
        user_data: prepared.user_data,
        cache: prepared.cache,
        dictionaries: prepared.dictionaries,
        preferences,
        preferences_directory: Some(
            state_root
                .to_str()
                .ok_or("non-UTF-8 state path")?
                .to_owned(),
        ),
        phrase_preedit: None,
        selection_statistics: None,
        keyboard_reranker: None,
        rerank_models: None,
        pause_rerank: None,
        quick_phrase_candidates: None,
        korean_romaja: None,
        clipboard_history_path: None,
        online_provider_socket: None,
        translation_provider_socket: None,
        cloud_dictionary_provider_socket: None,
        cloud_clipboard_provider_socket: None,
        voice_provider_socket: None,
        // Written only when a model has actually been installed as its own artifact; a host that
        // places one beside the dictionaries needs no configuration.
        sentence_model: None,
        settled_model: settled_model_beside(resources),
        sound_packs: None,
        plugin_packs: None,
        language_dictionaries: installed_language_dictionaries(resources),
        edition: (!edition.is_full()).then_some(edition),
        read_only_state: None,
    })
}

/// A runtime options refresh found that the recorded resource directory does not hold the resource set this build pins.
///
/// This is the state a user who downloaded the dictionaries (rather than getting them from the package) is left in after an upgrade that raised the dictionary version: the package replaced the lock but nothing replaced the files. It is told apart from every other refresh failure because only this one has a fix the user can run, `msime-linux-setup --update --download`. The C ABI passes errors through as their `Display` text, so the stable part of the contract is the `dictionary_outdated:` prefix; what follows it is diagnostic and may name private paths.
#[derive(Debug)]
pub struct DictionaryOutdated(msime_client_core::resources::ResourceError);

impl std::fmt::Display for DictionaryOutdated {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(formatter, "{DICTIONARY_OUTDATED_PREFIX} {}", self.0)
    }
}

impl std::error::Error for DictionaryOutdated {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        Some(&self.0)
    }
}

/// How a [`DictionaryOutdated`] error begins once it has crossed the C ABI as text.
pub const DICTIONARY_OUTDATED_PREFIX: &str = "dictionary_outdated:";

/// Turn a verification failure out of `prepare_host_configuration` into [`DictionaryOutdated`], leaving every other error as it was. Only a length, digest or directory-content mismatch counts: an unreadable file or an invalid compiled lock is not something a download fixes.
fn outdated_resources(error: Box<dyn std::error::Error>) -> Box<dyn std::error::Error> {
    use msime_client_core::resources::ResourceError;
    match error.downcast::<ResourceError>() {
        Ok(resource) => match *resource {
            outdated @ (ResourceError::Integrity | ResourceError::ExistingGeneration(_)) => {
                Box::new(DictionaryOutdated(outdated))
            }
            other => Box::new(other),
        },
        Err(error) => error,
    }
}

fn reject_symlinked_options_parent(path: &Path) -> std::io::Result<()> {
    let mut current = path.parent();
    while let Some(candidate) = current {
        match std::fs::symlink_metadata(candidate) {
            Ok(metadata) if metadata.file_type().is_symlink() => {
                if msime_path_trust::is_trusted_system_alias(candidate) {
                    current = candidate.parent();
                    continue;
                }
                return Err(std::io::Error::new(
                    std::io::ErrorKind::InvalidInput,
                    "options path has a symbolic-link parent",
                ));
            }
            Ok(_) => {}
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
            Err(error) => return Err(error),
        }
        current = candidate.parent();
    }
    Ok(())
}

/// Bring a published HostOptions file up to the installed dictionary generation.
///
/// A package upgrade replaces the resource bundle in place but leaves each user's options pointing at working dictionaries copied from the previous bundle, so the new dictionary never reaches the Engine and the user-dictionary replay the Windows installer runs after an upgrade never happens. When the recorded dictionaries directory is not the generation the installed lock describes, this prepares that generation (the Engine copies the new dictionaries and replays the user journal into them) and rewrites only `resources` and `dictionaries`, keeping every other key a setup or the settings app wrote. A current file is only read.
///
/// Returns whether the file was rewritten. Run it before the caller's own sessions exist. The previous generation is never modified, so a host still using it keeps working until it restarts. A symlink, or a document whose paths do not follow the layout `prepare_host_configuration` produces, is left alone rather than guessed at. When the recorded resources do not match the compiled lock the error is [`DictionaryOutdated`] and the file is left as it was.
pub fn refresh_host_options(path: &std::path::Path) -> Result<bool, Box<dyn std::error::Error>> {
    refresh_options_file(path, false, None)
}

/// 给自带一份已校验资源的宿主用的 [`refresh_host_options`]（macOS 设置应用 bundle 里的 `EngineResources` 就是这样一份）：记录的资源目录与编译进来的词库锁不符（[`DictionaryOutdated`]）时，改用 `bundled` 准备新代次，此后 `resources` 指向它。
///
/// 记录的资源目录不一定是安装包会替换的那一个。手工暂存到 Application Support 的目录、在输入法「准备词库」里选的目录，都停在暂存时的代次上，之后每次升级都以 [`DictionaryOutdated`] 失败，用户既拿不到新词库，也拿不到安装包放在自带资源旁的粤语、注音与笔画词库。记录的目录仍是当前代次，或者失败是别的原因时，处理与 [`refresh_host_options`] 完全相同；这里同样不碰 `language_dictionaries`。
pub fn refresh_host_options_from(
    path: &std::path::Path,
    bundled: &std::path::Path,
) -> Result<bool, Box<dyn std::error::Error>> {
    refresh_options_file(path, false, Some(bundled))
}

/// 在 [`refresh_host_options`] 之外，不论代次是否变化，都让 `language_dictionaries` 跟上资源目录旁实际安装的粤语、注音与笔画词库；两项都不需要改时只读一次文件。代次准备失败也不会挡住这一项：仍按记录的资源目录更新这个键，然后再返回准备失败的错误，`resources` 与 `dictionaries` 保持原样。
///
/// 只有输入法进程自己在启动时、任何会话读取这份文件之前调用它。每个输入法会话都会重读这份文件，而 `HostOptions` 拒绝未知键，往一个仍被旧版输入法读取的文件里加键会让它再也开不了会话。设置应用升级后旧版输入法可能还在运行，所以设置应用自己的刷新是 [`refresh_host_options`]；运行这段代码的输入法认识它写入的键。
pub fn refresh_host_options_with_language_dictionaries(
    path: &std::path::Path,
) -> Result<bool, Box<dyn std::error::Error>> {
    refresh_options_file(path, true, None)
}

fn refresh_options_file(
    path: &std::path::Path,
    language_dictionaries: bool,
    bundled: Option<&std::path::Path>,
) -> Result<bool, Box<dyn std::error::Error>> {
    let parent = path.parent().ok_or("runtime options have no directory")?;
    let name = path
        .file_name()
        .ok_or("runtime options have no file name")?;
    let directory = msime_client_core::file_lock::open_private_directory(parent)?;
    reject_symlinked_options_parent(path)?;
    let locator = std::fs::symlink_metadata(path)?;
    if locator.file_type().is_symlink() {
        return Ok(false);
    }
    let file = msime_client_core::file_lock::open_private_file_at(&directory, name)?;
    let metadata = file.metadata()?;
    // The file can be replaced or grow after symlink_metadata returns. Read through a
    // limit-aware handle so that the size check remains effective across that race.
    let bytes =
        crate::bounded_file::read(file, HOST_OPTIONS_DOCUMENT_LIMIT as u64).map_err(|error| {
            if error.kind() == std::io::ErrorKind::InvalidData {
                Box::<dyn std::error::Error>::from("runtime options exceed 1 MiB")
            } else {
                Box::<dyn std::error::Error>::from(error)
            }
        })?;
    let document: Value = serde_json::from_slice(&bytes)?;
    // 刷新可能把 `resources` 换成别的目录（新代次、应用包里的那份），换之前先把旧目录里的自定义辅助码表搬到状态根下。
    if let Some(state) = document["preferences_directory"]
        .as_str()
        .map(Path::new)
        .filter(|state| state.is_absolute())
    {
        let sources: Vec<&Path> = ["resources", "helpcode_fallback_resources"]
            .into_iter()
            .filter_map(|key| document[key].as_str().map(Path::new))
            .collect();
        adopt_custom_helpcodes(state, &sources);
    }
    // 文档记录的版本，缺省是 full。新代次按同一个版本准备；`refreshed_layout` 只替换 `resources` 和 `dictionaries`，`edition` 键原样保留。
    let edition =
        Edition::of_host_options(&document).ok_or("runtime options name an unknown edition")?;
    // 已安装的代次要和 `prepare_host_configuration_for_edition` 用同一份锁比较，否则不是 full 的版本每次刷新都会被当成过期。
    let baseline = edition.resource_set()?;
    let state = document["preferences_directory"].as_str().map(Path::new);
    let updated = state
        .and_then(|state| dictionary_updates::selected_resources(state, &baseline))
        .filter(|(path, set)| {
            state.is_some_and(|state| verify_resources_once(path, set, state, &[]).is_ok())
        });
    let specification = updated.as_ref().map(|(_, set)| set).unwrap_or(&baseline);
    let fallback = state.and_then(|state| {
        msime_client_providers::dictionary_updates::bundled_resources(state, &baseline)
    });
    let prepared = refreshed_host_options(
        &document,
        &specification.generation()?,
        updated
            .as_ref()
            .map(|(path, _)| path.as_path())
            .or(bundled)
            .or(fallback.as_deref()),
        Path::is_dir,
        |resources, state| {
            Ok(serde_json::from_str(
                &prepare_host_configuration_for_edition(resources, state, edition)
                    .map_err(outdated_resources)?,
            )?)
        },
    );
    // 语言词库随安装包到来，与词库代次无关；代次准备失败（最常见的是没有任何安装包会升级的资源目录，见 `refresh_host_options_from`）不能让它们进不了配置。
    let languages = if language_dictionaries {
        let current = match &prepared {
            Ok(Some(prepared)) => prepared,
            _ => &document,
        };
        with_installed_language_dictionaries(current)?
    } else {
        None
    };
    let prepared = match prepared {
        Ok(prepared) => prepared,
        Err(error) => {
            if let Some(languages) = languages {
                replace_options_file(&directory, name, &metadata, &languages)?;
            }
            return Err(error);
        }
    };
    let Some(refreshed) = languages.or(prepared) else {
        return Ok(false);
    };
    replace_options_file(&directory, name, &metadata, &refreshed)?;
    Ok(true)
}

/// 用已打开的父目录句柄原子替换配置文件，保留原有权限。
fn replace_options_file(
    directory: &msime_client_core::file_lock::PrivateDirectory,
    name: &std::ffi::OsStr,
    metadata: &std::fs::Metadata,
    document: &Value,
) -> Result<(), Box<dyn std::error::Error>> {
    let mut serialized = serde_json::to_vec_pretty(document)?;
    serialized.push(b'\n');
    msime_client_core::file_lock::replace_private_file_at(
        directory,
        name,
        &serialized,
        &metadata.permissions(),
    )?;
    Ok(())
}

/// 把输入法进程这次启动准备好的词库代次写进已发布的 `runtime-options.json`，只改 `dictionaries` 一个键；文件已经是这个代次时只读不写。返回是否改写了文件。
///
/// Windows 的 Server 每次启动都重新准备宿主（`msime_client_prepare_host`），自己的会话用准备出的文档；`runtime-options.json` 却只在首次运行时写下（`FirstRun.h`）。升级换了词库锁、或者装上了在线词库更新之后，Server 的会话读新代次，而照这份文件工作的设置窗口、`msime-mcp` 和各应用进程里的 TIP 还在旧代次上：设置里新增的快捷短语和五笔词条写进旧代次，Server 要等下次启动回放日志才看得到，用户看到的就是「加了没用」（#9434）。
///
/// 只改 `dictionaries`，不动 `resources`：在线词库更新的资源目录在状态目录下，而 Server 启动时从这份文件读 `resources` 并要求它与状态目录不相交，改了会让 Server 下次起不来。词库新增、编辑和查找都只经过代次里的工作副本，`resources` 留在安装包目录不影响它们。两份文档都必须是准备布局（[`prepared_layout`]）且属于同一个状态目录，否则原样不动；写入的路径沿用文件自己的拼写，只换代次目录名。
pub fn publish_prepared_dictionaries(
    path: &Path,
    prepared: &Value,
) -> Result<bool, Box<dyn std::error::Error>> {
    let parent = path.parent().ok_or("runtime options have no directory")?;
    let name = path
        .file_name()
        .ok_or("runtime options have no file name")?;
    let directory = msime_client_core::file_lock::open_private_directory(parent)?;
    reject_symlinked_options_parent(path)?;
    if std::fs::symlink_metadata(path)?.file_type().is_symlink() {
        return Ok(false);
    }
    let file = msime_client_core::file_lock::open_private_file_at(&directory, name)?;
    let metadata = file.metadata()?;
    let bytes = crate::bounded_file::read(file, HOST_OPTIONS_DOCUMENT_LIMIT as u64)?;
    let mut document: Value = serde_json::from_slice(&bytes)?;
    let (Some((_, published, state)), Some((_, generation, prepared_state))) =
        (prepared_layout(&document), prepared_layout(prepared))
    else {
        return Ok(false);
    };
    // 同一个状态目录可以写成不同的字面路径（Windows 的盘符大小写、短文件名），按规范化后的路径比较；文件记的状态目录已经不在，就不是这次准备的宿主的文件。
    let same_state = std::fs::canonicalize(state).is_ok_and(|state| {
        std::fs::canonicalize(prepared_state).is_ok_and(|prepared| state == prepared)
    });
    if !same_state {
        return Ok(false);
    }
    // 两份文档的拼写可能不同，只取代次目录名，接在文件自己的 `user_data/dictionaries` 下：照搬准备出的整条路径会让 `dictionaries` 与文件里的 `user_data` 拼写不一致，文件从此不再是准备布局，之后的发布和刷新都会跳过它。
    let (Some(current), Some(generation_name)) = (published.parent(), generation.file_name())
    else {
        return Ok(false);
    };
    if published.file_name() == Some(generation_name) {
        return Ok(false);
    }
    document["dictionaries"] = Value::String(
        current
            .join(generation_name)
            .to_str()
            .ok_or("dictionary generation path is not UTF-8")?
            .to_owned(),
    );
    replace_options_file(&directory, name, &metadata, &document)?;
    Ok(true)
}

/// 随包资源所在的目录：安装包里 Engine 资源目录的上一级，设置应用在这里找背单词的内置词书（`wordbooks/`）。
///
/// 词库在线更新后，准备出的文档里 `resources` 指向状态目录下的下载代次，那里没有随包资源；这时取更新记录里的原安装包目录，与 [`prepare_host_with_updates`] 给音效包和插件包定位、[`with_installed_language_dictionaries`] 找语言词库的规则相同。文档不是准备布局、或没有可用的更新记录时用 `resources` 本身；`resources` 不是绝对路径时为 `None`。
pub fn bundled_resource_root(document: &Value) -> Option<PathBuf> {
    let resources = document
        .get("resources")
        .and_then(Value::as_str)
        .map(Path::new)
        .filter(|resources| resources.is_absolute())?;
    let bundled = prepared_layout(document)
        .and_then(|(_, _, state)| {
            let baseline = Edition::of_host_options(document)?.resource_set().ok()?;
            msime_client_providers::dictionary_updates::bundled_resources(state, &baseline)
        })
        .filter(|bundled| bundled.is_dir());
    bundled
        .as_deref()
        .unwrap_or(resources)
        .parent()
        .map(Path::to_path_buf)
}

/// The `resources`, `dictionaries` and state directory of a document in the layout `prepare_host_configuration` produces, or `None` for any other document.
fn prepared_layout(document: &Value) -> Option<(&Path, &Path, &Path)> {
    let path = |key: &str| {
        document
            .get(key)
            .and_then(Value::as_str)
            .map(Path::new)
            .filter(|path| path.is_absolute())
    };
    let (resources, user_data, dictionaries, state) = (
        path("resources")?,
        path("user_data")?,
        path("dictionaries")?,
        path("preferences_directory")?,
    );
    (user_data == state.join("user")
        && dictionaries.parent() == Some(user_data.join("dictionaries").as_path()))
    .then_some((resources, dictionaries, state))
}

/// `refresh_host_options` 会发布的配置；文件已是当前代次或不符合准备布局时为 `None`。记录的资源目录是 [`DictionaryOutdated`]、而宿主自带 `bundled` 资源时，改用它准备代次。
fn refreshed_host_options(
    document: &Value,
    generation: &str,
    bundled: Option<&Path>,
    exists: impl Fn(&Path) -> bool,
    mut prepare: impl FnMut(&Path, &Path) -> Result<Value, Box<dyn std::error::Error>>,
) -> Result<Option<Value>, Box<dyn std::error::Error>> {
    let Some((resources, dictionaries, state)) = prepared_layout(document) else {
        return Ok(None);
    };
    // 记录的资源目录已经不存在，最常见的是用户把设置应用挪了位置（例如从 /Applications 挪到 ~/Applications）：代次没变，只看代次就会让 `resources` 一直指向不存在的旧路径，下一次开会话就找不到词库。带着 bundle 刷新时改从 bundle 准备，不论代次是否变化。
    if let Some(bundled) = bundled.filter(|bundled| *bundled != resources && !exists(resources)) {
        return refreshed_layout(document, prepare(bundled, state)?).map(Some);
    }
    if dictionaries.file_name().and_then(|name| name.to_str()) == Some(generation) {
        return Ok(None);
    }
    let prepared = match (prepare(resources, state), bundled) {
        (Err(error), Some(bundled)) if error.is::<DictionaryOutdated>() && bundled != resources => {
            prepare(bundled, state)?
        }
        (prepared, _) => prepared?,
    };
    refreshed_layout(document, prepared).map(Some)
}

/// `document` with `resources` and `dictionaries` taken from what `prepare_host_configuration` returned.
fn refreshed_layout(
    document: &Value,
    prepared: Value,
) -> Result<Value, Box<dyn std::error::Error>> {
    let mut refreshed = document.clone();
    for key in ["resources", "dictionaries"] {
        refreshed[key] = prepared
            .get(key)
            .filter(|value| value.is_string())
            .cloned()
            .ok_or("prepared options are incomplete")?;
    }
    if let Some(value) = prepared
        .get("language_dictionaries")
        .filter(|v| v.is_string())
    {
        refreshed["language_dictionaries"] = value.clone();
    } else if document["language_dictionaries"]
        .as_str()
        .is_some_and(|p| p.contains("dictionary-updates"))
    {
        refreshed
            .as_object_mut()
            .ok_or("invalid host options")?
            .remove("language_dictionaries");
    }
    for key in ["settled_model", "sound_packs", "plugin_packs"] {
        if refreshed.get(key).is_none() {
            if let Some(value) = prepared.get(key) {
                refreshed[key] = value.clone();
            }
        }
    }
    Ok(refreshed)
}

/// 为准备流程生成的文档补齐语言词库路径；无需变化或布局不匹配时返回 `None`。
///
/// 优先资源相邻目录，其次已校验的下载语言代次，最后是更新记录中的原安装包目录。
/// 主词库代次不变也需刷新；显式指定且仍存在的其他目录继续保留。
fn with_installed_language_dictionaries(
    document: &Value,
) -> Result<Option<Value>, Box<dyn std::error::Error>> {
    let Some((resources, _, state)) = prepared_layout(document) else {
        return Ok(None);
    };
    let beside = language_dictionaries_directory(resources)
        .and_then(|directory| directory.to_str().map(str::to_owned));
    let recorded = document
        .get("language_dictionaries")
        .and_then(Value::as_str);
    // 指向别处、而且那个目录还在的记录是有意为之，原样保留；已经不存在的记录（应用挪了位置后留下的旧路径）换成资源目录旁实际安装的那份。
    if recorded
        .is_some_and(|recorded| Some(recorded) != beside.as_deref() && Path::new(recorded).is_dir())
    {
        return Ok(None);
    }
    // 主词库可以位于下载代次中，语言词库仍由更新记录或原安装包提供。
    let installed = installed_language_dictionaries(resources).or_else(|| {
        let edition = Edition::of_host_options(document)?;
        dictionary_updates::languages(state, edition)
            .and_then(|path| path.to_str().map(str::to_owned))
            .or_else(|| {
                let baseline = edition.resource_set().ok()?;
                let bundled = msime_client_providers::dictionary_updates::bundled_resources(
                    state, &baseline,
                )?;
                installed_language_dictionaries(&bundled)
            })
    });
    if recorded == installed.as_deref() {
        return Ok(None);
    }
    let mut refreshed = document.clone();
    let object = refreshed
        .as_object_mut()
        .ok_or("runtime options are not an object")?;
    match installed {
        Some(directory) => {
            object.insert("language_dictionaries".to_owned(), Value::String(directory));
        }
        None => {
            object.remove("language_dictionaries");
        }
    }
    Ok(Some(refreshed))
}

/// The reason prefix for an entry this layer or the Engine refuses on its own terms. Callers map it to one error code, so it stays stable while the part after the colon says which rule failed.
pub const INVALID_DICTIONARY_ENTRY: &str = "invalid dictionary entry";

pub(crate) fn invalid_dictionary_entry(reason: &str) -> String {
    format!("{INVALID_DICTIONARY_ENTRY}: {reason}")
}

/// 本版本没有中文词库时编辑拼音、五笔或快捷短语的拒绝原因。
pub(crate) const NO_CHINESE_DICTIONARY: &str =
    "this edition of the input method has no Chinese dictionary; only English words can be edited";

/// `kind` 的词能不能在 `options` 的版本里编辑。不含全拼、双拼、五笔的版本（日文、越南文、藏文）随包不带 msime-pinyin.db，拼音、五笔和快捷短语都无处可存，只有英文词和粤语词（粤语词只记在用户日志里）能编辑（`SchemeSet::reads_main_dictionary`）。在加锁之前就拒绝，把原因告诉调用方，而不是让 Engine 拒绝后报成笼统的「dictionary edit rejected」。
pub(crate) fn require_dictionary_kind(
    options: &EngineOptions,
    kind: msime_engine::host::DictionaryKind,
) -> Result<(), String> {
    if kind.stored_without_main_dictionary() || options.enabled_schemes.reads_main_dictionary() {
        Ok(())
    } else {
        Err(NO_CHINESE_DICTIONARY.into())
    }
}

/// Edit only after every participating host has destroyed its sessions.
/// Busy is retryable without cancelling any composition. The host must recreate
/// sessions after success; no native/Tauri management command is exposed yet.
///
/// An entry the Engine refuses is reported as `invalid dictionary entry: <reason>` with the Engine's reason, checked before anything is locked. Those reasons are fixed sentences in `validate_personal_dictionary_entry` that never repeat the submitted entry; collapsing them into one generic "rejected" left the settings page telling the user to retry an entry that could never be saved. Every other Engine diagnostic is still withheld, since it may include user text.
pub fn edit_personal_dictionary(
    options: &EngineOptions,
    previous: Option<&msime_engine::host::DictionaryEntry>,
    replacement: Option<&msime_engine::host::DictionaryEntry>,
    request_id: &str,
) -> Result<(), String> {
    validate_personal_dictionary_edit(options, previous, replacement, request_id)?;
    let access = DictionaryAccess::try_maintenance(
        std::path::Path::new(&options.user_data),
        std::path::Path::new(&options.dictionaries),
    )
    .map_err(|_| "dictionary access unavailable")?
    .ok_or("dictionary maintenance busy")?;
    edit_personal_dictionary_with_access(&access, options, previous, replacement, request_id)
}

/// 在调用方持有维护租约时校验并应用一个词条改动。
/// 租约按借用传入，让有界批次共用一个独占窗口，不必为每个待处理词条重新取锁。
pub(crate) fn edit_personal_dictionary_with_access(
    _access: &DictionaryAccess,
    options: &EngineOptions,
    previous: Option<&msime_engine::host::DictionaryEntry>,
    replacement: Option<&msime_engine::host::DictionaryEntry>,
    request_id: &str,
) -> Result<(), String> {
    validate_personal_dictionary_edit(options, previous, replacement, request_id)?;
    msime_engine::host::dictionary_edit(options, previous, replacement, request_id)
        .map_err(|_| "dictionary edit rejected".into())
}

fn validate_personal_dictionary_edit(
    options: &EngineOptions,
    previous: Option<&msime_engine::host::DictionaryEntry>,
    replacement: Option<&msime_engine::host::DictionaryEntry>,
    request_id: &str,
) -> Result<(), String> {
    for entry in previous.iter().chain(replacement.iter()) {
        require_dictionary_kind(options, entry.kind)?;
    }
    // The previous row is one the list returned, whose weight learning may have lifted past the ceiling a new entry is held to.
    for entry in previous.iter() {
        msime_engine::host::dictionary_validate_previous(entry)
            .map_err(|error| invalid_dictionary_entry(&error.to_string()))?;
    }
    for entry in replacement.iter() {
        msime_engine::host::dictionary_validate(entry)
            .map_err(|error| invalid_dictionary_entry(&error.to_string()))?;
    }
    if request_id.is_empty() {
        return Err("dictionary request id required".into());
    }
    Ok(())
}

/// A host-owned view of one entry in the verified local Emoji catalog.
#[derive(Clone, Debug, Serialize)]
pub struct LocalEmojiCatalogItem {
    pub text: String,
    pub annotation: String,
    pub group: String,
}

#[derive(Clone, Debug, Serialize)]
pub struct LocalEmojiCatalogSlice {
    pub items: Vec<LocalEmojiCatalogItem>,
    pub next_offset: usize,
    pub complete: bool,
}

/// Read catalog rows without collapsing equal text from distinct categories.
// Not unix-gated: the bodies only call the engine, which builds on Windows too. The gate was a porting gap, and it left the Windows desktop falling back to the compact built-in catalog - 97 emoji against the several thousand rows in msime-others.db - behind a permanent "catalog failed to load" banner.
pub fn local_emoji_catalog_slice(
    resources: &str,
    category: &str,
    offset: usize,
    limit: u16,
) -> Result<LocalEmojiCatalogSlice, &'static str> {
    if !std::path::Path::new(resources).is_absolute() {
        return Err("resources path must be absolute");
    }
    if limit == 0 || limit > 4096 {
        return Err("invalid local emoji page size");
    }
    msime_engine::host::emoji_catalog_slice(resources, "", category, "", offset, limit, "")
        .map(|page| LocalEmojiCatalogSlice {
            items: page
                .items
                .into_iter()
                .map(|item| LocalEmojiCatalogItem {
                    text: item.text,
                    annotation: item.annotation,
                    group: item.group,
                })
                .collect(),
            next_offset: page.next_offset,
            complete: page.complete,
        })
        .map_err(|_| "local emoji catalog unavailable")
}

pub use msime_client_services::plugins::symbol_set::PluginSymbolGroup;

/// 插件目录 `root` 下已安装的符号集的全部组，供宿主追加到内置符号目录之后：`symbols` 组放在以 `pack_name` 为上级分类的分组下，`kaomoji` 组放在颜文字的 All 之后。读几个小清单：不要在按键路径上调用。
pub fn plugin_symbol_groups(root: &std::path::Path) -> Vec<PluginSymbolGroup> {
    msime_client_services::plugins::symbol_set::plugin_symbol_groups(root)
}

#[derive(Clone, Debug, Serialize)]
pub struct LocalSymbolCatalogGroup {
    pub parent: String,
    pub title: String,
    pub items: Vec<LocalEmojiCatalogItem>,
}

/// Preserve Engine-owned symbol parent categories and subgroup order.
pub fn local_symbol_catalog(resources: &str) -> Result<Vec<LocalSymbolCatalogGroup>, &'static str> {
    if !std::path::Path::new(resources).is_absolute() {
        return Err("resources path must be absolute");
    }
    let groups = msime_engine::host::emoji_symbol_groups(resources)
        .map_err(|_| "local symbol catalog unavailable")?;
    let mut result = Vec::with_capacity(groups.len());
    let mut remaining_pages = 256usize;
    for group in groups {
        let mut items = Vec::new();
        let mut first_page = true;
        let mut offset = 0usize;
        loop {
            if remaining_pages == 0 {
                return Err("local symbol catalog exceeds limit");
            }
            remaining_pages -= 1;
            let page = msime_engine::host::emoji_catalog_slice(
                resources,
                "",
                "symbols",
                &group.title,
                offset,
                512,
                &group.parent,
            )
            .map_err(|_| "local symbol catalog unavailable")?;
            if first_page {
                // The engine exposes pages rather than a total count. Use the first
                // page's actual item count as the only reliable initial capacity.
                items = Vec::with_capacity(page.items.len());
                first_page = false;
            }
            let complete = page.complete;
            let next_offset = page.next_offset;
            items.extend(page.items.into_iter().map(|item| LocalEmojiCatalogItem {
                text: item.text,
                annotation: item.annotation,
                group: item.group,
            }));
            if complete {
                break;
            }
            if next_offset <= offset {
                return Err("local symbol catalog cursor did not advance");
            }
            offset = next_offset;
        }
        result.push(LocalSymbolCatalogGroup {
            parent: group.parent,
            title: group.title,
            items,
        });
    }
    Ok(result)
}

/// 列出设置页可选的自定义辅助码表：状态根 `state_root` 下的 `helpcodes/custom`（用户自己的表放在这里，升级不会动它）和资源目录里的 `helpcodes/custom`（以前的位置），同一主干取状态根那份，与 Engine 读表的顺序一致。
///
/// 码表文件归 Engine 解析，显示名属于设置界面。路径检查留在宿主边界上，原生调用方和 Tauri 外壳都不能让 client-core 去看一个相对路径。目录不在或读不了时是空列表。`state_root` 为 `None` 时只看资源目录。
pub fn list_custom_helpcode_schemas(
    resources: &str,
    state_root: Option<&str>,
) -> Result<Vec<msime_client_core::helpcode::CustomHelpcodeSchema>, &'static str> {
    let path = std::path::Path::new(resources);
    if !path.is_absolute() {
        return Err("resources path must be absolute");
    }
    let state_root = state_root.map(std::path::Path::new);
    if state_root.is_some_and(|state_root| !state_root.is_absolute()) {
        return Err("state root must be absolute");
    }
    Ok(msime_client_core::helpcode::list_custom_helpcode_schemas_in(path, state_root))
}

fn response(operation: impl FnOnce() -> Result<Value, String>) -> *mut c_char {
    let value = match catch_unwind(AssertUnwindSafe(operation)) {
        Ok(Ok(value)) => json!({ "ok": true, "value": value }),
        Ok(Err(error)) => json!({ "ok": false, "error": error }),
        Err(_) => json!({ "ok": false, "error": "internal runtime failure" }),
    };
    // JSON escapes embedded NUL bytes, so this cannot contain an interior NUL.
    CString::new(value.to_string())
        .expect("JSON contains no NUL")
        .into_raw()
}

fn with_session<T>(
    handle: u64,
    action: impl FnOnce(&mut HostSession) -> Result<T, String>,
) -> Result<T, String> {
    SESSIONS.with(|sessions| {
        let mut sessions = sessions
            .try_borrow_mut()
            .map_err(|_| "reentrant host call")?;
        let runtime = sessions
            .get_mut(&handle)
            .ok_or("unknown session or wrong thread")?;
        action(runtime)
    })
}

fn dispatch(handle: u64, action: Action) -> *mut c_char {
    dispatch_call(handle, action, None)
}

/// 派发一个动作。`host` 只对命令 19、20 有值：动作同 Cancel、Finish，生命周期里的类别是 `HostCommit`（结束原因记 HostCommit）或 `FocusLoss`（上屏来源记 FocusLoss，不出声不画）。各步的先后见 `InputSession::dispatch`。
fn dispatch_call(handle: u64, action: Action, host: Option<lifecycle::InputClass>) -> *mut c_char {
    response(|| dispatch_value(handle, action, host))
}

/// [`dispatch_call`] 的本体，返回值不经 C 字符串，`candidate_preview` 在本进程里打字时直接用它：会话的 `InputSession::dispatch`（偏好应用、打字统计和内置反馈的宿主步骤由 [`SessionSteps`] 给出），序列化 transition，FEEDBACK 开着时插入 `feedback`。
fn dispatch_value(
    handle: u64,
    action: Action,
    host: Option<lifecycle::InputClass>,
) -> Result<Value, String> {
    with_session(handle, |session| {
        let (input, mut steps) = session.split(None);
        let dispatched = input.dispatch(action, host, &mut steps)?;
        let mut value = serde_json::to_value(dispatched.transition).map_err(|e| e.to_string())?;
        if let (Some(effect), Value::Object(fields)) = (dispatched.typing_effect, &mut value) {
            fields.insert("feedback".into(), json!({ "typing_effect": effect }));
        }
        Ok(value)
    })
}

/// 一个会话在两次写统计之间最多记下多少次上屏。正常情况下 `SELECTION_BATCH` 次选词就会写一次，这只是兜底。
const EFFICIENCY_BATCH_LIMIT: usize = 256;

/// 等后台写进统计的上屏批次，和是否已有一个线程在写。
struct EfficiencyQueue {
    /// 每一批：查读音用的 Engine 选项、写入的统计目录和这批上屏。
    pending: Vec<(EngineOptions, PathBuf, Vec<EfficiencyCandidate>)>,
    running: bool,
}

static EFFICIENCY_QUEUE: Mutex<EfficiencyQueue> = Mutex::new(EfficiencyQueue {
    pending: Vec::new(),
    running: false,
});

fn efficiency_queue() -> std::sync::MutexGuard<'static, EfficiencyQueue> {
    EFFICIENCY_QUEUE
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
}

/// 同一时间只有一个线程写效率：已有线程在写时，这一批排进队列由它接着写，不再每次写统计都另开一个线程、另开一次词库。线程在队列空了时才在同一把锁下退出，所以排进去的批次不会没人写。
fn record_efficiency_in_background(
    options: EngineOptions,
    directory: PathBuf,
    commits: Vec<EfficiencyCandidate>,
) {
    {
        let mut queue = efficiency_queue();
        queue.pending.push((options, directory, commits));
        if queue.running {
            return;
        }
        queue.running = true;
    }
    /// 写的时候 panic 也要放下 `running`，否则之后的效率再也没人写。正常退出在看到队列为空的同一把锁下放下，不经过这里。
    struct Running;
    impl Drop for Running {
        fn drop(&mut self) {
            if std::thread::panicking() {
                efficiency_queue().running = false;
            }
        }
    }
    let worker = move || {
        let _running = Running;
        loop {
            let batches = {
                let mut queue = efficiency_queue();
                if queue.pending.is_empty() {
                    queue.running = false;
                    return;
                }
                std::mem::take(&mut queue.pending)
            };
            for (options, directory, commits) in batches {
                record_efficiency(&options, &directory, &commits);
            }
        }
    };
    if std::thread::Builder::new()
        .name("msime-typing-efficiency".into())
        .spawn(worker)
        .is_err()
    {
        // 开不了线程时批次留在队列里，下一次写统计再试。
        efficiency_queue().running = false;
    }
}

/// 把一批上屏算成效率计数写进统计目录 `directory`（[`Statistics`] 的 `directory`）：`typed_keys` 是候选输入码里的字母和数字，`spelled_keys` 是用拼音逐字打出这段文字要按的键数（按全拼数读音字母，双拼也以全拼为基准）；查不到读音（英文、表情、非拼音方案）时按打了多少算多少，不算少按也不算多按。尽力而为：写不进就丢掉。
fn record_efficiency(options: &EngineOptions, directory: &Path, commits: &[EfficiencyCandidate]) {
    let mut efficiency = CommitEfficiency::default();
    for commit in commits {
        let spelled_keys = spelling_keys(options, &commit.text).unwrap_or(commit.typed_keys);
        efficiency.count_commit(
            commit.typed_keys,
            spelled_keys,
            commit.sentence,
            commit.prediction,
        );
    }
    let _ = TypingStatisticsStore::new(directory).record_efficiency(&efficiency);
}

/// 派发选择前从视图里读出的那个候选。
struct EfficiencyCandidate {
    text: String,
    typed_keys: u64,
    sentence: bool,
    prediction: bool,
}

/// How many committing selections a session holds in memory before handing them to the process's pending typing-statistics batch.
///
/// 交出去只是加内存里的计数（`flush_selections`），写文件跟着宿主经 `record` 攒的上屏走：满间隔的 `record`、失焦和销毁、读统计的操作。会话在失焦和销毁时也会交出手里的选词，所以这个数只限定输入框用着时有多少选词赶不上定期的写，也就是进程在输入框里被杀时丢多少：iOS 键盘扩展和 Android 输入法进程可能既不失焦也不销毁就被杀掉。32 次选词是几十秒的输入，对一个只报比例的统计丢得起，也免得每次选词都去取进程级的那把锁。
const SELECTION_BATCH: u64 = 32;

#[cfg(test)]
mod tests;

#[cfg(test)]
fn layout_key_grid_for(
    platform: HostPlatform,
    scheme: Option<SchemeType>,
    preferences: &Preferences,
) -> Option<KeyGrid> {
    session_options::layout_key_grid_for(platform.into(), scheme, &typing_preferences(preferences))
}
