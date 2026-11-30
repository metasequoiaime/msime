//! 会话的在线查询，由 P1C-23 从 host-api 搬入：AI 配置缓存，以及云、AI 和英文在线回包是否还对得上会话此刻的查询和最新请求的偏好。
//!
//! P1C-26 起这里还有 G3 接缝的会话一半：云、AI、翻译、释义和语音的待发查询（[`InputSession::pending_online_query`]、[`InputSession::pending_translation`]、[`InputSession::voice_start`]），回包的应用（连同时效判断和旁路调用的生命周期收尾），以及清除。待发查询不带地址和密钥：云请求描述符、翻译服务的选择和凭据由宿主补上；宿主只保留缓冲区和 UTF-8 校验。

use crate::lifecycle::{Call, FeedbackConsumer};
use crate::prefs::types::{AiAssistantPreferences, TranslationTargetLanguage};
use crate::session::options::host_ai_candidate_limit;
use crate::session::state::{translation_scope_highlighted, InputSession};
use crate::{
    AiAssistantProviderConfig, CommandTranslation, OnlineCandidate, OnlineQuery,
    TranslationCandidate, View,
};

/// 一次回包应用的结果，宿主写成 `{"applied", "view"}`。
pub struct OnlineApplied {
    pub applied: bool,
    pub view: View,
}

/// 宿主仅交给本会话的内存凭据；绑定接收时的 endpoint，不序列化或写回偏好。
#[derive(PartialEq, Eq)]
pub struct SessionAiCredential {
    pub endpoint: String,
    pub token: String,
}

/// 云和 AI 的待发查询：runtime 此刻的在线查询，加上最新请求的偏好里云候选开没开和每次查询用的 AI 配置。不带云请求描述符：宿主按来源配置组好 `cloud_request`，再据此调整 `cloud_eligible` 和 `cloud_candidates`。
pub struct PendingOnlineQuery<'a> {
    pub query: OnlineQuery,
    pub cloud_candidates: bool,
    pub ai_assistant: Option<&'a AiAssistantProviderConfig>,
}

/// 翻译和释义的待发查询。不带翻译服务和凭据：服务的选择、凭据和查询文档由宿主组。
pub enum PendingTranslation {
    /// `/fy`：把用户在翻译指令后打的英文交给所选服务译成中文。
    Command(CommandTranslation),
    /// 当前页的候选词翻译和离线释义。
    Page(PageTranslation),
}

/// 当前页要翻译或查释义的候选，按最新请求的偏好取。
pub struct PageTranslation {
    pub generation: u64,
    /// 翻译目标语言，第二语言（和第一语言不同时）排在后面。
    pub target_languages: Vec<TranslationTargetLanguage>,
    /// 「显示英文释义」开着，且目标语言里有英文。
    pub english_gloss: bool,
    pub rows: TranslationRows,
}

/// 按候选词翻译的范围分好的候选。
pub enum TranslationRows {
    /// 范围是「全部」：整页一份查询，`translate` 是候选词翻译开没开。
    All {
        candidates: Vec<TranslationCandidate>,
        translate: bool,
    },
    /// 「仅当前高亮」：候选词翻译只问 `highlighted`（高亮不在这一页时为 `None`）；`gloss` 是整页，组成不带服务的 `gloss_query`（GLOSS）。
    Highlighted {
        highlighted: Option<TranslationCandidate>,
        gloss: Vec<TranslationCandidate>,
    },
}

impl InputSession {
    pub fn ai_credential(&self) -> Option<&SessionAiCredential> {
        self.ai_credential.as_ref()
    }

    /// 凭据变化使旧 AI 候选和查询失效；重复安装相同凭据不改变组字。
    pub fn set_ai_credential(
        &mut self,
        token: Option<String>,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<(), String> {
        let next = token.map(|token| {
            let preferences = self
                .requested
                .as_ref()
                .map_or(&self.applied, |snapshot| &snapshot.preferences);
            SessionAiCredential {
                endpoint: preferences.ai_assistant.endpoint.clone(),
                token,
            }
        });
        let pending = self.lifecycle_begin(Call::SideChannel);
        if next != self.ai_credential && !self.runtime.is_idle() {
            let cleared = self
                .runtime
                .clear_online_candidates(1)
                .map_err(|error| error.to_string());
            self.lifecycle_on_error(pending, cleared, feedback)?;
        }
        self.ai_credential = next;
        self.lifecycle_settle(pending, feedback);
        Ok(())
    }

    /// 每次在线查询用的 AI 配置，偏好改了才换（[`Self::set_ai_provider_cache`]）。
    pub fn ai_provider_config(&self) -> Option<&AiAssistantProviderConfig> {
        self.ai_provider_cache.as_ref()
    }

    pub fn ai_query_is_current(&self, query: &OnlineQuery) -> bool {
        self.english_query_allowed(query)
            && self
                .ai_provider_config()
                .is_some_and(|config| query.ai_assistant.as_ref() == Some(config))
    }

    pub fn english_query_allowed(&self, query: &OnlineQuery) -> bool {
        if query.mode != msime_engine::OnlineInputMode::English {
            return true;
        }
        let enabled = self
            .requested
            .as_ref()
            .map_or(self.applied.english_online_candidates, |snapshot| {
                snapshot.preferences.english_online_candidates
            });
        enabled
            && self.runtime.online_query().is_ok_and(|live| {
                live.is_some_and(|live| {
                    live.mode == query.mode
                        && live.scheme == query.scheme
                        && live.session_id == query.session_id
                        && live.generation == query.generation
                        && live.identity == query.identity
                        && live.query_text == query.query_text
                        && live.cache_key == query.cache_key
                        && live.pinyin_segments == query.pinyin_segments
                        && live.ai_context == query.ai_context
                        && live.cloud_eligible == query.cloud_eligible
                        && live.ai_eligible == query.ai_eligible
                })
            })
    }

    /// 按偏好的 AI 设置换掉缓存的 AI 配置；AI 关着时没有配置。
    pub fn set_ai_provider_cache(&mut self, ai: &AiAssistantPreferences) {
        self.ai_provider_cache = ai.enabled.then(|| AiAssistantProviderConfig {
            enabled: true,
            provider: ai.provider.clone(),
            model: ai.model.clone(),
            endpoint: ai.endpoint.clone(),
            candidate_limit: host_ai_candidate_limit(ai.candidate_limit),
            thinking: ai.thinking.clone(),
            prompt_id: ai.prompt_id.clone(),
            prompt_custom_1: ai.prompt_custom_1.clone(),
            prompt_custom_2: ai.prompt_custom_2.clone(),
            prompt_custom_3: ai.prompt_custom_3.clone(),
        });
    }

    /// 以最新请求的开关与来源配置判断回包；组字结束才应用的旧偏好不能让已关闭或已切换的服务继续回答。
    pub fn cloud_query_is_current(&self, query: &OnlineQuery) -> bool {
        let preferences = self
            .requested
            .as_ref()
            .map_or(&self.applied, |snapshot| &snapshot.preferences);
        self.english_query_allowed(query)
            && self.cloud_candidates_enabled()
            && query.cloud_request.as_ref().map_or_else(
                || {
                    query.mode != msime_engine::OnlineInputMode::English
                        && preferences.cloud_candidate_provider == Default::default()
                },
                |request| request.provider_id == preferences.cloud_candidate_provider.identity(),
            )
    }

    pub fn cloud_candidates_enabled(&self) -> bool {
        self.requested
            .as_ref()
            .map_or(self.applied.cloud_candidates, |snapshot| {
                snapshot.preferences.cloud_candidates
            })
    }

    /// 云和 AI 的待发查询（G3 的 CLOUD|AI），见 [`PendingOnlineQuery`]；没有在线查询时为 `None`。
    pub fn pending_online_query(&self) -> Result<Option<PendingOnlineQuery<'_>>, String> {
        let Some(query) = self.runtime.online_query().map_err(|e| e.to_string())? else {
            return Ok(None);
        };
        Ok(Some(PendingOnlineQuery {
            query,
            cloud_candidates: self.cloud_candidates_enabled(),
            ai_assistant: self.ai_provider_config(),
        }))
    }

    /// 翻译和释义的待发查询（G3 的 TRANSLATION|GLOSS），见 [`PendingTranslation`]；什么都不用查时为 `None`。离线英文释义随同一份查询，所以在线翻译关着时也照样要查：它是随包词典的查询，不出本机。
    pub fn pending_translation(&self) -> Option<PendingTranslation> {
        // Provider settings can change while Engine preferences wait for composition to finish. Query with the newest validated settings.
        let preferences = self
            .requested
            .as_ref()
            .map_or(&self.applied, |snapshot| &snapshot.preferences);
        let mut target_languages = vec![preferences.translation_target_language];
        if let Some(secondary) = preferences.translation_secondary_language {
            if !target_languages.contains(&secondary) {
                target_languages.push(secondary);
            }
        }
        let english_gloss = preferences.candidate_english_gloss
            && target_languages
                .iter()
                .any(|language| matches!(language, TranslationTargetLanguage::En));
        // `/fy` asks the selected service whatever the gloss switches say: it is the user's explicit request.
        if let Some(command) = self.runtime.command_translation() {
            return Some(PendingTranslation::Command(command));
        }
        // 离线词典随包或在下载的离线释义包里时才查；不受候选词翻译开关影响时，要查的语言只看离线释义开关。
        let offline_languages_requested =
            preferences.candidate_translations || preferences.candidate_english_gloss;
        if !offline_languages_requested && !english_gloss {
            return None;
        }
        let candidates_view = self.runtime.translation_candidates()?;
        // 只有显示释义的方案才请求释义：Windows 不为日文候选请求释义，而韩文的汉字候选和中文一样带释义：훈음 由宿主自己画出，与这里的回答无关，翻译或释义画在它下面一行。按引擎当前的本地模式判断，临时日文组字同样不请求。网址模式也不请求：网址可能带着私密路径和参数，不能发给翻译服务。
        // 当前页有脚本插件的行（来源 14）时整页都不请求：插件的文字不能交给释义服务、用户的翻译服务，也不查离线释义，免得它经释义写回学到的词库。回答和页面按下标对齐，所以不逐行剔除；这时页上只有插件行，至多还有一行原样的兜底行，整页不请求没有损失。
        // 这两条判断归 `Runtime::page_requests_translations`，「仅当前高亮」给高亮行留译文那一行也用它。
        if !self.runtime.page_requests_translations() {
            return None;
        }
        let rows = if translation_scope_highlighted(preferences) {
            let highlighted = candidates_view
                .highlighted
                .and_then(|position| candidates_view.candidates.get(position))
                .cloned();
            TranslationRows::Highlighted {
                highlighted,
                gloss: candidates_view.candidates,
            }
        } else {
            TranslationRows::All {
                candidates: candidates_view.candidates,
                translate: preferences.candidate_translations,
            }
        };
        Some(PendingTranslation::Page(PageTranslation {
            generation: candidates_view.generation,
            target_languages,
            english_gloss,
            rows,
        }))
    }

    /// 一个来源（0 = 云，1 = AI）的回包是否还对得上此刻的查询和最新请求的偏好。
    fn online_answer_is_current(&self, query: &OnlineQuery, source: u8) -> bool {
        match source {
            0 => self.cloud_query_is_current(query),
            1 => self.ai_query_is_current(query),
            _ => true,
        }
    }

    /// 把宿主为先前复制出去的在线查询取回的一条候选并进会话；回包已经过时就不改候选，只回答当前视图。
    pub fn apply_online_candidate(
        &mut self,
        query: OnlineQuery,
        candidate: &str,
        source: u8,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<OnlineApplied, String> {
        if !self.online_answer_is_current(&query, source) {
            return Ok(self.online_unchanged());
        }
        let pending = self.lifecycle_begin(Call::SideChannel);
        let applied = self
            .runtime
            .apply_online_candidate_owned(query, candidate, source)
            .map_err(|e| e.to_string());
        let applied = self.lifecycle_on_error(pending, applied, feedback)?;
        let view = self.runtime.view();
        self.lifecycle_view(pending, &view, feedback);
        Ok(OnlineApplied { applied, view })
    }

    /// 把宿主取回的云响应并进会话。`candidate` 是宿主用 [`crate::codec::cloud_query::cloud_candidate_from_response`] 按 `query` 解析出的那一条：解析在进会话之前做，响应缓存不论会话在不在都照样记下。没有结果或回包已经过时都不改候选。
    pub fn apply_cloud_response(
        &mut self,
        query: &OnlineQuery,
        candidate: Option<OnlineCandidate>,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<OnlineApplied, String> {
        let pending = self.lifecycle_begin(Call::SideChannel);
        let applied = if self.cloud_query_is_current(query) {
            if let Some(OnlineCandidate {
                query,
                text,
                source,
            }) = candidate
            {
                let applied = self
                    .runtime
                    .apply_online_candidate_owned(query, &text, source)
                    .map_err(|e| e.to_string());
                self.lifecycle_on_error(pending, applied, feedback)?
            } else {
                false
            }
        } else {
            false
        };
        let view = self.runtime.view();
        self.lifecycle_view(pending, &view, feedback);
        Ok(OnlineApplied { applied, view })
    }

    /// 把一个来源的一串有序候选并进会话；回包已经过时就不改候选。
    pub fn apply_online_candidates(
        &mut self,
        query: OnlineQuery,
        candidates: &[String],
        source: u8,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<OnlineApplied, String> {
        if !self.online_answer_is_current(&query, source) {
            return Ok(self.online_unchanged());
        }
        let pending = self.lifecycle_begin(Call::SideChannel);
        let applied = self
            .runtime
            .apply_online_candidates_owned(query, candidates, source)
            .map_err(|e| e.to_string());
        let applied = self.lifecycle_on_error(pending, applied, feedback)?;
        let view = self.runtime.view();
        self.lifecycle_view(pending, &view, feedback);
        Ok(OnlineApplied { applied, view })
    }

    /// AI 回答为空或失败时宿主的收尾。共享内核不再放占位行（#6888），所以一律不改候选、不换代，只回答当前视图。
    pub fn resolve_online_candidates(&self) -> OnlineApplied {
        self.online_unchanged()
    }

    fn online_unchanged(&self) -> OnlineApplied {
        OnlineApplied {
            applied: false,
            view: self.runtime.view(),
        }
    }

    /// 把同一代次的候选词翻译和释义并进会话（`(text, translation, gloss)`），空的一批清掉全部释义。
    pub fn apply_translations(
        &mut self,
        generation: u64,
        answers: impl IntoIterator<Item = (String, String, bool)>,
        feedback: &mut dyn FeedbackConsumer,
    ) -> OnlineApplied {
        let pending = self.lifecycle_begin(Call::SideChannel);
        let applied = self.runtime.apply_translation_answers(generation, answers);
        let view = self.runtime.view();
        self.lifecycle_view(pending, &view, feedback);
        OnlineApplied { applied, view }
    }

    /// 移除一个来源（0 = 云，1 = AI）缓存的和显示着的候选，返回之后的视图。
    pub fn clear_online_candidates(
        &mut self,
        source: u8,
        feedback: &mut dyn FeedbackConsumer,
    ) -> Result<View, String> {
        let pending = self.lifecycle_begin(Call::SideChannel);
        let cleared = self
            .runtime
            .clear_online_candidates(source)
            .map_err(|e| e.to_string());
        self.lifecycle_on_error(pending, cleared, feedback)?;
        let view = self.runtime.view();
        self.lifecycle_view(pending, &view, feedback);
        Ok(view)
    }

    /// 语音的待发查询（G3 的 VOICE）：开始新一代语音识别，返回它的代次；代次用尽时为 `None`。
    pub fn voice_start(&mut self) -> Option<u64> {
        let generation = self.voice.start();
        (generation != 0).then_some(generation)
    }

    /// 取消进行中的语音识别，之后到的识别结果不再应用。
    pub fn voice_cancel(&mut self) {
        self.voice.cancel();
    }

    /// 只为当前这一代语音识别应用异步回来的文字；代次过时时为 `None`。
    pub fn voice_apply(&mut self, generation: u64, text: &str) -> Option<String> {
        self.voice.apply(generation, text)
    }
}
