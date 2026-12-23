//! Requests the host performs on the library's behalf: cloud, online, handwriting and emoji.
//!
//! Part of the C ABI; see the parent module for what these shims guarantee.

use crate::*;
use msime_client_core::is_bounded_text;

#[cfg(any(unix, test))]
fn online_candidate_response(candidates: Vec<(String, u8)>) -> Value {
    let mut rows = Vec::with_capacity(candidates.len());
    for (text, source) in candidates {
        rows.push(json!({"text": text, "source": source}));
    }
    json!({"candidates": rows})
}

#[no_mangle]
pub extern "C" fn msime_client_view(handle: u64) -> *mut c_char {
    response(|| with_session(handle, |session| serialized_runtime_view(session)))
}

#[no_mangle]
pub extern "C" fn msime_client_online_query(handle: u64) -> *mut c_char {
    response(|| {
        with_session(handle, |session| {
            let Some(query) = session.runtime.online_query().map_err(|e| e.to_string())? else {
                return Ok(Value::Null);
            };
            let mut query = query;
            let preferences = session
                .requested
                .as_ref()
                .map_or(&session.applied, |snapshot| &snapshot.preferences);
            let mut cloud_candidates = session.cloud_candidates_enabled();
            if query.cloud_eligible && cloud_candidates {
                query.cloud_request = if query.mode == msime_engine::OnlineInputMode::English {
                    msime_client_core::cloud::candidates::build_english_request(
                        &preferences.cloud_candidate_provider,
                        &query.query_text,
                        &query.ai_context,
                    )
                } else {
                    msime_client_core::cloud::candidates::build_request(
                        &preferences.cloud_candidate_provider,
                        &query.query_text,
                        query.scheme == msime_engine::SchemeType::JapaneseRomaji as u8,
                    )
                };
                if query.mode == msime_engine::OnlineInputMode::English {
                    // 英文查询的引擎身份保持不变；服务不支持英文时只关闭本次云请求，不能连带拒绝 AI 回答。
                    cloud_candidates = query.cloud_request.is_some();
                } else {
                    // 展开后超出边界时本次只用本地候选，不能让兼容分支改发默认 Google。
                    query.cloud_eligible = query.cloud_request.is_some();
                }
            }
            let mut value = serde_json::to_value(query).map_err(|e| e.to_string())?;
            value["cloud_candidates"] = Value::Bool(cloud_candidates);
            value["ai_assistant"] =
                serde_json::to_value(session.ai_provider_config()).map_err(|e| e.to_string())?;
            Ok(value)
        })
    })
}

/// Build a validated AI HTTP descriptor for a copied OnlineQuery.
/// Credentials stay inside the host session; only the returned descriptor is
/// consumed by the platform transport worker and the query must still match
/// the current AI preferences.
/// # Safety
/// `query` references `query_length` readable UTF-8 JSON bytes. No buffers are retained.
#[no_mangle]
pub unsafe extern "C" fn msime_client_ai_request_for_query(
    handle: u64,
    query: *const u8,
    query_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null() || query_length > msime_input_runtime::MAX_ONLINE_QUERY_BYTES {
            return Err("invalid AI query buffer".into());
        }
        let query = serde_json::from_slice::<OnlineQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid online query document")?;
        with_session(handle, |session| {
            if !query.ai_eligible || !session.ai_query_is_current(&query) {
                return Ok(Value::Null);
            }
            let preferences = session
                .requested
                .as_ref()
                .map(|snapshot| &snapshot.preferences)
                .unwrap_or(&session.applied);
            // The limit has to come from the same config the descriptor is
            // built from: chat_completion_http_request rejects a request whose
            // limit disagrees with its config, and the query document's copy
            // can lag the pending preferences this call is meant to follow.
            let mut config = preferences.ai_assistant.clone();
            config.candidate_limit = host_ai_candidate_limit(config.candidate_limit);
            if let Some(credential) = &session.ai_credential {
                if credential.endpoint == config.endpoint {
                    if let Some(origin) =
                        msime_client_providers::ai::endpoint::credential_origin(&config.endpoint)
                    {
                        config.tokens.insert(origin, credential.token.clone());
                    }
                }
            }
            let request = super::ai_candidates::suggestion_request(&query, config.candidate_limit);
            msime_client_providers::ai::chat_completion_http_request(&config, &request)
                .map(|value| value.unwrap_or(Value::Null))
                .map_err(|error| error.to_string())
        })
    })
}

/// 把偏好之外的 AI 凭据交给会话，只覆盖当前端点，不持久化也不回传。凭据变化时清理旧 AI 候选并拒绝旧查询；空凭据表示撤销。
/// # Safety
/// `token` 指向 `token_length` 个可读的 UTF-8 字节；仅长度为零时允许空指针，调用后不保留缓冲区。
#[no_mangle]
pub unsafe extern "C" fn msime_client_set_ai_credential(
    handle: u64,
    token: *const u8,
    token_length: usize,
) -> *mut c_char {
    response(|| {
        if (token.is_null() && token_length != 0) || token_length > 4096 {
            return Err("invalid AI credential buffer".into());
        }
        let token = if token_length == 0 {
            None
        } else {
            let text =
                std::str::from_utf8(unsafe { std::slice::from_raw_parts(token, token_length) })
                    .map_err(|_| "invalid AI credential")?;
            if !is_bounded_text(text, 4096) {
                return Err("invalid AI credential".into());
            }
            Some(text.to_owned())
        };
        with_session(handle, |session| {
            let next_credential = token.map(|token| {
                let preferences = session
                    .requested
                    .as_ref()
                    .map(|snapshot| &snapshot.preferences)
                    .unwrap_or(&session.applied);
                SessionAiCredential {
                    endpoint: preferences.ai_assistant.endpoint.clone(),
                    token,
                }
            });
            let pending = session.lifecycle_begin(lifecycle::Call::SideChannel);
            if next_credential != session.ai_credential && !session.runtime.is_idle() {
                // 凭据改变时，旧 AI 行与旧在线查询一起失效；同一凭据的重复同步不碰当前组字。
                let cleared = session
                    .runtime
                    .clear_online_candidates(1)
                    .map_err(|e| e.to_string());
                session.lifecycle_on_error(pending, cleared)?;
            }
            session.ai_credential = next_credential;
            session.lifecycle_settle(pending);
            Ok(Value::Bool(true))
        })
    })
}

/// The online translation service a query names, with the configuration of the services it may reach. `account_allowed` says whether the hosted account may be chosen at all: candidate glosses reach it only with candidate translation on, and the `/fy` request, which the account cannot answer, asks with it allowed so an explicit account choice is still recognised and never falls back to another service.
struct TranslationServices {
    provider: TranslationService,
    translation_account: bool,
    custom_translation: Option<Value>,
    tencent_tmt: Option<Value>,
    niutrans: Option<Value>,
    ai_assistant: Option<Value>,
}

fn selected_translation_services(
    preferences: &msime_client_core::preferences::Preferences,
    account_allowed: bool,
    session_ai_credential: Option<&SessionAiCredential>,
) -> Result<TranslationServices, &'static str> {
    if cfg!(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )) && preferences.local_translation.enabled
    {
        return Ok(TranslationServices {
            // 普通候选受候选翻译开关控制；显式 /fy 调用会传 true。
            // 关闭时仍返回独占的空服务，不能落到保留的云配置。
            provider: if account_allowed {
                TranslationService::Local
            } else {
                TranslationService::Off
            },
            translation_account: false,
            custom_translation: None,
            tencent_tmt: None,
            niutrans: None,
            ai_assistant: None,
        });
    }
    let custom_translation = &preferences.custom_translation;
    let tencent = &preferences.tencent_tmt;
    // The MSIME account gloss endpoint (api.msime.app) is used only when the user explicitly chose it and no service of their own takes precedence. Tencent counts only with usable secrets, because its default `enabled: true` is not a user choice.
    let translation_account = account_allowed
        && preferences.translation_account
        && !preferences.niutrans.enabled
        && !custom_translation.enabled
        && !(tencent.enabled
            && msime_client_core::translation::usable_credential(&tencent.secret_id)
            && msime_client_core::translation::usable_credential(&tencent.secret_key));
    // The selected service, derived from the enable flags alone so an incomplete NiuTrans or custom configuration stays selected instead of reading as Tencent. A host whose Tencent secret lives outside preferences (Linux keeps it in the provider's own file) relies on this to honour 关闭.
    let provider = if translation_account {
        TranslationService::Account
    } else if preferences.niutrans.enabled {
        TranslationService::NiuTrans
    } else if custom_translation.enabled {
        TranslationService::Custom
    } else if tencent.enabled {
        TranslationService::Tencent
    } else if preferences.translation_ai {
        // 显式选择：AI 配置不可用时也保持选中（`ai_assistant` 一栏留空），不回退成
        // 离线或其他服务，设置页才能照实提示「先去配 AI 辅助」；联想开关不参与判断，
        // 与 Windows 的「只想用翻译、不开 AI 联想」一致。
        TranslationService::Ai
    } else {
        TranslationService::Off
    };
    // Selecting custom translation must never silently fall back to TMT.
    let tencent_tmt = (!custom_translation.enabled
        && !preferences.niutrans.enabled
        && tencent.enabled
        && msime_client_core::translation::usable_credential(&tencent.secret_id)
        && msime_client_core::translation::usable_credential(&tencent.secret_key))
    .then(|| serde_json::to_value(tencent))
    .transpose()
    .map_err(|_| "invalid Tencent translation configuration")?;
    let custom_translation = (custom_translation.enabled
        && !preferences.niutrans.enabled
        && !custom_translation.endpoint.is_empty())
    .then(|| {
        json!({
            "enabled": true,
            "endpoint": &custom_translation.endpoint,
            "api_key": &custom_translation.api_key,
        })
    });
    let niutrans = (preferences.niutrans.enabled
        && msime_client_core::translation::usable_credential(&preferences.niutrans.app_id)
        && msime_client_core::translation::usable_credential(&preferences.niutrans.apikey))
    .then(|| serde_json::to_value(&preferences.niutrans))
    .transpose()
    .map_err(|_| "invalid NiuTrans translation configuration")?;
    let ai_assistant = (matches!(provider, TranslationService::Ai)
        && msime_client_core::preferences::AI_PROVIDERS
            .contains(&preferences.ai_assistant.provider.as_str())
        && !preferences.ai_assistant.model.is_empty()
        && msime_client_core::is_bounded_text(&preferences.ai_assistant.model, 256)
        && msime_client_providers::ai::endpoint::is_allowed(&preferences.ai_assistant.endpoint)
        && (msime_client_providers::ai::has_request_credential(&preferences.ai_assistant)
            || session_ai_credential.is_some_and(|credential| {
                credential.endpoint == preferences.ai_assistant.endpoint
                    && msime_client_core::translation::usable_credential(&credential.token)
            })))
    .then(|| {
        let mut config = preferences.ai_assistant.clone();
        // 查询里的 enabled 表示「允许用这份配置发 AI 请求」：翻译服务由自己的选择授权，
        // 与 AI 联想总开关无关；宿主和 `chat_translation_http_request` 都按它门禁。
        config.enabled = true;
        if let Some(credential) = session_ai_credential {
            if credential.endpoint == config.endpoint {
                if let Some(origin) =
                    msime_client_providers::ai::endpoint::credential_origin(&config.endpoint)
                {
                    config.tokens.insert(origin, credential.token.clone());
                }
            }
        }
        serde_json::to_value(config)
    })
    .transpose()
    .map_err(|_| "invalid AI translation configuration")?;
    Ok(TranslationServices {
        provider,
        translation_account,
        custom_translation,
        tencent_tmt,
        niutrans,
        ai_assistant,
    })
}

/// Return the visible candidate texts that may receive asynchronous translations.
/// The generation must be echoed to `msime_client_apply_translations`.
///
/// 候选词翻译的范围是「仅当前高亮」（`candidate_translation_scope = "highlighted"`）时，`candidates` 只有高亮的那一个候选，在线、系统、账号、AI 翻译和只为候选词翻译查的离线词典都只为它工作；高亮不在这一页时没有这一份。「显示英文释义」开关的离线释义不受范围限制：它要查的时候，查询另带一份 `gloss_query`，是一份完整的查询文档，覆盖这一页全部候选（含高亮那个），但不带任何翻译服务（`provider` 为 `none`、各服务配置为空），宿主用处理普通查询的同一条路径算它，把它的每条回答标上 `"gloss": true`，和主查询的回答一起（或分开，但不要单独交一个空数组：空数组表示清掉全部释义）交给 `msime_client_apply_translations`，代次相同。高亮不在这一页、只剩离线释义要查时，返回的就是那一份不带服务的文档本身。范围是「全部」时没有 `gloss_query`，只有所选服务是本地模型、且离线释义的语言与它的目标语言相同时例外：模型答得慢，词典释义先画，不带标记的模型译文盖过带标记的词典释义。
#[no_mangle]
pub extern "C" fn msime_client_translation_query(handle: u64) -> *mut c_char {
    response(|| {
        with_session(handle, |session| {
            // Provider settings can change while Engine preferences wait for
            // composition to finish. Query with the newest validated settings.
            let preferences = session
                .requested
                .as_ref()
                .map(|snapshot| &snapshot.preferences)
                .unwrap_or(&session.applied);
            // The offline English gloss rides this same query, so it has to be
            // reachable with online translation off: it is a packaged
            // dictionary lookup and never leaves the machine.
            let mut target_languages = vec![preferences.translation_target_language];
            if let Some(secondary) = preferences.translation_secondary_language {
                if !target_languages.contains(&secondary) {
                    target_languages.push(secondary);
                }
            }
            let english_gloss = preferences.candidate_english_gloss
                && target_languages.iter().any(|language| {
                    matches!(
                        language,
                        msime_client_core::preferences::TranslationTargetLanguage::En
                    )
                });
            // `/fy` asks the selected service whatever the gloss switches say: it is the user's explicit request, a single English text translated into Chinese that comes back as a row which commits it. Nothing else rides it, so no offline dictionary is consulted and nothing is persisted.
            if let Some(command) = session.runtime.command_translation() {
                // The hosted account only glosses Chinese candidates, so `/fy` needs a service of the user's own.
                let services = selected_translation_services(
                    preferences,
                    true,
                    session.ai_credential.as_ref(),
                )?;
                if matches!(
                    services.provider,
                    TranslationService::Off | TranslationService::Account
                ) {
                    return Ok(Value::Null);
                }
                return Ok(json!({
                    "generation": command.generation,
                    "state_root": matches!(services.provider, TranslationService::Local).then_some(session.state_root.as_deref()).flatten(),
                    "sentence": true,
                    "target_language": "zh",
                    "target_languages": ["zh"],
                    "candidates": [{"text": command.text, "online_gloss": false}],
                    "provider": services.provider,
                    "translation_account": false,
                    "custom_translation": services.custom_translation,
                    "tencent_tmt": services.tencent_tmt,
                    "niutrans": services.niutrans,
                    "ai_assistant": services.ai_assistant,
                    "english_gloss": false,
                    "resources": Value::Null,
                    "user_data": Value::Null,
                }));
            }
            // 离线词典随包或在下载的离线释义包里时才查；不受候选词翻译开关影响时，要查的语言只看离线释义开关。
            let offline_languages_requested =
                preferences.candidate_translations || preferences.candidate_english_gloss;
            if !offline_languages_requested && !english_gloss {
                return Ok(Value::Null);
            }
            let Some(candidates_view) = session.runtime.translation_candidates() else {
                return Ok(Value::Null);
            };
            // 只有显示释义的方案才请求释义：Windows 不为日文候选请求释义，而韩文的汉字候选和中文一样带释义：훈음 由宿主自己画出，与这里的回答无关，翻译或释义画在它下面一行。按引擎当前的本地模式判断，临时日文组字同样不请求。网址模式也不请求：网址可能带着私密路径和参数，不能发给翻译服务。
            // 当前页有脚本插件的行（来源 14）时整页都不请求：插件的文字不能交给释义服务、用户的翻译服务，也不查离线释义，免得它经释义写回学到的词库。回答和页面按下标对齐，所以不逐行剔除；这时页上只有插件行，至多还有一行原样的兜底行，整页不请求没有损失。
            // 这两条判断归 `Runtime::page_requests_translations`，「仅当前高亮」给高亮行留译文那一行也用它。
            if !session.runtime.page_requests_translations() {
                return Ok(Value::Null);
            }
            let document = TranslationDocument {
                preferences,
                target_languages: &target_languages,
                english_gloss,
                resources: &session.options.resources,
                user_data: &session.options.user_data,
                state_root: session.state_root.as_deref(),
                ai_credential: session.ai_credential.as_ref(),
                generation: candidates_view.generation,
            };
            if !crate::translation_scope_highlighted(preferences) {
                let Some(mut query) = document.build(
                    &candidates_view.candidates,
                    preferences.candidate_translations,
                    true,
                )?
                else {
                    return Ok(Value::Null);
                };
                // 本地模型要几秒才答得完一页，冷加载时更久。离线释义开关开着、又是同一种目标语言时，词典释义另成一份 `gloss_query` 先画出来，模型答上哪个再换哪个；没有它，打开本地翻译反而看不到释义（#12552）。语言不同就不带，免得把另一种语言的释义画在译文的位置上。
                if query["provider"] == "local"
                    && preferences.candidate_english_gloss
                    && query["target_language"] == json!(preferences.translation_target_language)
                {
                    let glosses = TranslationDocument {
                        target_languages: &target_languages[..1],
                        english_gloss: matches!(
                            preferences.translation_target_language,
                            msime_client_core::preferences::TranslationTargetLanguage::En
                        ),
                        ..document
                    }
                    .build(&candidates_view.candidates, false, false)?;
                    if let Some(glosses) = glosses {
                        query["gloss_query"] = glosses;
                    }
                }
                return Ok(query);
            }
            // 「仅当前高亮」：候选词翻译只问高亮的那一个，离线释义开关要的释义另成一份不带服务的 `gloss_query`，覆盖整页。
            let highlighted = candidates_view
                .highlighted
                .and_then(|position| candidates_view.candidates.get(position))
                .map(std::slice::from_ref)
                .unwrap_or_default();
            let scoped = if highlighted.is_empty() {
                None
            } else {
                document.build(highlighted, true, true)?
            };
            let glosses = document.build(&candidates_view.candidates, false, false)?;
            Ok(match (scoped, glosses) {
                (Some(mut scoped), Some(glosses)) => {
                    scoped["gloss_query"] = glosses;
                    scoped
                }
                (Some(query), None) | (None, Some(query)) => query,
                (None, None) => Value::Null,
            })
        })
    })
}

/// 组一份翻译查询文档需要的会话状态，见 [`msime_client_translation_query`]。
struct TranslationDocument<'a> {
    preferences: &'a msime_client_core::preferences::Preferences,
    target_languages: &'a [msime_client_core::preferences::TranslationTargetLanguage],
    english_gloss: bool,
    resources: &'a str,
    user_data: &'a str,
    state_root: Option<&'a std::path::Path>,
    ai_credential: Option<&'a SessionAiCredential>,
    generation: u64,
}

impl TranslationDocument<'_> {
    /// 为 `candidates` 组一份查询文档；这些候选既不要候选词翻译、也不要离线释义时为 `None`。`translate` 是这些候选要不要候选词翻译：为假时不存英文翻译，离线词典只查离线释义开关要的。`with_services` 为假时文档不带任何翻译服务（`provider` 为 `none`、各服务配置为空、不问账号），宿主照常处理这份文档也不会联网，`gloss_query` 就是这样一份；为真时照旧按偏好带上所选的服务。
    fn build(
        &self,
        candidates: &[msime_input_runtime::TranslationCandidate],
        translate: bool,
        with_services: bool,
    ) -> Result<Option<Value>, String> {
        let preferences = self.preferences;
        let english_gloss = self.english_gloss;
        let persist_english_translation = translate
            && !preferences.local_translation.enabled
            && matches!(
                preferences.translation_target_language,
                msime_client_core::preferences::TranslationTargetLanguage::En
            );
        // Non-English targets with an offline dictionary installed beside the resources or in the downloaded offline-glosses pack, in preference order. The same switches as macOS's English fallback reach them: the offline gloss switch, or candidate translation, whose online answer replaces the offline one when it arrives. Never read from the user directory, so no user path is needed for them.
        let resources = std::path::Path::new(self.resources);
        let mut from_pack = false;
        let offline_gloss_languages = if translate || preferences.candidate_english_gloss {
            let mut languages = Vec::with_capacity(self.target_languages.len());
            languages.extend(self.target_languages.iter().filter_map(|language| {
                let language = serde_json::to_value(language).ok()?;
                let code = language.as_str()?;
                crate::offline_glosses_file(resources, self.state_root, code)?;
                from_pack |= crate::offline_glosses_beside(resources, code).is_none();
                Some(code.to_owned())
            }));
            languages
        } else {
            Vec::new()
        };
        if candidates.is_empty()
            || (!translate && !english_gloss && offline_gloss_languages.is_empty())
        {
            return Ok(None);
        }
        // Whether the online gloss endpoint may be asked about each candidate,
        // answered once here so every host applies the same rule. Only Chinese
        // candidates qualify: a gloss model has nothing to say about "cun",
        // "123", "OpenAI", a punctuation candidate or an emoji, and asking
        // spends the account's bounded quota to put noise under candidates
        // that should carry no gloss - a pinyin buffer candidate also hands
        // the user's raw keystrokes to a remote service.
        //
        // The gloss path only. A user's own translator detects the direction
        // per candidate, so English candidates still reach it, and the offline
        // dictionary answers for every candidate because it never leaves the
        // machine.
        //
        // Emoji and kaomoji sources never qualify, whatever their text: many kaomoji carry Han characters ("(*Φ皿Φ*)") and would otherwise queue behind real words on the serial on-device model and spend account quota, as Windows' BuildTranslationQuery already refuses.
        //
        // 日文混输行（来源 13）同样不请求：私、開始 这样的汉字是日文，当中文请求释义会在日文下面写出中文意思，还花掉额度。
        let mut rows = Vec::with_capacity(candidates.len());
        rows.extend(candidates.iter().map(|candidate| {
            json!({
                "text": candidate.text,
                "source": candidate.source,
                "online_gloss": with_services
                    && !msime_client_core::translation::source_gets_no_gloss(candidate.source)
                    && msime_client_core::translation::is_cloud_translatable_chinese(
                        &candidate.text,
                    ),
            })
        }));
        let services = if with_services {
            selected_translation_services(
                preferences,
                preferences.candidate_translations,
                self.ai_credential,
            )?
        } else {
            TranslationServices {
                provider: TranslationService::Off,
                translation_account: false,
                custom_translation: None,
                tencent_tmt: None,
                niutrans: None,
                ai_assistant: None,
            }
        };
        if matches!(services.provider, TranslationService::Local) {
            rows.retain(|row| {
                row["source"].as_u64().is_some_and(|source| {
                    u8::try_from(source).is_ok_and(|source| {
                        !msime_client_core::translation::source_gets_no_gloss(source)
                    })
                })
            });
            if rows.is_empty() {
                return Ok(None);
            }
        }
        let mut query = json!({
            "generation": self.generation,
            "target_language": serde_json::to_value(preferences.translation_target_language)
                .map_err(|e| e.to_string())?,
            "target_languages": self.target_languages
                .iter()
                .map(|language| serde_json::to_value(language).map_err(|e| e.to_string()))
                .collect::<Result<Vec<_>, _>>()?,
            "candidates": rows,
            "provider": services.provider,
            "translation_account": services.translation_account,
            "custom_translation": services.custom_translation,
            "tencent_tmt": services.tencent_tmt,
            "niutrans": services.niutrans,
            "ai_assistant": services.ai_assistant,
            "english_gloss": english_gloss,
            // 资源目录在要查离线释义（英文或其他语言）时带上，打开读音时也带上：读音表 pronunciations/en-phonetic.db 装在资源目录旁边，在线翻译出来的英文释义也要靠读音表标音标。
            // 用户目录在要查英文释义时带上，要把成功的英文翻译存下来时也带上：宿主的后台工作线程把它们写进用户目录。
            "resources": (english_gloss
                || !offline_gloss_languages.is_empty()
                || preferences.candidate_pronunciation)
                .then(|| self.resources.to_owned()),
            "user_data": (english_gloss || persist_english_translation)
                .then(|| self.user_data.to_owned()),
        });
        if matches!(services.provider, TranslationService::Local) {
            query["target_language"] = json!(preferences.local_translation.target_language);
            query["target_languages"] = json!([preferences.local_translation.target_language]);
            query["state_root"] = json!(self.state_root);
            // 本地结果不写入只按云目标语言索引的旧英文翻译缓存。
            query["user_data"] = Value::Null;
        }
        // Omitted rather than empty, so a host with no offline dictionary installed sees the query it always did.
        if !offline_gloss_languages.is_empty() {
            query["offline_gloss_languages"] = json!(offline_gloss_languages);
        }
        // 同样只在打开时出现：宿主把它画出的释义行连同各自的目标语言交给 msime_client_pronunciation_request 去读（有系统日文分词器的宿主可以自己读日文行）。
        if preferences.candidate_pronunciation {
            query["candidate_pronunciation"] = json!(true);
        }
        // Only when a dictionary comes from the downloaded pack: the host passes it back to msime_client_candidate_gloss_request, which looks there after the resources.
        if from_pack {
            if let Some(state_root) = self.state_root.and_then(|path| path.to_str()) {
                query["state_root"] = json!(state_root);
            }
        }
        Ok(Some(query))
    }
}

/// Build the default HTTPS cloud URL for a copied eligible query. The host
/// performs the request and later calls `msime_client_apply_online_candidate`.
///
/// # Safety
/// `query` must point to a readable UTF-8 JSON buffer of `query_length` bytes,
/// or be null only when `query_length` is zero. The buffer is not retained.
#[no_mangle]
pub unsafe extern "C" fn msime_client_cloud_request_url(
    query: *const u8,
    query_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null() || query_length > msime_input_runtime::MAX_ONLINE_QUERY_BYTES {
            return Err("invalid cloud query buffer".into());
        }
        let query = serde_json::from_slice::<OnlineQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid online query document")?;
        let url = msime_input_runtime::cloud_request_url(&query)
            .ok_or_else(|| "cloud query is not eligible".to_owned())?;
        Ok(json!(url))
    })
}

/// Query a user-owned Unix-socket provider off the session thread.
/// Returns null when the provider has no candidate or is unavailable.
///
/// # Safety
/// The caller must provide readable buffers of the stated lengths, or null pointers only with
/// zero lengths; buffers are read for the duration of this call and never retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_online_provider_request(
    query: *const u8,
    query_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null()
            || socket_path.is_null()
            || query_length > msime_input_runtime::MAX_ONLINE_QUERY_BYTES
            || socket_length > 4096
        {
            return Err("invalid online provider buffer".into());
        }
        let query = serde_json::from_slice::<OnlineQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid online query document")?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        Ok(UnixSocketProvider::new(path)
            .query_candidates(query)
            .map(online_candidate_response)
            .unwrap_or(Value::Null))
    })
}

/// Forward one account-backed dictionary operation to a user-owned Linux
/// provider. The request is validated before it crosses the Unix socket.
///
/// # Safety
/// The caller must provide non-null readable buffers of the stated lengths. The buffers are read
/// only for the duration of this call and are never retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_cloud_dictionary_provider_request(
    request: *const u8,
    request_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if request.is_null()
            || socket_path.is_null()
            || request_length > 65_536
            || socket_length > 4096
        {
            return Err("invalid cloud dictionary provider buffer".into());
        }
        let request_bytes = unsafe { std::slice::from_raw_parts(request, request_length) };
        let parsed =
            serde_json::from_slice::<cloud_dictionary::CloudDictionaryRequest>(request_bytes)
                .map_err(|_| "invalid cloud dictionary request")?;
        cloud_dictionary::validate_cloud_request(&parsed).map_err(|error| error.to_owned())?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        let request = serde_json::from_slice::<serde_json::Value>(request_bytes)
            .map_err(|_| "invalid cloud dictionary request")?;
        msime_input_runtime::UnixSocketProvider::new(path)
            .cloud_dictionary(request)
            .ok_or_else(|| "cloud dictionary provider unavailable".to_owned())
    })
}

/// Forward one validated account-backed cloud clipboard operation to a
/// user-owned Linux provider.
///
/// # Safety
/// The caller must provide non-null readable buffers of the stated lengths. The buffers are read
/// only for the duration of this call and are never retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_cloud_clipboard_provider_request(
    request: *const u8,
    request_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if request.is_null()
            || socket_path.is_null()
            || request_length > 65_536
            || socket_length > 4096
        {
            return Err("invalid cloud clipboard provider buffer".into());
        }
        let request_bytes = unsafe { std::slice::from_raw_parts(request, request_length) };
        let request = serde_json::from_slice::<serde_json::Value>(request_bytes)
            .map_err(|_| "invalid cloud clipboard request")?;
        cloud_clipboard::validate_provider_request(&request).map_err(|error| error.to_owned())?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        msime_input_runtime::UnixSocketProvider::new(path)
            .cloud_clipboard(request)
            .ok_or_else(|| "cloud clipboard provider unavailable".to_owned())
    })
}

/// 端到端加密的 sans-IO 驱动：开始一个操作或交回上一步请求的响应，得到下一步要发的请求、结果或错误。格式见 `docs/cloud-clipboard-e2e.md` 的「客户端驱动」。请求顶层的 `domain` 缺省为 `clipboard`（云剪贴板）；为 `learning` 时是输入习惯同步的驱动，操作和结果见 `docs/learning-sync.md` 的「客户端驱动」。不访问会话，也不打开任何连接；请求最大 2 MiB（交回的列表正文最多 50 条、每条约 16 KiB 密文）。
///
/// # Safety
/// `request` must point to a readable UTF-8 JSON buffer of `request_length` bytes. The buffer is
/// read only for the duration of this call and is never retained.
#[no_mangle]
pub unsafe extern "C" fn msime_client_cloud_clipboard_e2e(
    request: *const u8,
    request_length: usize,
) -> *mut c_char {
    response(|| {
        if request.is_null() || request_length > CLOUD_CLIPBOARD_E2E_REQUEST_LIMIT {
            return Err("invalid cloud clipboard e2e buffer".into());
        }
        msime_client_core::cloud::e2e_drive_json(unsafe {
            std::slice::from_raw_parts(request, request_length)
        })
    })
}

const CLOUD_CLIPBOARD_E2E_REQUEST_LIMIT: usize = 2 * 1024 * 1024;

/// Query a user-owned Unix-socket translation provider.
///
/// # Safety
/// Both buffers must be non-null readable UTF-8 buffers for the stated lengths;
/// they are copied for the duration of this call and never retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_translation_provider_request(
    query: *const u8,
    query_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null() || socket_path.is_null() || query_length > 16384 || socket_length > 4096
        {
            return Err("invalid translation provider buffer".into());
        }
        let query = serde_json::from_slice::<TranslationQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid translation query document")?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        Ok(UnixSocketProvider::new(path)
            .translate(query)
            .map(|items| json!({"translations": items}))
            .unwrap_or(Value::Null))
    })
}

/// Query a user-owned Linux handwriting recognizer over a Unix socket.
/// The request is a bounded JSON HandwritingQuery; the response is
/// `{candidates:[...]}` or null when the recognizer is unavailable.
///
/// # Safety
/// All pointers must reference readable buffers of the stated lengths for
/// the duration of this call; the buffers are not retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_handwriting_provider_request(
    query: *const u8,
    query_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null()
            || socket_path.is_null()
            || query_length > 262_144
            || socket_length > 4096
        {
            return Err("invalid handwriting provider buffer".into());
        }
        let query = serde_json::from_slice::<HandwritingQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid handwriting query document")?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        Ok(UnixSocketProvider::new(path)
            .handwriting(query)
            .map(|candidates| json!({"candidates": candidates}))
            .unwrap_or(Value::Null))
    })
}

/// Run the Engine's optional offline handwriting recognizer against a trusted
/// packaged model. The model path is supplied by the native host, never by a
/// webview or remote provider.
///
/// # Safety
/// The caller must provide non-null readable buffers of the stated lengths. The buffers are read
/// only for the duration of this call and are never retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_handwriting_local_request(
    query: *const u8,
    query_length: usize,
    model_path: *const u8,
    model_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null() || model_path.is_null() || query_length > 262_144 || model_length > 4096
        {
            return Err("invalid local handwriting buffer".into());
        }
        let query = serde_json::from_slice::<HandwritingQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid handwriting query document")?;
        let model =
            std::str::from_utf8(unsafe { std::slice::from_raw_parts(model_path, model_length) })
                .map_err(|_| "model path is not UTF-8")?;
        if !std::path::Path::new(model).is_absolute() {
            return Err("model path must be absolute".into());
        }
        let candidates = engine_handwriting_candidates(model, &query, 1.0, 1.0)?;
        Ok(json!({"candidates": candidates}))
    })
}

/// Query a user-owned Linux emoji catalog over a Unix socket.
/// The response is `{items:[{text,annotation}]}` or null when unavailable.
///
/// # Safety
/// All pointers must reference readable buffers of the stated lengths for
/// the duration of this call; the buffers are not retained.
#[cfg(unix)]
#[no_mangle]
pub unsafe extern "C" fn msime_client_emoji_provider_request(
    query: *const u8,
    query_length: usize,
    socket_path: *const u8,
    socket_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null() || socket_path.is_null() || query_length > 16_384 || socket_length > 4096
        {
            return Err("invalid emoji provider buffer".into());
        }
        let query = serde_json::from_slice::<EmojiPanelQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid emoji query document")?;
        let path = super::parse_absolute_socket_path(unsafe {
            std::slice::from_raw_parts(socket_path, socket_length)
        })?;
        Ok(UnixSocketProvider::new(path)
            .emoji(query)
            .map(|items| json!({"items": items}))
            .unwrap_or(Value::Null))
    })
}

#[derive(Deserialize)]
pub(crate) struct EmojiCatalogQuery {
    #[serde(flatten)]
    pub(crate) panel: EmojiPanelQuery,
    #[serde(default)]
    pub(crate) offset: usize,
    #[serde(default)]
    pub(crate) group: String,
    #[serde(default)]
    pub(crate) list_groups: bool,
    #[serde(default)]
    pub(crate) list_symbol_groups: bool,
    #[serde(default)]
    pub(crate) parent: String,
    #[serde(default)]
    pub(crate) cursor: bool,
    /// 插件目录的绝对路径，`list_plugin_symbol_groups` 从这里读符号集。
    #[serde(default)]
    pub(crate) plugins: Option<String>,
    #[serde(default)]
    pub(crate) list_plugin_symbol_groups: bool,
}

/// 从本地已校验的 `msime-others.db` 读取表情目录，不需要提供商套接字。
/// 成功值包含 `{items:[{text,annotation,group}]}`；`cursor:true` 还返回
/// `next_offset` 与 `complete`，保留重复条目并越过坏行。目录不可读时返回错误。
///
/// # Safety
/// 所有指针须在调用期间指向所述长度的可读缓冲区；函数不保留缓冲区。
#[no_mangle]
pub unsafe extern "C" fn msime_client_emoji_catalog_request(
    query: *const u8,
    query_length: usize,
    resources: *const u8,
    resources_length: usize,
) -> *mut c_char {
    response(|| {
        if query.is_null()
            || resources.is_null()
            || query_length > 16_384
            || resources_length > 4096
        {
            return Err("invalid local emoji buffer".into());
        }
        let query = serde_json::from_slice::<EmojiCatalogQuery>(unsafe {
            std::slice::from_raw_parts(query, query_length)
        })
        .map_err(|_| "invalid emoji query document")?;
        let resources = super::parse_absolute_path(
            unsafe { std::slice::from_raw_parts(resources, resources_length) },
            "resources path is not UTF-8",
            "resources path must be absolute",
        )?;
        if i64::try_from(query.offset).is_err() || query.panel.limit == 0 {
            return Err("invalid emoji page".into());
        }
        if query.list_groups {
            let groups = msime_engine::host::emoji_catalog_groups(resources, &query.panel.category)
                .map_err(|_| "local emoji catalog unavailable")?;
            return Ok(json!({"groups": groups}));
        }
        if query.list_plugin_symbol_groups {
            // 符号集插件不依赖 msime-others.db：目录不可用时内置符号读不出来，插件组照样给。没传插件目录时没有插件组。
            let groups = match query.plugins.as_deref() {
                None => Vec::new(),
                Some(plugins) if std::path::Path::new(plugins).is_absolute() => {
                    crate::plugin_symbol_groups(std::path::Path::new(plugins))
                }
                Some(_) => return Err("plugins path must be absolute".into()),
            };
            return Ok(json!({ "plugin_symbol_groups": groups }));
        }
        if query.list_symbol_groups {
            let groups = msime_engine::host::emoji_symbol_groups(resources)
                .map_err(|_| "local emoji catalog unavailable")?;
            let mut symbol_groups = Vec::with_capacity(groups.len());
            symbol_groups.extend(
                groups
                    .into_iter()
                    .map(|group| json!({"parent":group.parent,"title":group.title})),
            );
            return Ok(json!({"symbol_groups": symbol_groups}));
        }
        if !query.parent.is_empty() && query.panel.category != "symbols" {
            return Err("parent filter requires symbols catalog".into());
        }
        if query.cursor {
            let slice = msime_engine::host::emoji_catalog_slice(
                resources,
                &query.panel.search,
                &query.panel.category,
                &query.group,
                query.offset,
                u16::from(query.panel.limit),
                &query.parent,
            )
            .map_err(|_| "local emoji catalog unavailable")?;
            let next_offset = slice.next_offset;
            let complete = slice.complete;
            let mut items = Vec::with_capacity(slice.items.len());
            items.extend(slice.items.into_iter().map(|item| {
                json!({
                    "text": item.text, "annotation": item.annotation, "group": item.group,
                })
            }));
            return Ok(json!({
                "items": items,
                "next_offset": next_offset,
                "complete": complete,
            }));
        }
        let items = msime_engine::host::emoji_catalog_filtered_page(
            resources,
            &query.panel.search,
            &query.panel.category,
            &query.group,
            query.offset,
            u16::from(query.panel.limit),
            &query.parent,
        )
        .map_err(|_| "local emoji catalog unavailable")?;
        let mut rendered_items = Vec::with_capacity(items.len());
        rendered_items.extend(items.into_iter().map(|item| {
            json!({
                "text": item.text,
                "annotation": item.annotation,
                "group": item.group,
            })
        }));
        Ok(json!({
            "items": rendered_items
        }))
    })
}

#[cfg(test)]
#[cfg(unix)]
#[path = "providers/clipboard_binding_tests.rs"]
mod clipboard_binding_tests;

#[cfg(test)]
mod tests {
    use super::online_candidate_response;
    use serde_json::json;

    #[test]
    fn online_candidate_response_carries_only_the_batch() {
        let value =
            online_candidate_response(vec![("first".to_owned(), 0), ("second".to_owned(), 1)]);

        assert_eq!(
            value,
            json!({"candidates": [
                {"text": "first", "source": 0},
                {"text": "second", "source": 1},
            ]})
        );
    }
}
