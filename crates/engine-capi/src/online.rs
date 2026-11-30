//! G3 只转换 C 参数、查询文档和结果；在线时效、候选合并、翻译与语音状态仍由 engine-runtime 决定。

use crate::abi::{check_output, input_str, write_owned, Failure, Outcome};
use crate::input::{finish, plain, with_input, InputState, Stamp};
use crate::*;
use msime_engine_runtime::codec::cloud_candidates::CloudCandidatePreferences;
use msime_engine_runtime::codec::cloud_query::cloud_candidate_from_response;
use msime_engine_runtime::lifecycle::Call;
use msime_engine_runtime::session::online::{PendingTranslation, TranslationRows};
use msime_engine_runtime::session::standalone::online::OnlineQueryDocument;
use msime_engine_runtime::text::is_bounded_text;
use msime_engine_runtime::{DispatchFacts, Transition, TranslationCandidate, View};
use serde::Deserialize;
use serde_json::{json, Value};
use std::ffi::c_char;

const ANSWER_LIMIT: usize = 1_048_576;

/// 安装或清除只驻留本会话内存的 AI 凭据，并绑定当前请求的 endpoint。空文本清除凭据；变化时撤销旧 AI 候选与查询，同值调用不改变组字。凭据不写回偏好，也不进入待发查询 JSON。
///
/// # Safety
/// `input` 是 owner 线程持有的有效句柄；`token` 在非空时指向 `len` 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_set_ai_credential(
    input: *mut msime_engine_input,
    token: *const c_char,
    len: usize,
) -> i32 {
    with_input(input, |state| {
        if len > 4096 {
            return Err(Failure::invalid("invalid AI credential buffer"));
        }
        // SAFETY: 长度已限制；调用方保证非空指针的可读范围。
        let token = unsafe { input_str(token, len, "AI credential") }?;
        if !is_bounded_text(token, 4096) {
            return Err(Failure::invalid("invalid AI credential"));
        }
        state
            .session
            .set_ai_credential((!token.is_empty()).then(|| token.to_owned()))
            .map_err(failed)
    })
}

fn failed(error: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, error)
}
fn unsupported(message: &'static str) -> Failure {
    Failure::new(MSIME_ENGINE_UNSUPPORTED, message)
}
fn kind(kind: u32) -> Outcome {
    if kind <= MSIME_ENGINE_ONLINE_VOICE {
        Ok(())
    } else {
        Err(unsupported("unknown online kind"))
    }
}
fn rows(candidates: &[TranslationCandidate]) -> Value {
    candidates
        .iter()
        .map(|candidate| json!({"text":candidate.text,"source":candidate.source}))
        .collect()
}

fn translation_query(state: &InputState, kind: u32) -> Value {
    match state.session.pending_translation() {
        Some(PendingTranslation::Command(command)) if kind == MSIME_ENGINE_ONLINE_TRANSLATION => {
            json!({"generation":command.generation,"sentence":true,"target_languages":["zh"],"english_gloss":false,"candidates":[{"text":command.text}]})
        }
        Some(PendingTranslation::Page(page)) => {
            let candidates = match (&page.rows, kind) {
                (
                    TranslationRows::All {
                        candidates,
                        translate,
                    },
                    MSIME_ENGINE_ONLINE_TRANSLATION,
                ) => {
                    if !translate {
                        return Value::Null;
                    }
                    rows(candidates)
                }
                (TranslationRows::All { candidates, .. }, _) => rows(candidates),
                (
                    TranslationRows::Highlighted { highlighted, .. },
                    MSIME_ENGINE_ONLINE_TRANSLATION,
                ) => {
                    let Some(candidate) = highlighted else {
                        return Value::Null;
                    };
                    rows(std::slice::from_ref(candidate))
                }
                (TranslationRows::Highlighted { gloss, .. }, _) => rows(gloss),
            };
            json!({"generation":page.generation,"sentence":false,"target_languages":page.target_languages,"english_gloss":page.english_gloss,"candidates":candidates})
        }
        _ => Value::Null,
    }
}

/// 复制待发查询；CLOUD/AI 不含地址、凭据或 provider 配置，只带业务查询与不透明配置摘要。对外云请求描述符和 provider codec 接口留到 P1D-02；VOICE 开始一轮识别并返回 `{generation}`。字符串用 `msime_engine_string_free` 释放。
///
/// # Safety
/// 句柄有效，`query_json` 非空且可写一个指针；输入句柄仍须由 owner 线程调用。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_pending_query(
    input: *mut msime_engine_input,
    online_kind: u32,
    query_json: *mut *mut c_char,
) -> i32 {
    with_input(input, |state| {
        if query_json.is_null() {
            return Err(Failure::null("query_json"));
        }
        // SAFETY: 已核对输出指针，调用方保证可写。
        unsafe { query_json.write(std::ptr::null_mut()) };
        kind(online_kind)?;
        let value = match online_kind {
            MSIME_ENGINE_ONLINE_CLOUD | MSIME_ENGINE_ONLINE_AI => {
                serde_json::to_value(state.session.pending_online_document().map_err(failed)?)
                    .map_err(|error| failed(error.to_string()))?
            }
            MSIME_ENGINE_ONLINE_TRANSLATION | MSIME_ENGINE_ONLINE_GLOSS => {
                translation_query(state, online_kind)
            }
            MSIME_ENGINE_ONLINE_VOICE => {
                let generation = state
                    .session
                    .voice_start()
                    .ok_or_else(|| failed("voice generation exhausted".into()))?;
                json!({"generation":generation})
            }
            _ => unreachable!(),
        };
        // SAFETY: 输出指针已校验，JSON 不含未转义的 NUL。
        unsafe { write_owned(query_json, value.to_string()) };
        Ok(())
    })
}

#[derive(Deserialize)]
#[serde(rename_all = "snake_case")]
enum OnlineOperation {
    Candidate,
    Candidates,
    CloudResponse,
    Resolve,
    #[serde(other)]
    Unknown,
}

// 直接从原始 JSON 解码，重复字段由 serde 拒绝，不能先转 Value 抹掉重复项。
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CandidateAnswer {
    op: OnlineOperation,
    query: Option<OnlineQueryDocument>,
    source: Option<u8>,
    candidate: Option<String>,
    candidates: Option<Vec<String>>,
    body: Option<String>,
    provider_json: Option<CloudCandidatePreferences>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct TranslationAnswer {
    text: String,
    translation: String,
    gloss: Option<bool>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct VoiceAnswer {
    text: String,
}

// serde 的 struct 也接受序列；这里只检查 JSON 形状，字段及重复键仍交给下面的原文 typed decode。
fn check_shape(document: &str, online_kind: u32) -> Outcome {
    let value: Value = serde_json::from_str(document)
        .map_err(|_| Failure::invalid("invalid online answer JSON"))?;
    match online_kind {
        MSIME_ENGINE_ONLINE_TRANSLATION | MSIME_ENGINE_ONLINE_GLOSS => {
            let rows = value
                .as_array()
                .ok_or_else(|| Failure::invalid("translations must be an array"))?;
            if rows.iter().any(|row| !row.is_object()) {
                return Err(Failure::invalid("translation entries must be objects"));
            }
        }
        _ => {
            let object = value
                .as_object()
                .ok_or_else(|| Failure::invalid("online answer must be an object"))?;
            if online_kind != MSIME_ENGINE_ONLINE_VOICE {
                for name in ["query", "provider_json"] {
                    if object.get(name).is_some_and(|field| !field.is_object()) {
                        return Err(Failure::invalid("query and provider_json must be objects"));
                    }
                }
            }
        }
    }
    Ok(())
}

unsafe fn complete(
    state: &mut InputState,
    view: View,
    applied: bool,
    commit: Option<String>,
    before: Stamp,
    output: *mut msime_engine_input_result,
) -> Outcome {
    let transition = Transition {
        handled: applied,
        commit,
        commit_cursor_suffix: None,
        commit_context: None,
        diagnostic: None,
        view,
    };
    // SAFETY: 外层入口已核对可选输出的布局，字符串由统一结果缓存持有。
    unsafe {
        finish(
            state,
            plain(transition, DispatchFacts::default()),
            Call::SideChannel,
            before,
            u32::from(applied),
            output,
        )
    }
}

fn apply_candidates(
    state: &mut InputState,
    generation: u64,
    online_kind: u32,
    document: &str,
) -> Outcome<msime_engine_runtime::session::online::OnlineApplied> {
    let request: CandidateAnswer = serde_json::from_str(document)
        .map_err(|_| Failure::invalid("invalid online answer document"))?;
    if matches!(request.op, OnlineOperation::Unknown) {
        return Err(unsupported("unknown online operation"));
    }
    let source = online_kind as u8;
    if request.source.is_some_and(|value| value != source) {
        return Err(Failure::invalid("online kind and source disagree"));
    }
    let cloud_response = matches!(request.op, OnlineOperation::CloudResponse);
    let provider = if cloud_response {
        if online_kind != MSIME_ENGINE_ONLINE_CLOUD {
            return Err(unsupported("cloud_response requires CLOUD"));
        }
        Some(
            request
                .provider_json
                .as_ref()
                .ok_or_else(|| Failure::invalid("cloud_response requires provider_json"))?,
        )
    } else {
        if request.provider_json.is_some() {
            return Err(Failure::invalid(
                "provider_json is only valid for cloud_response",
            ));
        }
        None
    };
    let query = request
        .query
        .ok_or_else(|| Failure::invalid("online answer requires its query"))?;
    if serde_json::to_vec(&query)
        .map_err(|error| failed(error.to_string()))?
        .len()
        > msime_engine_runtime::MAX_ONLINE_QUERY_BYTES
    {
        return Err(Failure::invalid("online query exceeds its byte limit"));
    }
    if query.generation != generation {
        return Err(Failure::new(
            MSIME_ENGINE_STALE,
            "online generation disagrees with query",
        ));
    }
    let query = state
        .session
        .restore_online_document(query, source, provider)
        .map_err(failed)?
        .ok_or_else(|| {
            if cloud_response {
                Failure::invalid("provider_json is invalid or does not match the copied query")
            } else {
                Failure::new(MSIME_ENGINE_STALE, "online provider configuration is stale")
            }
        })?;
    let invalid = || Failure::invalid("online payload does not match its operation");
    match request.op {
        OnlineOperation::Candidate => {
            let candidate = request.candidate.ok_or_else(invalid)?;
            if request.candidates.is_some() || request.body.is_some() || candidate.len() > 4096 {
                return Err(invalid());
            }
            state
                .session
                .apply_online_candidate(query, &candidate, source)
                .map_err(failed)
        }
        OnlineOperation::Candidates => {
            let candidates = request.candidates.ok_or_else(invalid)?;
            if request.candidate.is_some()
                || request.body.is_some()
                || serde_json::to_vec(&candidates)
                    .map_err(|error| failed(error.to_string()))?
                    .len()
                    > 16384
            {
                return Err(invalid());
            }
            state
                .session
                .apply_online_candidates(query, &candidates, source)
                .map_err(failed)
        }
        OnlineOperation::CloudResponse => {
            let body = request.body.ok_or_else(invalid)?;
            if request.candidate.is_some() || request.candidates.is_some() || body.len() > 262144 {
                return Err(invalid());
            }
            // 与旧宿主相同，先解析并处理 codec 的缓存，再进入会话检查时效；内部 descriptor 由已有 helper 重建，地址和凭据从不经过 G3 查询 JSON。
            let candidate = cloud_candidate_from_response(query.clone(), body.as_bytes());
            state
                .session
                .apply_cloud_response(&query, candidate)
                .map_err(failed)
        }
        OnlineOperation::Resolve => {
            if request.candidate.is_some() || request.candidates.is_some() || request.body.is_some()
            {
                return Err(invalid());
            }
            Ok(state.session.resolve_online_candidates())
        }
        OnlineOperation::Unknown => unreachable!(),
    }
}

/// 应用一份回包。CLOUD/AI 使用 `{op,query,source?,candidate?|candidates?|body?}`，op 为 candidate、candidates、cloud_response 或 resolve；cloud_response 还必须提供调用方原有的 `provider_json` 配置对象，摘要须与复制的查询一致，其余 op 禁止带该字段。TRANSLATION/GLOSS 使用旧宿主的 `{text,translation,gloss?}` 对象数组，GLOSS 缺省标为释义；VOICE 使用 `{text}` 对象。`result.answer` 表示是否应用，过时的 runtime 回包不改视图。
///
/// `generation` 原样取对应 `pending_query` 的字段：CLOUD/AI 是核心在线查询代次，TRANSLATION/GLOSS 是候选页代次，VOICE 是独立语音 token；不能用统一的 View 或 result.generation 代替。
///
/// # Safety
/// 句柄有效，`json` 有 `len` 个可读字节，可选 result 满足 `struct_size` 约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_apply_online(
    input: *mut msime_engine_input,
    generation: u64,
    online_kind: u32,
    json: *const c_char,
    len: usize,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        kind(online_kind)?;
        // SAFETY: 调用方保证输出内存有效；大小在这里核对，失败前不改变语音或在线状态。
        unsafe { check_output(result, "result") }?;
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        if len > ANSWER_LIMIT {
            return Err(Failure::invalid("online answer exceeds its byte limit"));
        }
        // SAFETY: 调用方保证输入内存长度，helper 负责 UTF-8 校验。
        let document = unsafe { input_str(json, len, "json") }?;
        check_shape(document, online_kind)?;
        let before = Stamp::of(state);
        let (applied, view, commit) = match online_kind {
            MSIME_ENGINE_ONLINE_CLOUD | MSIME_ENGINE_ONLINE_AI => {
                let applied = apply_candidates(state, generation, online_kind, document)?;
                (applied.applied, applied.view, None)
            }
            MSIME_ENGINE_ONLINE_TRANSLATION | MSIME_ENGINE_ONLINE_GLOSS => {
                let entries: Vec<TranslationAnswer> = serde_json::from_str(document)
                    .map_err(|_| Failure::invalid("translations must be a UTF-8 JSON array"))?;
                if entries.len() > 4096
                    || entries.iter().any(|entry| {
                        !is_bounded_text(&entry.text, 4096)
                            || !is_bounded_text(&entry.translation, 4096)
                            || (online_kind == MSIME_ENGINE_ONLINE_GLOSS
                                && entry.gloss == Some(false))
                    })
                {
                    return Err(Failure::invalid(
                        "translation entries exceed limits or disagree with GLOSS",
                    ));
                }
                let applied = state.session.apply_translations(
                    generation,
                    entries.into_iter().map(|entry| {
                        (
                            entry.text,
                            entry.translation,
                            entry
                                .gloss
                                .unwrap_or(online_kind == MSIME_ENGINE_ONLINE_GLOSS),
                        )
                    }),
                );
                (applied.applied, applied.view, None)
            }
            MSIME_ENGINE_ONLINE_VOICE => {
                let voice: VoiceAnswer = serde_json::from_str(document)
                    .map_err(|_| Failure::invalid("invalid voice answer document"))?;
                if voice.text.len() > 65536 {
                    return Err(Failure::invalid("voice text exceeds its byte limit"));
                }
                // 语音旧入口只交回原始识别文字，不改变组字、不做全角或上屏整理，也不制造按键统计和生命周期提交。
                let commit = state.session.voice_apply(generation, &voice.text);
                (
                    commit.is_some(),
                    state.session.input().runtime.view(),
                    commit,
                )
            }
            _ => unreachable!(),
        };
        // SAFETY: 上面已经核对输出布局，统一缓存保证借出字符串存活。
        unsafe { complete(state, view, applied, commit, before, result) }
    })
}

/// 清除来源 0/1 的在线行、取消语音，或按旧空翻译数组语义清掉全部翻译和释义。
///
/// # Safety
/// 句柄有效，可选 result 满足 `struct_size` 约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_clear_online(
    input: *mut msime_engine_input,
    online_kind: u32,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        kind(online_kind)?;
        // SAFETY: 调用方保证可选输出内存有效。
        unsafe { check_output(result, "result") }?;
        let before = Stamp::of(state);
        let view = match online_kind {
            MSIME_ENGINE_ONLINE_CLOUD | MSIME_ENGINE_ONLINE_AI => state
                .session
                .clear_online_candidates(online_kind as u8)
                .map_err(failed)?,
            MSIME_ENGINE_ONLINE_TRANSLATION | MSIME_ENGINE_ONLINE_GLOSS => {
                let generation = state.session.input().runtime.generation();
                state.session.apply_translations(generation, []).view
            }
            MSIME_ENGINE_ONLINE_VOICE => {
                state.session.voice_cancel();
                state.session.input().runtime.view()
            }
            _ => unreachable!(),
        };
        // SAFETY: 输出已校验，借用缓存与其他输入入口相同。
        unsafe { complete(state, view, true, None, before, result) }
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::input::test_support as support;
    use std::ptr::null_mut;

    #[test]
    fn g3_busy_and_poison_use_the_real_handle_borrow_guard() {
        let fixture = support::Fixture::new();
        let document = fixture.document.to_string();
        let mut input = null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(document.as_ptr().cast(), document.len(), &mut input) },
            MSIME_ENGINE_OK
        );
        assert_eq!(
            with_input(input, |_| {
                let mut query = null_mut();
                let codes = unsafe {
                    [
                        msime_engine_input_pending_query(
                            input,
                            MSIME_ENGINE_ONLINE_VOICE,
                            &mut query,
                        ),
                        msime_engine_input_apply_online(
                            input,
                            0,
                            MSIME_ENGINE_ONLINE_VOICE,
                            c"{}".as_ptr(),
                            2,
                            null_mut(),
                        ),
                        msime_engine_input_clear_online(
                            input,
                            MSIME_ENGINE_ONLINE_VOICE,
                            null_mut(),
                        ),
                    ]
                };
                assert_eq!(codes, [MSIME_ENGINE_BUSY; 3]);
                assert!(query.is_null());
                Ok(())
            }),
            MSIME_ENGINE_OK
        );
        let mut query = null_mut();
        assert_eq!(
            unsafe {
                msime_engine_input_pending_query(input, MSIME_ENGINE_ONLINE_VOICE, &mut query)
            },
            MSIME_ENGINE_OK
        );
        let pending = unsafe { std::ffi::CStr::from_ptr(query) }.to_str().unwrap();
        assert_eq!(pending, "{\"generation\":1}");
        unsafe { msime_engine_string_free(query) };
        assert_eq!(
            with_input(input, |_| panic!("synthetic G3 owner panic")),
            MSIME_ENGINE_PANIC
        );
        let codes = unsafe {
            [
                msime_engine_input_pending_query(input, MSIME_ENGINE_ONLINE_VOICE, &mut query),
                msime_engine_input_apply_online(
                    input,
                    1,
                    MSIME_ENGINE_ONLINE_VOICE,
                    c"{}".as_ptr(),
                    2,
                    null_mut(),
                ),
                msime_engine_input_clear_online(input, MSIME_ENGINE_ONLINE_VOICE, null_mut()),
            ]
        };
        assert_eq!(codes, [MSIME_ENGINE_PANIC; 3]);
        assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
    }
}
