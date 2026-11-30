//! Session lifetime and the voice capture cycle that belongs to one session.
//!
//! Part of the C ABI; see the parent module for what these shims guarantee.

use crate::*;
use msime_engine_runtime::session::focus::NewSession;

/// # Safety
/// `options` must point to `length` readable bytes for this call. Null is rejected.
#[no_mangle]
pub unsafe extern "C" fn msime_client_create(options: *const u8, length: usize) -> *mut c_char {
    response(|| {
        if options.is_null() || length > HOST_OPTIONS_DOCUMENT_LIMIT {
            return Err("invalid options buffer".into());
        }
        // SAFETY: guaranteed by the C caller's documented buffer contract.
        let bytes = unsafe { std::slice::from_raw_parts(options, length) };
        create_session(bytes, SessionUse::Input)
    })
}

/// 会话是给谁用的。
#[derive(Clone, Copy, PartialEq, Eq)]
pub(crate) enum SessionUse {
    /// 宿主的输入会话。
    Input,
    /// 只用来看一串按键给出哪些候选（`candidate_preview`）：不向设置页报告词库代次已经载入（输入法本身可能还在用旧的那一代），不记打字统计。
    Preview,
}

/// `msime_client_create` 的本体，返回新会话的 view。
pub(crate) fn create_session(bytes: &[u8], usage: SessionUse) -> Result<Value, String> {
    let options = serde_json::from_slice(bytes)
        .ok()
        .and_then(HostOptions::from_document)
        .ok_or("invalid options document")?;
    if options.api_version != 1 {
        return Err("unsupported host API version".into());
    }
    options.preferences.validate().map_err(|e| e.to_string())?;
    let applied = options.preferences.clone();
    // Taken before the options are consumed, and kept separate from the engine's own paths.
    let rerank_options = SessionRerankOptions {
        sentence_model: options.sentence_model.clone(),
        keyboard_reranker_allowed: options.keyboard_reranker != Some(false),
        pause_rerank: options.pause_rerank == Some(true),
        rerank_models: options.rerank_models.clone(),
        settled_model: options.settled_model.clone(),
    };
    let phrase_preedit = options.phrase_preedit.unwrap_or(false);
    let statistics_recorded_elsewhere = options.selection_statistics == Some(false);
    // 聚焦时据此重新查找按需下载的资源包，见 `HostSession::refresh_resource_packs`。
    let state_root = absolute_state_root(options.preferences_directory.as_deref());
    let recorded_language_dictionaries = options
        .language_dictionaries
        .as_deref()
        .map(std::path::PathBuf::from);
    let plugin_roots = key_sound::PluginRoots::new(
        options.preferences_directory.as_deref(),
        options.sound_packs.as_deref(),
        options.plugin_packs.as_deref(),
        &options.resources,
    );
    let edition = options.edition();
    let quick_phrase_candidates_requested = options.quick_phrase_candidates.unwrap_or(false);
    let korean_romaja_requested = options.korean_romaja.unwrap_or(false);
    // 对共享状态目录没有写权限的宿主（iOS 键盘没有完全访问，#10945）：学到的东西写不进去，不学；租约只读打开已有的锁文件。
    let read_only_state = options.read_only_state == Some(true);
    let statistics_recorded_elsewhere = statistics_recorded_elsewhere || read_only_state;
    let mut options = options.into_engine_options();
    if read_only_state {
        options.learning = false;
        // 回车学英文词与学习开关分开，学的词写进代次里的 `msime-english.db`：只读布局下那就是随包资源，学一次资源校验就再也过不去（resource length or digest mismatch）。
        options.learn_english_on_enter = false;
    }
    let plugin_tables = plugin_tables::PluginTables::stamp(
        plugin_roots.installed.as_deref(),
        plugin_roots.builtin_packs.as_deref(),
        &options,
        &applied.plugins,
    );
    plugin_tables.fill(
        &plugin_tables::PluginTables::default(),
        plugin_roots.installed.as_deref(),
        &mut options,
    );
    let sound = key_sound::SessionSound::new(key_sound::SoundSettings::new(
        &applied.plugins,
        &plugin_roots,
    ));
    let dictionary_access =
        session_dictionary_access(&options, read_only_state).map_err(str::to_owned)?;
    let generation_lease =
        session_generation_lease(&options, state_root.as_deref(), read_only_state);
    let (input, view) = InputSession::new(
        NewSession {
            options,
            applied: crate::typing_preferences(&applied),
            edition: crate::edition_typing(edition),
            phrase_preedit,
            read_only_state,
            quick_phrase_candidates: quick_phrase_candidates_requested,
            korean_romaja: korean_romaja_requested,
            rerank: rerank_options,
            onnx_source: crate::ffi::onnx_rerank_source,
            sound_packs: plugin_roots.builtin_sounds.as_deref(),
            state_root: state_root.as_deref(),
        },
        |options| {
            // 设置宿主据此判断下载的词库代次是否已经生效。写不进状态目录（例如 iOS 键盘没有完全访问）时设置页退回原来的判断，不影响输入，所以不让会话因此失败；只读宿主干脆不写。
            if let Some(state) = state_root
                .as_deref()
                .filter(|_| usage == SessionUse::Input && !read_only_state)
            {
                let _ = msime_client_providers::dictionary_updates::record_loaded(
                    state,
                    std::path::Path::new(&options.resources),
                );
            }
        },
        |resources, recorded| settled_model_file(resources, recorded, state_root.as_deref()),
    )?;
    // 开关开着的输入会话写一行模型接上没有，诊断日志据此分得清没装、读不了和宿主没给状态目录（#10341）。
    if usage == SessionUse::Input && applied.sentence_association.neural_desktop {
        crate::report_settled_model(
            &input.options.resources,
            state_root.as_deref(),
            input.rerank.settled_model.as_deref(),
            input.rerank.settled_model_attached,
        );
    }

    let output = serde_json::to_value(&view).map_err(|e| e.to_string())?;
    SESSIONS.with(|sessions| {
        sessions.borrow_mut().insert(
            view.session,
            HostSession {
                input,
                applied,
                requested: None,
                preview: usage == SessionUse::Preview,
                statistics_recorded_elsewhere,
                pending_selections: Default::default(),
                pending_efficiency: Default::default(),
                statistics_enabled: None,
                plugin_roots,
                sound,
                plugin_tables,
                state_root,
                recorded_language_dictionaries,
                #[cfg(test)]
                lifecycle_probe: None,
                _dictionary_access: dictionary_access,
                _generation_lease: generation_lease,
            },
        )
    });
    Ok(output)
}

/// 建会话取词库会话租约时，词库正在维护（设置进程在同步个人词库、换代次）的错误文本，宿主据此稍后再建。
const DICTIONARY_MAINTENANCE_BUSY: &str = msime_client_services::dictionary::quiesce::BUSY;

/// 建会话持着的词库会话租约：只读宿主的只读布局读的是随包资源，没有谁会改它，不取租约（`Ok(None)`）；其余只读宿主只读打开已有的锁文件。词库正在维护时是 [`DICTIONARY_MAINTENANCE_BUSY`]。
fn session_dictionary_access(
    options: &EngineOptions,
    read_only_state: bool,
) -> Result<Option<DictionaryAccess>, &'static str> {
    if read_only_state && options.dictionaries == options.resources {
        return Ok(None);
    }
    let lease = if read_only_state {
        DictionaryAccess::try_session_read_only
    } else {
        DictionaryAccess::try_session
    };
    lease(
        std::path::Path::new(&options.user_data),
        std::path::Path::new(&options.dictionaries),
    )
    .map_err(|_| "dictionary access unavailable")?
    .ok_or(DICTIONARY_MAINTENANCE_BUSY)
    .map(Some)
}

/// 在 Engine 打开资源文件之前占用下载的词库代次，会话活着时设置宿主不会把它当旧版本删掉。随包资源、鸿蒙键盘的镜像或者锁文件建不了时没有凭证，不影响输入。只读宿主只读打开装代次时建好的锁文件。
fn session_generation_lease(
    options: &EngineOptions,
    state_root: Option<&std::path::Path>,
    read_only_state: bool,
) -> Option<msime_client_providers::dictionary_updates::GenerationLease> {
    let resources = std::path::Path::new(&options.resources);
    state_root.and_then(|state| {
        if read_only_state {
            msime_client_providers::dictionary_updates::lease_read_only(state, resources)
        } else {
            msime_client_providers::dictionary_updates::lease(state, resources)
        }
    })
}

/// 建会话之前、在输入线程之外先做完建会话里最慢的那一步：把下载的五笔码表并进代次的工作主词库（`msime_engine::host::merge_downloaded_wubi_dictionary`）。第一次并入 142 MB 的码表在安卓模拟器上要 18–25 秒，放在建会话的主线程上就是 ANR：系统杀掉输入法进程，没提交的事务回滚，下一次按键又从头并起，键盘一直卡死重启。
///
/// # Safety
/// `options` must point to `length` readable bytes for this call. Null is rejected.
#[no_mangle]
pub unsafe extern "C" fn msime_client_prepare_session(
    options: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| {
        if options.is_null() || length > HOST_OPTIONS_DOCUMENT_LIMIT {
            return Err("invalid options buffer".into());
        }
        // SAFETY: guaranteed by the C caller's documented buffer contract.
        let bytes = unsafe { std::slice::from_raw_parts(options, length) };
        prepare_session(bytes)
    })
}

/// `msime_client_prepare_session` 的本体：选项按 `msime_client_create` 的规矩解析，持着同样的两把租约并表。词库正在维护时不等也不并，回答 `busy`，之后的建会话照旧自己并（也照旧会因为维护忙而失败、由宿主重试）。
pub(crate) fn prepare_session(bytes: &[u8]) -> Result<Value, String> {
    let options = serde_json::from_slice(bytes)
        .ok()
        .and_then(HostOptions::from_document)
        .ok_or("invalid options document")?;
    if options.api_version != 1 {
        return Err("unsupported host API version".into());
    }
    options.preferences.validate().map_err(|e| e.to_string())?;
    let state_root = absolute_state_root(options.preferences_directory.as_deref());
    let read_only_state = options.read_only_state == Some(true);
    let options = options.into_engine_options();
    let _dictionary_access = match session_dictionary_access(&options, read_only_state) {
        Ok(access) => access,
        Err(DICTIONARY_MAINTENANCE_BUSY) => {
            return Ok(json!({ "wubi_merged": false, "busy": true }));
        }
        Err(error) => return Err(error.into()),
    };
    let _generation_lease =
        session_generation_lease(&options, state_root.as_deref(), read_only_state);
    let merged = msime_engine::host::merge_downloaded_wubi_dictionary(&options)
        .map_err(|e| e.to_string())?;
    Ok(json!({ "wubi_merged": merged, "busy": false }))
}

#[no_mangle]
pub extern "C" fn msime_client_focus(handle: u64, focused: bool) -> *mut c_char {
    response(|| focus_session(handle, focused))
}

/// 写出本进程攒着的打字统计上屏（`record` 的批次）和会话交出的选词位置（`flush_selections`）：`inline` 时在当前线程上写完再返回，否则交给后台线程。
///
/// 失焦和会话销毁都要写：移动宿主的键盘扩展和输入法进程可能在收起后被系统直接杀掉，桌面宿主停下不打字以后最后一批也要等到下一次上屏满间隔才写，设置页一直看不到。宿主另在统计工作线程上调 `flush` 时这里再写一次也只是空转。
pub(crate) fn flush_typing_statistics(inline: bool) {
    if inline {
        msime_client_services::typing_statistics::flush_pending_commits();
    } else {
        msime_client_services::typing_statistics::flush_pending_commits_in_background();
    }
}

/// 失焦时在当前线程上写统计。只有 Windows：它的失焦在服务进程的 IPC 线程上。macOS 的失焦在 IMK 主线程、Linux 的在 GLib 主循环、移动宿主的可能在 UI 线程上，而它们的 `record` 在别的线程上跑：在这里写会把整份读写和 fsync 放到主线程，还可能等统计线程手里那次写的 fsync，所以交给后台线程。
const FLUSHES_TYPING_STATISTICS_INLINE_ON_FOCUS_OUT: bool = cfg!(target_os = "windows");

/// 销毁会话时在当前线程上写统计。桌面宿主销毁会话不频繁，之后进程可能就退出了，后台线程来不及写完；移动宿主（Android 每换一个输入框就销毁重建一次会话，鸿蒙在 ArkTS 里同步销毁）的销毁在 UI 线程上，交给后台线程。
pub(crate) const FLUSHES_TYPING_STATISTICS_INLINE_ON_DESTROY: bool = !cfg!(any(
    target_os = "android",
    target_env = "ohos",
    target_os = "ios"
));

/// `msime_client_focus` 的本体。
pub(crate) fn focus_session(handle: u64, focused: bool) -> Result<Value, String> {
    with_session(handle, |session| {
        // 在换插件表之前采样：换表会刷新打开着的 `/` 列表，这也算这次 focus 的变化。
        let pending = session.input.focus_begin(focused);
        // Focus-out is where a host's field ends, so selections counted in it are handed to the process's statistics batch here rather than waiting for a batch to fill, and `flush_typing_statistics` writes that batch right after. The same goes for the engine's delayed context learning: the iOS keyboard extension and the Android IME process can be killed without ever destroying their sessions, and the engine no longer writes that queue at process exit.
        if !focused {
            session.flush_selections();
            flush_typing_statistics(FLUSHES_TYPING_STATISTICS_INLINE_ON_FOCUS_OUT);
            msime_engine::flush_personal_learning();
        } else {
            session.refresh_plugin_tables();
            // 脚本插件：在本次 focus 的任何事件之前丢弃上一个字段的实例，授权文件或包变了就重读。
            session.lifecycle_focus_in();
            // 设置应用可能刚下载好日文、粤拼、注音、笔画的资源包或落定重排模型；Engine 重建和模型加载在随后的 `focus_finish` 里空闲时进行。
            session.refresh_resource_packs();
            // The settings page may have imported the pack in use again, or removed it, since this session last looked.
            session.sound.restamp();
        }
        let (input, mut steps) = session.split(None);
        let result = input.focus_finish(pending, focused, &mut steps)?;
        serde_json::to_value(result).map_err(|e| e.to_string())
    })
}

#[no_mangle]
pub extern "C" fn msime_client_reset_cache(handle: u64) -> *mut c_char {
    crate::plugin_tables::release_cached_tables();
    dispatch(handle, Action::ResetCache)
}

/// Releases process-level model caches without requiring a live session handle. This is for host
/// memory-pressure callbacks after an input session has already been destroyed.
#[no_mangle]
pub extern "C" fn msime_client_release_process_cache() {
    release_japanese_dictionary_cache();
    release_idle_personal_models();
    crate::plugin_tables::release_cached_tables();
    release_gloss_caches();
}

/// 关掉调用线程缓存的候选释义词库连接和读好的自定义译文，见 `msime_engine::host::release_gloss_caches`。日文词典这类重新加载很贵的模型不动，所以宿主可以在每次键盘收起时调用。
#[no_mangle]
pub extern "C" fn msime_client_release_gloss_caches() {
    release_gloss_caches();
}

#[no_mangle]
pub extern "C" fn msime_client_voice_start(handle: u64) -> *mut c_char {
    response(|| {
        with_session(handle, |session| {
            let generation = session.voice_start().ok_or("voice generation exhausted")?;
            Ok(json!(generation))
        })
    })
}

#[no_mangle]
pub extern "C" fn msime_client_voice_cancel(handle: u64) -> *mut c_char {
    response(|| {
        with_session(handle, |session| {
            session.voice_cancel();
            Ok(Value::Null)
        })
    })
}

/// Capture a bounded PCM16-compatible sample buffer from the default input device. The returned JSON contains only the samples for this call; callers must transport them immediately and must not log or persist them.
#[no_mangle]
pub extern "C" fn msime_client_voice_capture(milliseconds: u32) -> *mut c_char {
    response(|| {
        if !(1..=60_000).contains(&milliseconds) {
            return Err("invalid voice capture duration".into());
        }
        let samples = crate::voice_capture::capture_audio(milliseconds);
        if samples.is_empty() {
            return Err("voice capture unavailable".into());
        }
        Ok(
            json!({ "sample_rate": crate::voice_capture::SAMPLE_RATE, "channels": 1, "samples": samples }),
        )
    })
}

/// The microphones the settings page offers under 「可用录音设备」, the listing the Tauri settings shell's `list_voice_capture_devices` gives on Windows: value `[{backend:"windows", id, label}]`, `id` being `wasapi:` and the WASAPI endpoint id as four lowercase hex digits per UTF-16 unit, at most 128 entries, `[]` when no capture endpoint is available. Other targets fail with "voice capture devices unavailable": their hosts list devices their own way. Enumerates through COM: call off the UI thread. Ids and labels may identify the user's hardware: never log them.
#[no_mangle]
pub extern "C" fn msime_client_voice_capture_devices() -> *mut c_char {
    response(|| {
        #[cfg(target_os = "windows")]
        {
            Ok(Value::Array(crate::voice_capture_device_values(
                "windows",
                crate::voice_capture::capture_devices(),
            )))
        }
        #[cfg(not(target_os = "windows"))]
        {
            Err("voice capture devices unavailable".into())
        }
    })
}

/// Apply asynchronous ASR text only for the active voice token.
///
/// # Safety
/// `text` must point to a readable UTF-8 buffer of `length` bytes and must not
/// be null. The buffer is not retained.
#[no_mangle]
pub unsafe extern "C" fn msime_client_voice_apply(
    handle: u64,
    generation: u64,
    text: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| {
        if text.is_null() || length > 65536 {
            return Err("invalid voice text buffer".into());
        }
        let text = std::str::from_utf8(unsafe { std::slice::from_raw_parts(text, length) })
            .map_err(|_| "voice text is not UTF-8")?;
        with_session(handle, |session| {
            Ok(session
                .voice_apply(generation, text)
                .map(Value::String)
                .unwrap_or(Value::Null))
        })
    })
}
