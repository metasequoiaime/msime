//! 独立会话的 G3 托管入口：复用 InputSession 的在线规则和真实 feedback；只把配置转换成不含地址或凭据的查询身份。

use super::StandaloneSession;
use crate::codec::cloud_candidates::{self, CloudCandidatePreferences};
use crate::session::online::{OnlineApplied, PendingOnlineQuery, PendingTranslation};
use crate::{AiAssistantProviderConfig, OnlineCandidate, OnlineQuery, View};
use msime_engine::{OnlineInputMode, SchemeType};
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

/// G3 的待发查询。配置摘要仅用于同一配置的时效核对，不是 HTTP 描述符；对外云请求描述符和 provider codec 接口留到 P1D-02。
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct OnlineQueryDocument {
    #[serde(default, skip_serializing_if = "OnlineInputMode::is_pinyin")]
    pub mode: OnlineInputMode,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub ai_context: String,
    pub scheme: u8,
    pub generation: u64,
    pub identity: String,
    pub query_text: String,
    pub cache_key: String,
    pub pinyin_segments: Vec<String>,
    pub cloud_eligible: bool,
    pub ai_eligible: bool,
    pub cloud_candidates: bool,
    pub session_id: u64,
    pub cloud_config_id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ai_config_id: Option<String>,
}

fn config_id(config: Option<&AiAssistantProviderConfig>) -> Result<Option<String>, String> {
    config
        .map(|config| {
            serde_json::to_vec(config)
                .map(|bytes| hex::encode(Sha256::digest(bytes)))
                .map_err(|error| error.to_string())
        })
        .transpose()
}

impl StandaloneSession {
    pub fn set_ai_credential(&mut self, token: Option<String>) -> Result<(), String> {
        self.input.set_ai_credential(token, &mut self.host)
    }

    fn cloud_config(&self) -> &CloudCandidatePreferences {
        &self
            .input
            .requested
            .as_ref()
            .map_or(&self.input.applied, |snapshot| &snapshot.preferences)
            .cloud_candidate_provider
    }

    // 同旧宿主 online_query：只用既有 sans-IO helper，描述符始终留在库内；缺少英文支持时不回退到拼音 Google。
    fn cloud_descriptor(
        config: &CloudCandidatePreferences,
        query: &OnlineQuery,
    ) -> Option<cloud_candidates::CloudHttpRequest> {
        if !query.cloud_eligible || !query.cloud_candidates {
            return None;
        }
        if query.mode == OnlineInputMode::English {
            cloud_candidates::build_english_request(config, &query.query_text, &query.ai_context)
        } else {
            cloud_candidates::build_request(
                config,
                &query.query_text,
                query.scheme == SchemeType::JapaneseRomaji as u8,
            )
        }
    }

    pub fn pending_online_query(&self) -> Result<Option<PendingOnlineQuery<'_>>, String> {
        self.input.pending_online_query()
    }

    pub fn pending_translation(&self) -> Option<PendingTranslation> {
        self.input.pending_translation()
    }

    /// 不向调用方交出 AI endpoint、提示词配置或任何 cloud_request；同配置的摘要在回包时恢复内部查询。
    pub fn pending_online_document(&self) -> Result<Option<OnlineQueryDocument>, String> {
        self.pending_online_query()?
            .map(|pending| {
                let mut query = pending.query;
                query.cloud_candidates = pending.cloud_candidates;
                query.cloud_request = Self::cloud_descriptor(self.cloud_config(), &query);
                if query.mode == OnlineInputMode::English {
                    query.cloud_candidates = query.cloud_request.is_some();
                } else if query.cloud_eligible && query.cloud_candidates {
                    query.cloud_eligible = query.cloud_request.is_some();
                }
                Ok(OnlineQueryDocument {
                    mode: query.mode,
                    ai_context: query.ai_context,
                    scheme: query.scheme,
                    generation: query.generation,
                    identity: query.identity,
                    query_text: query.query_text,
                    cache_key: query.cache_key,
                    pinyin_segments: query.pinyin_segments,
                    cloud_eligible: query.cloud_eligible,
                    ai_eligible: query.ai_eligible,
                    cloud_candidates: query.cloud_candidates,
                    session_id: query.session_id,
                    cloud_config_id: self.cloud_config().identity(),
                    ai_config_id: config_id(pending.ai_assistant)?,
                })
            })
            .transpose()
    }

    /// 来源对应的配置摘要相同才恢复内部配置。cloud_response 提供旧配置时只校验其形状和摘要，不提前与当前配置比较：先由旧 descriptor 解析并缓存，再由 P26 决定是否还能应用；None 表示配置无效或与查询不符，错误不含原配置。
    pub fn restore_online_document(
        &self,
        query: OnlineQueryDocument,
        source: u8,
        provider_json: Option<&CloudCandidatePreferences>,
    ) -> Result<Option<OnlineQuery>, String> {
        let cloud_config = provider_json.unwrap_or_else(|| self.cloud_config());
        if source == 0
            && (!cloud_config.validate() || query.cloud_config_id != cloud_config.identity())
        {
            return Ok(None);
        }
        let ai_assistant = if source == 1 {
            let config = self.input.ai_provider_config();
            if query.ai_config_id != config_id(config)? {
                return Ok(None);
            }
            config.cloned()
        } else {
            None
        };
        let mut restored = OnlineQuery {
            mode: query.mode,
            ai_context: query.ai_context,
            scheme: query.scheme,
            generation: query.generation,
            identity: query.identity,
            query_text: query.query_text,
            cache_key: query.cache_key,
            pinyin_segments: query.pinyin_segments,
            cloud_eligible: query.cloud_eligible,
            ai_eligible: query.ai_eligible,
            cloud_candidates: query.cloud_candidates,
            session_id: query.session_id,
            cloud_request: None,
            ai_assistant,
            ai_cache_only: false,
        };
        if source == 0 {
            restored.cloud_request = Self::cloud_descriptor(cloud_config, &restored);
        }
        Ok(Some(restored))
    }

    pub fn apply_online_candidate(
        &mut self,
        query: OnlineQuery,
        candidate: &str,
        source: u8,
    ) -> Result<OnlineApplied, String> {
        self.input
            .apply_online_candidate(query, candidate, source, &mut self.host)
    }

    pub fn apply_cloud_response(
        &mut self,
        query: &OnlineQuery,
        candidate: Option<OnlineCandidate>,
    ) -> Result<OnlineApplied, String> {
        self.input
            .apply_cloud_response(query, candidate, &mut self.host)
    }

    pub fn apply_online_candidates(
        &mut self,
        query: OnlineQuery,
        candidates: &[String],
        source: u8,
    ) -> Result<OnlineApplied, String> {
        self.input
            .apply_online_candidates(query, candidates, source, &mut self.host)
    }

    pub fn resolve_online_candidates(&self) -> OnlineApplied {
        self.input.resolve_online_candidates()
    }

    pub fn apply_translations(
        &mut self,
        generation: u64,
        answers: impl IntoIterator<Item = (String, String, bool)>,
    ) -> OnlineApplied {
        self.input
            .apply_translations(generation, answers, &mut self.host)
    }

    pub fn clear_online_candidates(&mut self, source: u8) -> Result<View, String> {
        self.input.clear_online_candidates(source, &mut self.host)
    }

    pub fn voice_start(&mut self) -> Option<u64> {
        self.input.voice_start()
    }

    pub fn voice_cancel(&mut self) {
        self.input.voice_cancel();
    }

    pub fn voice_apply(&mut self, generation: u64, text: &str) -> Option<String> {
        self.input.voice_apply(generation, text)
    }
}
