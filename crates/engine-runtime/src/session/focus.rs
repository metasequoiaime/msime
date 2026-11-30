//! 会话的建立、聚焦与失焦，由 P1C-25 从 host-api 的 `ffi/session.rs` 搬入。销毁会话时的生命周期收尾是 [`InputSession::lifecycle_destroy`]（`crate::lifecycle`）。
//!
//! 宿主一侧的步骤留在宿主，在今天的时点调用这里：建会话前解析和校验 HostOptions、只读覆盖、填插件表、取词库和代次租约，Engine 打开之后记下载入的词库代次（[`InputSession::new`] 的 `engine_opened`），之后报告落定重排模型；聚焦时在 [`InputSession::focus_begin`] 与 [`InputSession::focus_finish`] 之间交出选词和打字统计（失焦），或刷新插件表、脚本、资源包和键音（聚焦）。

use crate::lifecycle::{Call, FeedbackConsumer, Pending};
use crate::prefs::edition::EditionTyping;
use crate::prefs::typing::TypingPreferences;
use crate::rerank::session::{SessionRerank, SessionRerankOptions};
use crate::rerank::{OnnxSourceFn, RerankLocations};
use crate::session::host::SessionHost;
use crate::session::options::{
    host_page_size, host_vertical_candidates, keyboard_reranker_enabled, layout_key_grid,
};
use crate::session::state::{translation_scope_highlighted, InputSession};
use crate::voice::VoiceSessionState;
use crate::{Runtime, Transition, View};
use msime_engine::host::{EngineOptions, Session};
use msime_engine::SchemeType;
use std::path::{Path, PathBuf};

/// 建一个输入会话要的东西：宿主已经按 HostOptions 改好（只读覆盖、插件表）的 Engine 选项、已应用偏好的打字子集、版本，以及 HostOptions 里交给会话的几项宿主能力和重排模型的位置。
pub struct NewSession<'a> {
    pub options: EngineOptions,
    /// HostOptions 里那份偏好的打字子集，会话从它开始。
    pub applied: TypingPreferences,
    pub edition: &'static EditionTyping,
    /// HostOptions 的 `phrase_preedit`。
    pub phrase_preedit: bool,
    /// HostOptions 的 `read_only_state`，见 [`InputSession::read_only_state`]。
    pub read_only_state: bool,
    /// HostOptions 的 `quick_phrase_candidates`，见 [`InputSession::quick_phrase_candidates_requested`]。
    pub quick_phrase_candidates: bool,
    /// HostOptions 的 `korean_romaja`，见 [`InputSession::korean_romaja_requested`]。
    pub korean_romaja: bool,
    /// HostOptions 里重排模型的那几项，在 `options` 被换算之前取出。
    pub rerank: SessionRerankOptions,
    /// 宿主给的 ONNX 模型来源，见 [`OnnxSourceFn`]。
    pub onnx_source: OnnxSourceFn,
    /// 内置音效包所在的目录，逐键重排在这里找随包的 ONNX 模型。
    pub sound_packs: Option<&'a Path>,
    /// 按需下载的资源包所在的状态目录，不是绝对路径时为 `None`。
    pub state_root: Option<&'a Path>,
}

impl InputSession {
    /// 打开 Engine，建好 runtime 和会话状态，返回会话和它的第一个 view。`engine_opened` 在 Engine 刚打开、还没设别的东西时调用一次（宿主在这里记下载入的词库代次），之后的步骤失败时它也已经调用过。`settled_model_file` 按随包资源目录和 HostOptions 记录的路径找落定重排模型文件（资源包要按锁核对，这一步在宿主）。
    pub fn new(
        new: NewSession<'_>,
        engine_opened: impl FnOnce(&EngineOptions),
        settled_model_file: impl FnOnce(&str, Option<&str>) -> Option<PathBuf>,
    ) -> Result<(Self, View), String> {
        let NewSession {
            options,
            applied,
            edition,
            phrase_preedit,
            read_only_state,
            quick_phrase_candidates,
            korean_romaja,
            rerank,
            onnx_source,
            sound_packs,
            state_root,
        } = new;
        let page_size = host_page_size(applied.candidate_page_size);
        let mut engine = Session::new(&options).map_err(|e| e.to_string())?;
        engine_opened(&options);
        // Gate on the scheme actually run, as `apply_pending` does, so a preferred scheme that fell back to Quanpin starts in the same mode a rebuild would give it.
        let default_key_grid = layout_key_grid(SchemeType::from_u8(options.scheme), &applied);
        if default_key_grid.is_some() {
            engine
                .set_key_grid(default_key_grid)
                .map_err(|e| e.to_string())?;
        }
        // Places in `@` mode start off in every engine, so the session carries the preference over itself, as `apply_pending` does on a rebuild.
        engine
            .set_mention_places(applied.local_modes.mention_places)
            .map_err(|e| e.to_string())?;
        // 默认输入状态 says which state a new focus session starts in, and the host applies it as its own English passthrough - letters go straight to the document, with no session involved. It is not the Engine's dedicated English mode, which keeps a session and answers with English word candidates. Seeding one from the other left a session that could never reach Chinese: the host's toggle only flips passthrough, so the "Chinese" half of it was English candidates, and nothing on the way back clears a mode the user never turned on. Dedicated English starts off and is only ever set by the menu row or the hotkey that owns it.
        let mut runtime =
            Runtime::new_with_touch_layout(engine, page_size, applied.touch_keyboard_layout)
                .map_err(|e| e.to_string())?;
        runtime.set_english_first_page_count(applied.mixed_input.first_page_count);
        runtime
            .set_english_online_candidates_enabled(applied.english_online_candidates)
            .map_err(|e| e.to_string())?;
        runtime
            .set_cloud_candidates_enabled(applied.cloud_candidates)
            .map_err(|e| e.to_string())?;
        runtime.set_translation_scope_highlighted(translation_scope_highlighted(&applied));
        runtime.set_phrase_preedit(phrase_preedit);
        runtime.set_backspace_reverts_selection(applied.backspace_reverts_selection);
        runtime.set_escape_keeps_selected_word(applied.escape_keeps_selected_word);
        runtime.set_left_right_navigation(applied.navigation.left_right);
        runtime.set_vertical_candidates(host_vertical_candidates(applied.candidate_layout));
        runtime.set_wubi_auto_commit_unique(applied.wubi_auto_commit_unique);
        runtime.set_wubi_fifth_code_top_commit(applied.wubi_fifth_code_top_commit);
        runtime.set_wubi_candidate_selection(applied.wubi_candidate_selection.clone());
        runtime.set_second_third_candidate(applied.second_third_candidate);
        runtime.set_punctuation_marks(applied.punctuation_marks());
        runtime.set_multilingual_output(
            applied.traditional_chinese_output,
            applied.traditional_chinese_variant,
        );
        // 开关开着时逐键重排器在后台挂，挂好后由 `apply_pending` 在输入空闲时换上；关着时照旧当场放开。落定重排模型在这里同步加载：随包的优先，没有时用已下载的 `settled-model` 资源包，会话打开后才装好的由宿主聚焦时的资源包刷新接上。见 `SessionRerank::create`。
        let rerank = SessionRerank::create(
            &mut runtime,
            rerank,
            onnx_source,
            keyboard_reranker_enabled(&applied.sentence_association, edition),
            RerankLocations {
                resources: &options.resources,
                bundle: options.helpcode_fallback_resources.as_deref(),
                sound_packs,
                state_root,
            },
            |recorded| settled_model_file(&options.resources, recorded),
            applied.sentence_association.neural_desktop,
        );
        let view = runtime.view();
        let mut session = InputSession {
            runtime,
            options,
            edition,
            applied,
            requested: None,
            requested_settled: false,
            preferences_pending: false,
            punctuation_override: None,
            paired_punctuation_override: None,
            punctuation_lock_override: None,
            english_mode: false,
            caps_lock: false,
            page_size_override: None,
            key_grid_override: None,
            statistics_private: false,
            read_only_state,
            quick_phrase_candidates_requested: quick_phrase_candidates,
            korean_romaja_requested: korean_romaja,
            resources_pending: false,
            ai_provider_cache: None,
            ai_credential: None,
            voice: VoiceSessionState::default(),
            rerank,
            lifecycle: None,
        };
        let ai = session.applied.ai_assistant.clone();
        session.set_ai_provider_cache(&ai);
        Ok((session, view))
    }

    /// `msime_client_focus` 的前一半：在宿主换插件表之前采样，换表会刷新打开着的 `/` 列表，这也算这次 focus 的变化。返回的采样交给 [`Self::focus_finish`]；没选择加入生命周期时为 `None`。
    pub fn focus_begin(&self, focused: bool) -> Option<Pending> {
        self.lifecycle_begin(Call::Focus(focused))
    }

    /// `msime_client_focus` 的后一半，在宿主的失焦或聚焦步骤之后：runtime 聚焦或失焦，报错时生命周期照样收尾，再收尾 transition（组字空闲时应用待应用的偏好），最后推导其余生命周期事件。focus 的回复不带 `feedback`。
    pub fn focus_finish<H>(
        &mut self,
        pending: Option<Pending>,
        focused: bool,
        host: &mut H,
    ) -> Result<Transition, String>
    where
        H: SessionHost + FeedbackConsumer,
    {
        let result = self.runtime.focus(focused).map_err(|e| e.to_string());
        // 失焦先取消组字再刷新，刷新失败时组字已经没了：照样发 end、hidden 和 focus_out。
        let result = self.lifecycle_on_error(pending, result, host)?;
        let facts = self.runtime.facts();
        let mut result = self.complete_transition(host, result);
        // 失焦上屏不可改写、也不出声；focus_in/focus_out 排在组字结束之后，所以 focus_in 也在宿主的重读之后。
        self.lifecycle_after(pending, facts, &mut result, host);
        Ok(result)
    }
}
