//! 会话状态，由 P1C-23 从 host-api 的 `HostSession` 搬入：一个输入会话的每键状态 [`InputSession`]，以及只读打字子集的偏好应用（`apply_pending` 的 Engine 一半、`update` 的 runtime 一半）、上屏收尾（[`InputSession::complete_transition`]）、标点改道和 View 的序列化。
//!
//! 读写宿主状态的步骤（插件表、资源包路径、本地翻译、键音、完整偏好）在今天的时点经 [`SessionHost`] 交回宿主，见 [`super::host`]。

use crate::lifecycle::SessionLifecycle;
use crate::prefs::edition::EditionTyping;
use crate::prefs::types::{CandidateTranslationScope, PunctuationLock};
use crate::prefs::typing::TypingPreferences;
use crate::punctuation::{route as punctuation_route, PunctuationContext, PunctuationRoute};
use crate::rerank::session::SessionRerank;
use crate::session::commit_text;
use crate::session::host::{rerank_locations, SessionHost};
use crate::session::options::{
    self as session_options, engine_chinese_punctuation, host_page_size, host_vertical_candidates,
    punctuation_lock_code, OptionInputs,
};
use crate::voice::VoiceSessionState;
use crate::{Action, AiAssistantProviderConfig, KeyGrid, Runtime, Transition};
use msime_engine::host::{EngineOptions, Session};
use msime_engine::SchemeType;
use serde_json::Value;

/// 宿主请求的偏好的打字子集，带着这份偏好的修订号。
#[derive(Clone, Debug, PartialEq)]
pub struct RequestedTyping {
    pub revision: u64,
    pub preferences: TypingPreferences,
}

/// 一个输入会话的每键状态：runtime 与它的 Engine、Engine 选项、已应用和请求的打字偏好，以及宿主经各个 setter 设下的临时覆盖。
///
/// 字段是公开的：host-api 的 `HostSession` 在删掉它的每键一半之前经 `Deref` 直接读写这些字段（`ffi/*.rs`、`candidate_preview.rs` 和测试）；那一半删掉后（P1C-24 起）它们只由本 crate 读写。
pub struct InputSession {
    pub runtime: Runtime,
    pub options: EngineOptions,
    /// HostOptions 记录的版本：偏好里的方案只在本版本提供的方案里取，回退到本版本的默认方案。
    pub edition: &'static EditionTyping,
    /// 已应用的偏好的打字子集。宿主的完整偏好经 [`SessionHost::preferences_applied`] 跟着它换。
    pub applied: TypingPreferences,
    /// 最新请求的偏好的打字子集。宿主的完整快照经 [`SessionHost::requested_replaced`] 跟着它换。
    pub requested: Option<RequestedTyping>,
    /// `requested` 的宿主状态（各个 setter、AI 配置缓存、音效设置）都已按它设好。上一次 `update` 在设到一半时出错，就还是 `false`，同一份快照再来时要完整重做，不能走「没变」的捷径。
    pub requested_settled: bool,
    /// Whether the requested preferences still need an Engine replacement. This decision is made when the document arrives so every keystroke does not compare the full preference tree.
    pub preferences_pending: bool,
    pub punctuation_override: Option<bool>,
    pub paired_punctuation_override: Option<bool>,
    pub punctuation_lock_override: Option<u8>,
    pub english_mode: bool,
    /// 宿主经 `msime_client_set_caps_lock` 报告的大写锁定状态。不报告的宿主一直是 `false`，`caps_lock_ascii_punctuation` 对它不起作用。
    pub caps_lock: bool,
    pub page_size_override: Option<u8>,
    /// 宿主经 `msime_client_set_key_grid` 或 `msime_client_set_nine_key_mode` 设下的组码网格，`Some(None)` 是宿主关掉了网格。只对设下它时的方案和布局有效，见 [`Self::apply_pending`]。
    pub key_grid_override: Option<Option<KeyGrid>>,
    /// 宿主经 `msime_client_set_private_session` 标出的隐私会话（Android 的隐私模式和不允许学习的输入框，鸿蒙和 iOS 的隐私模式）：不记选词位置和上屏效率，重建的 Engine 不给上屏后联想。与用户自己关掉的「学习」无关。
    pub statistics_private: bool,
    /// 文档带 `read_only_state`（宿主对共享状态目录没有写权限）：不学习、回车也不学英文词，偏好变了重建 Engine 时也不打开它们；置顶、删除、固定排位和取消固定都拒绝。
    pub read_only_state: bool,
    /// HostOptions 里宿主声明的「快捷短语混进普通候选」能力（macOS、Linux 请求）：偏好重建 `options` 时和 `mixed_input.quick_phrase` 相与；记在会话上是因为 `options` 里那个字段已经和能力与偏好相与过，认不出宿主原来要不要这项能力。
    pub quick_phrase_candidates_requested: bool,
    /// 原始宿主能力；偏好重建时不能从已经回退的有效布局推断它。
    pub korean_romaja_requested: bool,
    /// 会话打开后有资源包新装好（或被移除），`options` 里的词典路径已经更新，Engine 还要在输入空闲时重建。
    pub resources_pending: bool,
    /// Cached copy used by every online query until preferences change.
    pub ai_provider_cache: Option<AiAssistantProviderConfig>,
    pub(super) ai_credential: Option<super::online::SessionAiCredential>,
    pub voice: VoiceSessionState,
    /// 逐键重排和落定重排的会话状态：模型从哪里挂、挂上没有、是否在后台加载，见 [`SessionRerank`]。
    pub rerank: SessionRerank,
    /// 生命周期核心的状态，只由 `msime_client_set_lifecycle` 设上。为 `None` 时（移动端宿主从不调用它）不推导任何事件，transition JSON 逐字节不变。接线见 `crate::lifecycle` 里的 `impl InputSession`。
    pub lifecycle: Option<Box<SessionLifecycle>>,
}

/// 候选词翻译开着且范围是「仅当前高亮」：翻译查询只为高亮的候选请求候选词翻译，运行时只把它画在高亮行。
pub fn translation_scope_highlighted(preferences: &TypingPreferences) -> bool {
    preferences.candidate_translations
        && preferences.candidate_translation_scope == CandidateTranslationScope::Highlighted
}

/// `translation_query` 使用的偏好字段；这些变化都要撤销旧代次的释义回包。本地翻译和三家翻译服务的设置在打字子集里是不透明的值，按值比较。
pub fn translation_query_preferences_changed(
    previous: &TypingPreferences,
    next: &TypingPreferences,
) -> bool {
    previous.candidate_translations != next.candidate_translations
        || previous.candidate_translation_scope != next.candidate_translation_scope
        || previous.candidate_english_gloss != next.candidate_english_gloss
        || previous.candidate_pronunciation != next.candidate_pronunciation
        || previous.translation_target_language != next.translation_target_language
        || previous.translation_secondary_language != next.translation_secondary_language
        || previous.local_translation != next.local_translation
        || previous.translation_account != next.translation_account
        || previous.custom_translation != next.custom_translation
        || previous.tencent_tmt != next.tencent_tmt
        || previous.niutrans != next.niutrans
}

impl InputSession {
    /// 判断一个标点键去向所用的上下文。`msime_client_punctuation_with_context` 和大写锁定改道（[`Self::caps_lock_punctuation`]）用的是同一份。
    pub fn punctuation_context(
        &self,
        character: u8,
        preceding: Option<char>,
    ) -> PunctuationContext {
        let lock = match self.punctuation_lock_override {
            Some(1) => PunctuationLock::Chinese,
            Some(2) => PunctuationLock::English,
            Some(_) => PunctuationLock::Follow,
            None => self.applied.punctuation_lock,
        };
        PunctuationContext {
            character,
            preceding,
            host_context_available: self
                .runtime
                .punctuation_host_context_available(self.english_mode),
            has_composition: !self.runtime.is_idle(),
            chinese_punctuation: self
                .punctuation_override
                .unwrap_or(self.applied.chinese_punctuation),
            smart_punctuation: self.applied.smart_punctuation,
            direct_digit: self.applied.smart_punctuation_direct_digit,
            direct_letter: self.applied.smart_punctuation_direct_letter,
            lock,
            caps_lock_ascii: self.caps_lock && self.applied.caps_lock_ascii_punctuation,
        }
    }

    /// 大写锁定时，把经字符或标点入口送来的标点键改走字面 ASCII 路线（#6370）。宿主大多把标点键当普通字符交给 `msime_client_character`，这条路线上没有标点判断，所以在分发前统一改道，每个报告了大写锁定的宿主都不用再写一份。只看大写锁定这一条：智能标点要读前文，不在这里判断。不改道时原样返回。
    pub fn caps_lock_punctuation(&self, action: Action) -> Action {
        if !(self.caps_lock && self.applied.caps_lock_ascii_punctuation) {
            return action;
        }
        let ascii = match action {
            Action::Character { value, .. } | Action::Punctuation(value)
                if value.is_ascii_punctuation() =>
            {
                value
            }
            _ => return action,
        };
        let mut context = self.punctuation_context(ascii, None);
        context.smart_punctuation = false;
        match punctuation_route(context) {
            PunctuationRoute::Ascii => Action::PunctuationAscii(ascii),
            PunctuationRoute::Engine => action,
        }
    }

    /// `engine_chinese_punctuation` for the live overrides over the applied preferences.
    pub fn live_engine_chinese_punctuation(&self) -> bool {
        engine_chinese_punctuation(
            self.punctuation_override
                .unwrap_or(self.applied.chinese_punctuation),
            self.punctuation_lock_override
                .unwrap_or_else(|| punctuation_lock_code(self.applied.punctuation_lock)),
        )
    }

    /// The runtime view as JSON, the bytes `msime_client_view` returns. serde_json's `Value` keeps object keys sorted, so the same view always serializes to the same bytes.
    pub fn view_value(&self) -> Result<Value, String> {
        serde_json::to_value(self.runtime.view()).map_err(|error| error.to_string())
    }

    /// Rebuild the Engine for the requested preferences once the composition is idle. The `Ok` value is why the preferred scheme was not the one applied, when it was not.
    pub fn apply_pending(&mut self, host: &mut impl SessionHost) -> Result<Option<String>, String> {
        if self.runtime.is_idle() {
            if let Some(size) = self.page_size_override {
                // 这里只改分页本身，引擎的首屏门槛由 `Runtime::set_page_size` 一并下发（它读的是同一份 `page_size`），所以 override 的变化不必触发重建。fcitx5 的「9 个候选」和 IBus 的每页候选数菜单都会写它，见 host-api 的 `ffi/input.rs`。
                self.runtime
                    .set_page_size(host_page_size(size))
                    .map_err(|e| e.to_string())?;
            }
            // 后台挂好的逐键重排器和加载完的落定重排模型只在输入空闲时换上，见 `SessionRerank::apply_when_idle`。
            if self.rerank.apply_when_idle(&mut self.runtime) {
                host.report_settled_model(self);
            }
        }
        // 上屏后联想也算空闲，但重建 Engine 会清掉它：等联想结束（下一个按键或选中之外的任何操作）再重建。
        if !(self.preferences_pending || self.resources_pending)
            || !self.runtime.is_idle()
            || self.runtime.shows_prediction()
        {
            return Ok(None);
        }
        // 只因资源包变化而重建时，没有新请求的偏好，按已应用的那份重建。
        let preferences = self
            .requested
            .as_ref()
            .map(|snapshot| &snapshot.preferences)
            .unwrap_or(&self.applied)
            .clone();
        let dictionaries = host.dictionaries(&self.options);
        let collocation_model = host.collocation_model(&preferences.sentence_association);
        let (options, fallback, ()) = session_options::rebuild_options(
            self.options.clone(),
            &OptionInputs {
                preferences: &preferences,
                edition: self.edition,
                dictionaries: &dictionaries,
                collocation_model,
                quick_phrase_candidates: self.quick_phrase_candidates_requested,
                korean_romaja: self.korean_romaja_requested,
            },
            self.page_size_override,
            self.read_only_state,
            // 插件表的戳要看当前方案的辅助码是否打开、选了哪个辅助码表包，所以在换算定下辅助码设置之后、整句联想之前打。
            |options| host.stamp_plugin_tables(options),
        );
        // 交给 runtime 的每页候选数，与换算写进 `first_page_rows` 的同源。
        let page_size = host_page_size(
            self.page_size_override
                .unwrap_or(preferences.candidate_page_size),
        );
        // 先构建并校验，失败时原会话仍然可用。
        let mut engine = Session::new(&options).map_err(|e| e.to_string())?;
        engine.set_prediction_allowed(!self.statistics_private);
        // 云候选席位不是 EngineOptions；新引擎默认关闭，每次重建都要恢复当前偏好。
        engine.set_cloud_candidates_enabled(preferences.cloud_candidates);
        engine.set_english_online_candidates_enabled(preferences.english_online_candidates);
        if self.punctuation_override.is_some() || self.punctuation_lock_override.is_some() {
            engine
                .set_chinese_punctuation_enabled(engine_chinese_punctuation(
                    self.punctuation_override
                        .unwrap_or(preferences.chinese_punctuation),
                    self.punctuation_lock_override
                        .unwrap_or(options.punctuation_lock),
                ))
                .map_err(|e| e.to_string())?;
        }
        if let Some(enabled) = self.paired_punctuation_override {
            engine
                .set_paired_punctuation_enabled(enabled)
                .map_err(|e| e.to_string())?;
        }
        if let Some(lock) = self.punctuation_lock_override {
            engine
                .set_punctuation_lock(lock)
                .map_err(|e| e.to_string())?;
        }
        // 双拼换表也算换布局：宿主设下的组码网格带着旧表，不能继续沿用。
        let layout_changed = preferences.touch_keyboard_layout
            != self.applied.touch_keyboard_layout
            || preferences.touch_shuangpin_layout != self.applied.touch_shuangpin_layout
            || preferences.touch_wubi_layout != self.applied.touch_wubi_layout
            || preferences.shuangpin_profile != self.applied.shuangpin_profile
            || preferences.shuangpin_custom_profile != self.applied.shuangpin_custom_profile
            || preferences.nine_key_shuangpin_profile != self.applied.nine_key_shuangpin_profile
            || preferences.nine_key_shuangpin_custom_profile
                != self.applied.nine_key_shuangpin_custom_profile;
        let scheme = SchemeType::from_u8(options.scheme);
        // 全拼、注音支持九键，双拼还支持派生的 14 键，五笔支持 14 键；具体组合由 `Runtime::set_key_grid` 校验。
        let grid_scheme = scheme.is_some_and(|value| {
            value.nine_key() || matches!(value, SchemeType::Shuangpin | SchemeType::Wubi)
        });
        // 宿主的网格覆盖只对它设下时的那个方案有效：全拼九宫格的开关带进注音，会让没选「注音 9 键」的注音也离开大千键位。
        let scheme_changed = options.scheme != self.options.scheme;
        let next_key_grid_override = if grid_scheme && !layout_changed && !scheme_changed {
            self.key_grid_override
        } else {
            None
        };
        let key_grid = if grid_scheme {
            next_key_grid_override
                .unwrap_or_else(|| session_options::layout_key_grid(scheme, &preferences))
        } else {
            None
        };
        if key_grid.is_some() {
            engine.set_key_grid(key_grid).map_err(|e| e.to_string())?;
        }
        // 正在用九键双拼而自定义表不能用时报告一次原因，与 26 键自定义双拼按小鹤运行时相同。
        let fallback = fallback.or_else(|| {
            matches!(key_grid, Some(KeyGrid::NineKeyShuangpin(_)))
                .then(|| session_options::nine_key_shuangpin_grid(&preferences).1)
                .flatten()
        });
        engine
            .set_dedicated_english(self.english_mode)
            .map_err(|e| e.to_string())?;
        // The places of `@` mode are not an engine option: every new engine starts with them off, so the switch is carried over on each rebuild.
        engine
            .set_mention_places(preferences.local_modes.mention_places)
            .map_err(|e| e.to_string())?;
        self.runtime
            .replace_engine_with_touch_layout(engine, page_size, preferences.touch_keyboard_layout)
            .map_err(|e| e.to_string())?;
        let desktop_turned_on = preferences.sentence_association.neural_desktop
            && !self.applied.sentence_association.neural_desktop;
        self.runtime
            .set_settled_rerank_enabled(preferences.sentence_association.neural_desktop);
        self.runtime
            .set_punctuation_marks(preferences.punctuation_marks());
        // The keyboard model follows its switch the same way, but is dropped rather than idled while off: it is the one that runs inside every keystroke.
        self.rerank.on_rebuild(
            &mut self.runtime,
            session_options::keyboard_reranker_enabled(
                &preferences.sentence_association,
                self.edition,
            ),
            rerank_locations(&options, &*host),
        );
        self.options = options;
        host.commit_plugin_tables();
        self.applied = preferences;
        host.preferences_applied();
        self.preferences_pending = false;
        self.resources_pending = false;
        self.key_grid_override = next_key_grid_override;
        // 会话建立时用的是运行时选项里嵌的偏好快照，开关可能要等宿主随后送来的偏好才打开（#10341 里报告者的 `runtime-options.json` 就写着关），所以打开的这一刻再报告一次模型接上没有。新模型还在后台加载时不报告，加载完换上时会报告。
        if desktop_turned_on && !self.rerank.settled_model_pending() {
            host.report_settled_model(self);
        }
        Ok(fallback)
    }

    /// 「中英文之间加空格」开关，跟着最新请求的偏好走：它只是上屏后处理，不是 Engine 状态，不必等组字结束后重建。
    pub fn chinese_english_spacing(&self) -> bool {
        self.requested
            .as_ref()
            .map_or(&self.applied, |snapshot| &snapshot.preferences)
            .chinese_english_spacing
    }

    /// 派发之后、交给宿主之前的收尾：组字空闲时应用待应用的偏好（原因写进 `diagnostic`），再整理上屏文字（[`commit_text`]）。
    pub fn complete_transition(
        &mut self,
        host: &mut impl SessionHost,
        mut result: Transition,
    ) -> Transition {
        let generation = self.runtime.generation();
        let note = match self.apply_pending(host) {
            Ok(fallback) => fallback,
            Err(error) => Some(format!("Preferences update deferred: {error}")),
        };
        if let Some(note) = note {
            let prior = result.diagnostic.take().unwrap_or_default();
            result.diagnostic = Some(format!("{prior} {note}").trim().to_owned());
        }
        // 替换只改变 view 的代次，不改变已完成的上屏。
        commit_text::drop_mismatched_cursor_suffix(&mut result);
        commit_text::widen(&mut result);
        if self.chinese_english_spacing() {
            commit_text::space(&mut result);
        }
        commit_text::drop_mismatched_cursor_suffix(&mut result);
        // Dispatch already built the view for this transition. Rebuild it only when applying a deferred page-size or preference change advanced the runtime generation; otherwise cloning the page again costs every key.
        if self.runtime.generation() != generation {
            result.view = self.runtime.view();
        }
        result
    }

    /// 宿主校验过的新偏好快照（`revision` 与打字子集 `preferences`）的 runtime 一半：清掉对不上新配置的在线行和释义，把即时生效的 runtime 状态设好，再在组字空闲时应用。`preferences_pending` 是宿主按完整偏好比较的结论（请求的与已应用的是否不同到要重建 Engine）：不属于打字子集的变化照样要重建。`Ok` 的值同 [`Self::apply_pending`]。
    pub fn update(
        &mut self,
        host: &mut impl SessionHost,
        revision: u64,
        preferences: TypingPreferences,
        preferences_pending: bool,
    ) -> Result<Option<String>, String> {
        let previous = self
            .requested
            .as_ref()
            .map_or(&self.applied, |previous| &previous.preferences);
        let ai_changed = previous.ai_assistant != preferences.ai_assistant;
        let cloud_disabled = previous.cloud_candidates && !preferences.cloud_candidates;
        let cloud_changed =
            previous.cloud_candidate_provider != preferences.cloud_candidate_provider;
        let translation_changed = translation_query_preferences_changed(previous, &preferences);
        if (cloud_disabled || cloud_changed) && !self.runtime.is_idle() {
            // 关闭云候选或切换来源配置时移除旧云行，使迟到回包失效。
            self.runtime
                .clear_online_candidates(0)
                .map_err(|e| e.to_string())?;
        }
        host.cancel_local_translation();
        if translation_changed && !self.runtime.is_idle() {
            // 释义配置与服务凭据变化时清掉旧释义，使旧代次的回包不能进入新配置。
            self.runtime
                .invalidate_translations()
                .map_err(|e| e.to_string())?;
        }
        if ai_changed && !self.runtime.is_idle() {
            // AI 配置或令牌变化时先清理旧候选并使旧查询失效，再发布新偏好。
            self.runtime
                .clear_online_candidates(1)
                .map_err(|e| e.to_string())?;
        }
        self.preferences_pending = preferences_pending;
        self.requested = Some(RequestedTyping {
            revision,
            preferences,
        });
        host.requested_replaced();
        self.requested_settled = false;
        let requested_preferences = self
            .requested
            .as_ref()
            .expect("requested snapshot exists")
            .preferences
            .clone();
        // 繁简只投影混合候选的中文段，不改组字，和宿主的即时输出开关同步。
        self.runtime.set_multilingual_output(
            requested_preferences.traditional_chinese_output,
            requested_preferences.traditional_chinese_variant,
        );
        self.set_ai_provider_cache(&requested_preferences.ai_assistant);
        self.runtime
            .set_english_online_candidates_enabled(requested_preferences.english_online_candidates)
            .map_err(|e| e.to_string())?;
        self.runtime
            .set_cloud_candidates_enabled(requested_preferences.cloud_candidates)
            .map_err(|e| e.to_string())?;
        // 候选词翻译的范围只改查询和画法，跟着最新请求的偏好走；换范围时的旧释义已经在上面随释义偏好的变化清掉。
        self.runtime
            .set_translation_scope_highlighted(translation_scope_highlighted(
                &requested_preferences,
            ));
        // 宿主状态，不是 Engine 状态：跟着最新请求的偏好走，不必等这次偏好重建 Engine，也不必等组字结束。
        self.runtime
            .set_backspace_reverts_selection(requested_preferences.backspace_reverts_selection);
        // Esc 保留已选词同样是宿主状态：改完下一次 Esc 就按新开关解释。
        self.runtime
            .set_escape_keeps_selected_word(requested_preferences.escape_keeps_selected_word);
        // 左右键的候选回退（`navigation.left_right`）同样是宿主状态：改完立刻生效，左右键不必等 Engine 重建。
        self.runtime
            .set_left_right_navigation(requested_preferences.navigation.left_right);
        self.runtime
            .set_vertical_candidates(host_vertical_candidates(
                requested_preferences.candidate_layout,
            ));
        self.runtime
            .set_wubi_auto_commit_unique(requested_preferences.wubi_auto_commit_unique);
        // 首页英文候选数同样是宿主状态：在线座位整理按它给英文组留位，改完下一次刷新就生效。
        self.runtime
            .set_english_first_page_count(requested_preferences.mixed_input.first_page_count);
        // 顶字同样是宿主状态：纯判定在 Engine 与 runtime 之间，改偏好不必等组字结束。
        self.runtime
            .set_wubi_fifth_code_top_commit(requested_preferences.wubi_fifth_code_top_commit);
        self.runtime
            .set_wubi_candidate_selection(requested_preferences.wubi_candidate_selection.clone());
        // 「二三候选」键也是宿主编排状态：跟着最新请求的偏好走，下一键生效。
        self.runtime
            .set_second_third_candidate(requested_preferences.second_third_candidate);
        host.update_key_sound();
        self.requested_settled = true;
        self.apply_pending(host)
    }

    /// 宿主收到与上一份逐字相同的快照：只做可能因别处改动而需要重做的事，`Ok` 的值同 [`Self::update`]。
    pub fn update_unchanged(
        &mut self,
        host: &mut impl SessionHost,
    ) -> Result<Option<String>, String> {
        let snapshot = self.requested.as_ref().expect("requested snapshot exists");
        // 宿主经 `msime_client_set_multilingual_output` 临时切过繁简时，再交一次偏好照旧把输出交还给偏好；Windows 宿主在每次更新偏好后也按偏好重置自己的繁简状态，两边要一致。
        let (traditional, variant) = (
            snapshot.preferences.traditional_chinese_output,
            snapshot.preferences.traditional_chinese_variant,
        );
        self.runtime.set_multilingual_output(traditional, variant);
        // 设置页可能重新导入或删掉了正在用的音效包、效果包：只给清单盖戳，戳变了才重读效果包，和完整更新里新建的设置结果相同。
        host.restamp_key_sound();
        // 组字结束后待应用的偏好、资源包和落定重排模型仍在这里换上。
        self.apply_pending(host)
    }
}
