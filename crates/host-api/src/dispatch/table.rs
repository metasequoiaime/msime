//! The built-in method table: one row per C export the dispatcher adapts, each under the same `#[cfg]` as the export itself, and the explicit list of exports it does not adapt.
//!
//! A row spells out everything the wire needs and nothing is inferred from parameter names: the params shape, each argument's name (the C parameter name, without its `_length` companion) and encoding, what the export returns, whether it runs as a job, how a running job is cancelled, whether it accepts a session store and whether it writes preferences. `dispatch.describe` reports the rows as written. The parity test in `parity.rs` checks by text that every export is either a row here or excluded below.

use super::builtin::{self, Args, Kind, Raw};
use super::jobs::JobCtx;
use super::{register, CancelAck, CancelAction, Flags, Method, Origin, Shape};
use serde_json::{json, Map, Value};
use Kind::{Bool, Json, NonEmptyText, OptText, Text, Usize, I8, U32, U64, U8};
use Shape::{Buf, Multi, Void};

/// What an export returns, as `dispatch.describe` reports it.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Ret {
    /// `char *` from `response()`, passed through verbatim.
    Envelope,
    /// `char *` holding a bare string, wrapped as `{ok:true,value:"..."}`; null is `{ok:false,error:"invalid"}`.
    Text,
    /// `int32_t` wrapped as `{ok:true,value:n}`; -1 is `{ok:false,error:"invalid"}`.
    I32,
    /// Nothing: `{ok:true,value:null}`.
    Void,
}

impl Ret {
    pub(crate) const fn as_str(self) -> &'static str {
        match self {
            Ret::Envelope => "envelope",
            Ret::Text => "text",
            Ret::I32 => "i32",
            Ret::Void => "void",
        }
    }
}

/// When an export runs as a job.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Job {
    Never,
    Allowed,
    Required,
    /// `account`: allowed, and required for the operations that block on a person or a stream (`google_login`, `chat`).
    Account,
}

/// How `job.cancel` stops a running job of an export.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Cancel {
    None,
    /// `account_chat_cancel {request_id}`.
    Chat,
    /// `ai_skin_cancel {request_id}`.
    AiSkin,
    /// `voice_local_model_cancel {id}`.
    VoiceModel,
    /// `resource_pack_cancel(pack)`.
    ResourcePack,
    /// `local_translation_cancel(request_id)`.
    LocalTranslation,
    /// `account` with `action:{operation:"google_cancel"}`, only for a `google_login` job.
    AccountGoogleLogin,
}

pub(crate) struct Row {
    pub(crate) name: &'static str,
    pub(crate) shape: Shape,
    pub(crate) args: &'static [(&'static str, Kind)],
    pub(crate) ret: Ret,
    pub(crate) job: Job,
    pub(crate) cancel: Cancel,
    pub(crate) store: bool,
    pub(crate) writes_preferences: bool,
    /// `job.start` fills a missing `request_id`.
    pub(crate) request_id: bool,
    pub(crate) call: fn(&Args, Option<&JobCtx>) -> Raw,
}

// ---- builtin table ----
#[rustfmt::skip]
pub(crate) static TABLE: &[Row] = &[
    Row { name: "account", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Account, cancel: Cancel::AccountGoogleLogin, store: true, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::account::msime_client_account(a.ptr(0), a.size(0)) }) },
    Row { name: "account_access_token", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_account_access_token(a.ptr(0), a.size(0)) }) },
    Row { name: "account_chat_cancel", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::chat_stream::msime_client_account_chat_cancel(a.ptr(0), a.size(0)) }) },
    Row { name: "account_chat_stream", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::Chat, store: false, writes_preferences: false, request_id: true, call: |a, j| Raw::Envelope(unsafe { crate::ffi::chat_stream::msime_client_account_chat_stream(a.ptr(0), a.size(0), builtin::chat_delta(j), builtin::context(j)) }) },
    Row { name: "account_cloud_clipboard", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_account_cloud_clipboard(a.ptr(0), a.size(0)) }) },
    Row { name: "account_gloss", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_account_gloss(a.ptr(0), a.size(0)) }) },
    Row { name: "account_harmony_settings_apply", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::harmony_settings::msime_client_account_harmony_settings_apply(a.ptr(0), a.size(0)) }) },
    Row { name: "account_harmony_settings_export", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::harmony_settings::msime_client_account_harmony_settings_export(a.ptr(0), a.size(0)) }) },
    Row { name: "account_ios_settings_apply", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::ios_settings::msime_client_account_ios_settings_apply(a.ptr(0), a.size(0)) }) },
    Row { name: "account_ios_settings_export", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::ios_settings::msime_client_account_ios_settings_export(a.ptr(0), a.size(0)) }) },
    Row { name: "account_name", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::account::msime_client_account_name(a.ptr(0), a.size(0)) }) },
    Row { name: "account_settings_apply", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_account_settings_apply(a.ptr(0), a.size(0)) }) },
    Row { name: "account_settings_export", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_account_settings_export(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_endpoint_check", shape: Buf, args: &[("endpoint", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_ai_endpoint_check(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_http_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_ai_http_request(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_models", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_ai_models(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_provider_catalog", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::credentials::msime_client_ai_provider_catalog()) },
    Row { name: "ai_provider_update", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_ai_provider_update(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_skin_cancel", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::ai_skin::msime_client_ai_skin_cancel(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_skin_generate", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::AiSkin, store: true, writes_preferences: false, request_id: true, call: |a, j| Raw::Envelope(unsafe { crate::ffi::ai_skin::msime_client_ai_skin_generate(a.ptr(0), a.size(0), builtin::ai_skin_progress(j), builtin::context(j)) }) },
    Row { name: "ai_skin_job", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::ai_skin::msime_client_ai_skin_job(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_skin_plan", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_ai_skin_plan(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_test", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_ai_test(a.ptr(0), a.size(0)) }) },
    Row { name: "ai_translation_http_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_ai_translation_http_request(a.ptr(0), a.size(0)) }) },
    Row { name: "aliyun_translation", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::aliyun_translation::msime_client_aliyun_translation(a.ptr(0), a.size(0)) }) },
    Row { name: "app_theme_catalog", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::host::msime_client_app_theme_catalog()) },
    Row { name: "candidate_color_update", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::candidate_colors::msime_client_candidate_color_update(a.ptr(0), a.size(0)) }) },
    Row { name: "candidate_gloss_request", shape: Multi, args: &[("request", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_candidate_gloss_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "candidate_skin_editor", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_candidate_skin_editor(a.ptr(0), a.size(0)) }) },
    Row { name: "capture_clipboard_history", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_capture_clipboard_history(a.ptr(0), a.size(0)) }) },
    Row { name: "check_toggle_hotkey", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_check_toggle_hotkey(a.ptr(0), a.size(0)) }) },
    Row { name: "client_agent", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::account::msime_client_client_agent(a.ptr(0), a.size(0)) }) },
    Row { name: "cloud_clipboard_e2e", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_cloud_clipboard_e2e(a.ptr(0), a.size(0)) }) },
    #[cfg(unix)] Row { name: "cloud_clipboard_provider_request", shape: Multi, args: &[("request", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_cloud_clipboard_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "cloud_clipboard_source", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_cloud_clipboard_source(a.ptr(0), a.size(0)) }) },
    Row { name: "cloud_clipboard_webdav_probe", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_cloud_clipboard_webdav_probe(a.ptr(0), a.size(0)) }) },
    Row { name: "cloud_dictionary", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::cloud_dictionary::msime_client_cloud_dictionary(a.ptr(0), a.size(0)) }) },
    #[cfg(unix)] Row { name: "cloud_dictionary_provider_request", shape: Multi, args: &[("request", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_cloud_dictionary_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "cloud_request_url", shape: Buf, args: &[("query", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_cloud_request_url(a.ptr(0), a.size(0)) }) },
    Row { name: "cloud_sync", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::cloud_sync::msime_client_cloud_sync(a.ptr(0), a.size(0)) }) },
    Row { name: "common_phrases", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_common_phrases(a.ptr(0), a.size(0)) }) },
    Row { name: "community", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: true, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::community::msime_client_community(a.ptr(0), a.size(0)) }) },
    Row { name: "community_moderation", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::moderation::msime_client_community_moderation(a.ptr(0), a.size(0)) }) },
    Row { name: "community_resource_library", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_community_resource_library(a.ptr(0), a.size(0)) }) },
    Row { name: "community_skin_install", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_community_skin_install(a.ptr(0), a.size(0)) }) },
    Row { name: "convert_to_traditional", shape: Multi, args: &[("text", Text), ("variant", U32)], ret: Ret::Text, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Text(unsafe { crate::ffi::host::msime_client_convert_to_traditional(a.ptr(0), a.size(0), a.u32(1)) }) },
    Row { name: "cross_commit_spacing", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::spacing::msime_client_cross_commit_spacing(a.ptr(0), a.size(0)) }) },
    Row { name: "custom_skin_library", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_custom_skin_library(a.ptr(0), a.size(0)) }) },
    Row { name: "custom_translation_http_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_custom_translation_http_request(a.ptr(0), a.size(0)) }) },
    Row { name: "custom_translation_plan", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_custom_translation_plan(a.ptr(0), a.size(0)) }) },
    Row { name: "default_preferences", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::host::msime_client_default_preferences()) },
    Row { name: "desktop_clipboard_history", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_desktop_clipboard_history(a.ptr(0), a.size(0)) }) },
    Row { name: "diagnostic_bundle", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_diagnostic_bundle(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_dictionary(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary_collections", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_dictionary_collections(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary_hans_entries", shape: Multi, args: &[("text", Text), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_dictionary_hans_entries(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "dictionary_import_entries", shape: Multi, args: &[("request", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_dictionary_import_entries(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "dictionary_manifest", shape: Buf, args: &[("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_dictionary_manifest(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary_scel_text", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_dictionary_scel_text(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary_sync", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::dictionary_sync::msime_client_dictionary_sync(a.ptr(0), a.size(0)) }) },
    Row { name: "dictionary_validate", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_dictionary_validate(a.ptr(0), a.size(0)) }) },
    Row { name: "doubao_auth_headers", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::doubao_auth::msime_client_doubao_auth_headers(a.ptr(0), a.size(0)) }) },
    Row { name: "emoji_catalog_request", shape: Multi, args: &[("query", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_emoji_catalog_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    #[cfg(unix)] Row { name: "emoji_provider_request", shape: Multi, args: &[("query", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_emoji_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "english_completions_request", shape: Multi, args: &[("request", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_english_completions_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "ensure_anonymous_account", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_ensure_anonymous_account(a.ptr(0), a.size(0)) }) },
    Row { name: "ensure_anonymous_account_with_agent", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::account::msime_client_ensure_anonymous_account_with_agent(a.ptr(0), a.size(0)) }) },
    Row { name: "export_settings", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_export_settings(a.ptr(0), a.size(0)) }) },
    Row { name: "format_translation_gloss", shape: Buf, args: &[("text", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_format_translation_gloss(a.ptr(0), a.size(0)) }) },
    Row { name: "gloss_breakdown_request", shape: Multi, args: &[("request", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_gloss_breakdown_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    #[cfg(not(target_os = "android"))] Row { name: "handwriting", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::handwriting::msime_client_handwriting(a.ptr(0), a.size(0)) }) },
    #[cfg(unix)] Row { name: "handwriting_local_request", shape: Multi, args: &[("query", Json), ("model_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_handwriting_local_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    #[cfg(unix)] Row { name: "handwriting_provider_request", shape: Multi, args: &[("query", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_handwriting_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "helpcode_schemas", shape: Multi, args: &[("resources", Text), ("state_root", OptText)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_helpcode_schemas(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "host_capabilities", shape: Buf, args: &[("platform", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_host_capabilities(a.ptr(0), a.size(0)) }) },
    Row { name: "import_settings", shape: Multi, args: &[("directory", Text), ("expected_revision", U64), ("document", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_import_settings(a.ptr(0), a.size(0), a.u64(1), a.ptr(2), a.size(2)) }) },
    Row { name: "key_sound_pack", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::plugins::msime_client_key_sound_pack(a.ptr(0), a.size(0)) }) },
    Row { name: "keyboard_skin_design", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_keyboard_skin_design(a.ptr(0), a.size(0)) }) },
    Row { name: "keyboard_skin_trial", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_keyboard_skin_trial(a.ptr(0), a.size(0)) }) },
    Row { name: "language_cycle", shape: Multi, args: &[("enabled", Bool), ("mode", U8), ("scheme", U8), ("last_chinese_scheme", I8), ("has_composition", Bool)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(crate::ffi::input::msime_client_language_cycle(a.bool(0), a.u8(1), a.u8(2), a.i8(3), a.bool(4))) },
    Row { name: "learned_translation_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_learned_translation_request(a.ptr(0), a.size(0)) }) },
    Row { name: "list_font_families", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::host::msime_client_list_font_families()) },
    Row { name: "load_clipboard_history", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_load_clipboard_history(a.ptr(0), a.size(0)) }) },
    Row { name: "load_preferences", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_load_preferences(a.ptr(0), a.size(0)) }) },
    Row { name: "local_translation", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::LocalTranslation, store: false, writes_preferences: false, request_id: true, call: |a, _| Raw::Envelope(unsafe { crate::ffi::local_translation::msime_client_local_translation(a.ptr(0), a.size(0)) }) },
    Row { name: "local_translation_batch", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::LocalTranslation, store: false, writes_preferences: false, request_id: true, call: |a, _| Raw::Envelope(unsafe { crate::ffi::local_translation::msime_client_local_translation_batch(a.ptr(0), a.size(0)) }) },
    Row { name: "local_translation_cancel", shape: Buf, args: &[("request_id", NonEmptyText)], ret: Ret::Void, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| { unsafe { crate::ffi::local_translation::msime_client_local_translation_cancel(a.ptr(0), a.size(0)) }; Raw::Void } },
    Row { name: "local_translation_catalog", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::local_translation::msime_client_local_translation_catalog()) },
    Row { name: "local_translation_query", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::LocalTranslation, store: false, writes_preferences: false, request_id: true, call: |a, _| Raw::Envelope(unsafe { crate::ffi::local_translation::msime_client_local_translation_query(a.ptr(0), a.size(0)) }) },
    Row { name: "local_translation_settings", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::local_translation::msime_client_local_translation_settings(a.ptr(0), a.size(0)) }) },
    Row { name: "markdown_to_html", shape: Buf, args: &[("text", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_markdown_to_html(a.ptr(0), a.size(0)) }) },
    Row { name: "mcp_install", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::mcp::msime_client_mcp_install(a.ptr(0), a.size(0)) }) },
    Row { name: "mcp_status", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::mcp::msime_client_mcp_status(a.ptr(0), a.size(0)) }) },
    Row { name: "migrate_android_key_layout", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_migrate_android_key_layout(a.ptr(0), a.size(0)) }) },
    Row { name: "mobile_clipboard_history", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_mobile_clipboard_history(a.ptr(0), a.size(0)) }) },
    Row { name: "mobile_voice_configuration", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_mobile_voice_configuration(a.ptr(0), a.size(0)) }) },
    Row { name: "mobile_voice_policy", shape: Multi, args: &[("provider", Text), ("auth_mode", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_mobile_voice_policy(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "mobile_voice_polish_status", shape: Multi, args: &[("enabled", Bool), ("configured", Bool), ("has_token", Bool)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(crate::ffi::voice::msime_client_mobile_voice_polish_status(a.bool(0), a.bool(1), a.bool(2))) },
    Row { name: "mobile_voice_status", shape: Multi, args: &[("provider", Text), ("resolved", Bool), ("platform_available", Bool), ("model_ready", Bool), ("runtime_ready", Bool)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_mobile_voice_status(a.ptr(0), a.size(0), a.bool(1), a.bool(2), a.bool(3), a.bool(4)) }) },
    Row { name: "music_pack", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::plugins::msime_client_music_pack(a.ptr(0), a.size(0)) }) },
    Row { name: "nine_key_shuangpin_layout", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_nine_key_shuangpin_layout(a.ptr(0), a.size(0)) }) },
    Row { name: "niutrans_translation_http_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_niutrans_translation_http_request(a.ptr(0), a.size(0)) }) },
    Row { name: "notice_dismiss", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_notice_dismiss(a.ptr(0), a.size(0)) }) },
    Row { name: "notices", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_notices(a.ptr(0), a.size(0)) }) },
    #[cfg(unix)] Row { name: "online_provider_request", shape: Multi, args: &[("query", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_online_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "parse_ai_response", shape: Multi, args: &[("body", Text), ("limit", U8)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_parse_ai_response(a.ptr(0), a.size(0), a.u8(1)) }) },
    Row { name: "parse_ai_translation_response", shape: Buf, args: &[("body", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_parse_ai_translation_response(a.ptr(0), a.size(0)) }) },
    Row { name: "parse_custom_translation_response", shape: Buf, args: &[("body", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_parse_custom_translation_response(a.ptr(0), a.size(0)) }) },
    Row { name: "parse_niutrans_translation_response", shape: Buf, args: &[("body", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_parse_niutrans_translation_response(a.ptr(0), a.size(0)) }) },
    Row { name: "parse_surface_route", shape: Buf, args: &[("value", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_parse_surface_route(a.ptr(0), a.size(0)) }) },
    Row { name: "parse_tencent_translation_response", shape: Multi, args: &[("body", Text), ("expected", Usize)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_parse_tencent_translation_response(a.ptr(0), a.size(0), a.usize(1)) }) },
    Row { name: "personal_dictionary_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_personal_dictionary_request(a.ptr(0), a.size(0)) }) },
    Row { name: "personal_dictionary_sync", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_personal_dictionary_sync(a.ptr(0), a.size(0)) }) },
    Row { name: "personal_wordbook_add", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_personal_wordbook_add(a.ptr(0), a.size(0)) }) },
    Row { name: "personal_wordbook_drain", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_personal_wordbook_drain(a.ptr(0), a.size(0)) }) },
    Row { name: "personal_wordbook_merge", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_personal_wordbook_merge(a.ptr(0), a.size(0)) }) },
    Row { name: "plugins", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::plugins::msime_client_plugins(a.ptr(0), a.size(0)) }) },
    Row { name: "pronunciation_request", shape: Multi, args: &[("request", Json), ("resources", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_pronunciation_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "read_aloud_text", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_read_aloud_text(a.ptr(0), a.size(0)) }) },
    Row { name: "recover_preferences", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_recover_preferences(a.ptr(0), a.size(0)) }) },
    Row { name: "relay_cloud_clipboard", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_relay_cloud_clipboard(a.ptr(0), a.size(0)) }) },
    Row { name: "relay_cloud_clipboard_exchange", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_relay_cloud_clipboard_exchange(a.ptr(0), a.size(0)) }) },
    Row { name: "remove_clipboard_history", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_remove_clipboard_history(a.ptr(0), a.size(0)) }) },
    Row { name: "repair_preferences", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_repair_preferences(a.ptr(0), a.size(0)) }) },
    Row { name: "resolve_app_theme", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_resolve_app_theme(a.ptr(0), a.size(0)) }) },
    Row { name: "resolve_font_families", shape: Buf, args: &[("value", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_resolve_font_families(a.ptr(0), a.size(0)) }) },
    Row { name: "resolve_theme", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_resolve_theme(a.ptr(0), a.size(0)) }) },
    Row { name: "resource_pack_adopt", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_adopt(a.ptr(0), a.size(0)) }) },
    Row { name: "resource_pack_cancel", shape: Buf, args: &[("pack", NonEmptyText)], ret: Ret::Void, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| { unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_cancel(a.ptr(0), a.size(0)) }; Raw::Void } },
    Row { name: "resource_pack_check_grammar_updates", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_check_grammar_updates(a.ptr(0), a.size(0)) }) },
    Row { name: "resource_pack_install", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::ResourcePack, store: false, writes_preferences: false, request_id: false, call: |a, j| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_install(a.ptr(0), a.size(0), builtin::resource_pack_progress(j), builtin::context(j)) }) },
    Row { name: "resource_pack_remove", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_remove(a.ptr(0), a.size(0)) }) },
    Row { name: "resource_pack_verify", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_pack_verify(a.ptr(0), a.size(0)) }) },
    Row { name: "resource_packs", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::pack_downloads::msime_client_resource_packs(a.ptr(0), a.size(0)) }) },
    Row { name: "restore_default_preferences", shape: Multi, args: &[("directory", Text), ("expected_revision", U64)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_restore_default_preferences(a.ptr(0), a.size(0), a.u64(1)) }) },
    Row { name: "save_preferences", shape: Multi, args: &[("directory", Text), ("expected_revision", U64), ("snapshot", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: true, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_save_preferences(a.ptr(0), a.size(0), a.u64(1), a.ptr(2), a.size(2)) }) },
    Row { name: "settings_dictionary", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary::msime_client_settings_dictionary(a.ptr(0), a.size(0)) }) },
    Row { name: "shuangpin_key_hints", shape: Buf, args: &[("profile", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_shuangpin_key_hints(a.ptr(0), a.size(0)) }) },
    Row { name: "shuangpin_zero_initials", shape: Buf, args: &[("profile", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_shuangpin_zero_initials(a.ptr(0), a.size(0)) }) },
    Row { name: "simplified_to_traditional", shape: Buf, args: &[("text", Text)], ret: Ret::Text, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Text(unsafe { crate::ffi::host::msime_client_simplified_to_traditional(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_catalog", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_catalog(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_delete", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_delete(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_import", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_import(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_package", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_package(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_resource", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_resource(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_toolbar_image_layout", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_toolbar_image_layout(a.ptr(0), a.size(0)) }) },
    Row { name: "skin_toolbar_stylesheet", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_skin_toolbar_stylesheet(a.ptr(0), a.size(0)) }) },
    Row { name: "snapshot_inspect", shape: Buf, args: &[("path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary_snapshot::msime_client_snapshot_inspect(a.ptr(0), a.size(0)) }) },
    Row { name: "snapshot_queue", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary_snapshot::msime_client_snapshot_queue(a.ptr(0), a.size(0)) }) },
    Row { name: "snapshot_restore", shape: Multi, args: &[("request", Json), ("path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary_snapshot::msime_client_snapshot_restore(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "snapshot_version", shape: Buf, args: &[("options", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::dictionary_snapshot::msime_client_snapshot_version(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_begin", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_begin(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_clear", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_clear(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_consent", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_consent(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_end", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_end(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_flush", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_flush(a.ptr(0), a.size(0)) }) },
    Row { name: "telemetry_record_crash", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_telemetry_record_crash(a.ptr(0), a.size(0)) }) },
    Row { name: "tencent_translation_http_request", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_tencent_translation_http_request(a.ptr(0), a.size(0)) }) },
    Row { name: "test_api_credential", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_test_api_credential(a.ptr(0), a.size(0)) }) },
    Row { name: "test_voice_credential", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_test_voice_credential(a.ptr(0), a.size(0)) }) },
    Row { name: "text_trackpad_options", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::host::msime_client_text_trackpad_options()) },
    Row { name: "theme_catalog", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::host::msime_client_theme_catalog()) },
    Row { name: "toggle_hotkey_chords", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_toggle_hotkey_chords(a.ptr(0), a.size(0)) }) },
    Row { name: "touch_quick_symbols", shape: Buf, args: &[("value", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_touch_quick_symbols(a.ptr(0), a.size(0)) }) },
    Row { name: "translation_endpoint_issue", shape: Buf, args: &[("endpoint", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::credentials::msime_client_translation_endpoint_issue(a.ptr(0), a.size(0)) }) },
    Row { name: "translation_gloss_save", shape: Multi, args: &[("request", Json), ("user_data", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::translation::msime_client_translation_gloss_save(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    #[cfg(unix)] Row { name: "translation_provider_request", shape: Multi, args: &[("query", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::providers::msime_client_translation_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "try_load_preferences", shape: Buf, args: &[("directory", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_try_load_preferences(a.ptr(0), a.size(0)) }) },
    Row { name: "typing_statistics", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_typing_statistics(a.ptr(0), a.size(0)) }) },
    Row { name: "typing_statistics_enabled", shape: Buf, args: &[("directory", Text)], ret: Ret::I32, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Count(unsafe { crate::ffi::host::msime_client_typing_statistics_enabled(a.ptr(0), a.size(0)) }) },
    Row { name: "update_background_check", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_update_background_check(a.ptr(0), a.size(0)) }) },
    Row { name: "update_check", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Allowed, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_update_check(a.ptr(0), a.size(0)) }) },
    Row { name: "update_pending", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::reporting::msime_client_update_pending(a.ptr(0), a.size(0)) }) },
    Row { name: "user_words_mirror", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::user_words::msime_client_user_words_mirror(a.ptr(0), a.size(0)) }) },
    Row { name: "vocabulary_due_count", shape: Buf, args: &[("request", Json)], ret: Ret::I32, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Count(unsafe { crate::ffi::host::msime_client_vocabulary_due_count(a.ptr(0), a.size(0)) }) },
    Row { name: "vocabulary_review", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::host::msime_client_vocabulary_review(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_capture_devices", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::session::msime_client_voice_capture_devices()) },
    Row { name: "voice_credential_issue", shape: Multi, args: &[("provider", Text), ("value", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_credential_issue(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    Row { name: "voice_endpoint_issue", shape: Multi, args: &[("endpoint", Text), ("websocket", Bool)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_endpoint_issue(a.ptr(0), a.size(0), a.bool(1)) }) },
    Row { name: "voice_hotword_correct", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_hotword_correct(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_hotwords", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_hotwords(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_local_model_cancel", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_local_model_cancel(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_local_model_install", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Required, cancel: Cancel::VoiceModel, store: false, writes_preferences: false, request_id: false, call: |a, j| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_local_model_install(a.ptr(0), a.size(0), builtin::voice_model_progress(j), builtin::context(j)) }) },
    Row { name: "voice_local_model_remove", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_local_model_remove(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_local_models", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_local_models(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_model_setting_check", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_model_setting_check(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_normalize_numbers", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_normalize_numbers(a.ptr(0), a.size(0)) }) },
    #[cfg(unix)] Row { name: "voice_provider_cancel", shape: Multi, args: &[("socket_path", Text), ("generation", U64)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_provider_cancel(a.ptr(0), a.size(0), a.u64(1)) }) },
    Row { name: "voice_provider_catalog", shape: Void, args: &[], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |_, _| Raw::Envelope(crate::ffi::voice::msime_client_voice_provider_catalog()) },
    #[cfg(unix)] Row { name: "voice_provider_request", shape: Multi, args: &[("query", Json), ("socket_path", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_provider_request(a.ptr(0), a.size(0), a.ptr(1), a.size(1)) }) },
    #[cfg(unix)] Row { name: "voice_provider_stop", shape: Multi, args: &[("socket_path", Text), ("generation", U64)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_provider_stop(a.ptr(0), a.size(0), a.u64(1)) }) },
    Row { name: "voice_provider_update", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_provider_update(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_punctuation", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_punctuation(a.ptr(0), a.size(0)) }) },
    Row { name: "voice_websocket_endpoint", shape: Buf, args: &[("endpoint", Text)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::voice::msime_client_voice_websocket_endpoint(a.ptr(0), a.size(0)) }) },
    #[cfg(windows)] Row { name: "windows_handwriting", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::windows_handwriting::msime_client_windows_handwriting(a.ptr(0), a.size(0)) }) },
    Row { name: "world_clock", shape: Buf, args: &[("request", Json)], ret: Ret::Envelope, job: Job::Never, cancel: Cancel::None, store: false, writes_preferences: false, request_id: false, call: |a, _| Raw::Envelope(unsafe { crate::ffi::android_data::msime_client_world_clock(a.ptr(0), a.size(0)) }) },
];
// ---- end builtin table ----

/// Exports whose first parameter is a session handle (`uint64_t handle` or `session`). Sessions are thread-confined (`SESSIONS` is a thread_local), and a dispatcher call may run on any thread, so none of them is reachable. The four handle-first exports also listed under [`PROCESS_EXPORTS`] are not repeated here.
pub(crate) const SESSION_EXPORTS: &[&str] = &[
    "ai_request_for_query",
    "all_candidates",
    "apply_cloud_response",
    "apply_online_candidate",
    "apply_online_candidates",
    "apply_translations",
    "balance_paired_punctuation_after_auto_close",
    "candidate_range",
    "character",
    "choose_nine_key_spelling",
    "clear_candidate_position",
    "clear_online_candidates",
    "command",
    "commit_sound",
    "destroy",
    "english_completions",
    "fix_candidate_position",
    "focus",
    "glide",
    "grid_helpcode",
    "grid_key",
    "key",
    "key_sound",
    "music_set_active",
    "online_query",
    "pin_candidate",
    "poll_settled_rerank",
    "punctuation",
    "punctuation_ascii",
    "punctuation_with_context",
    "remove_candidate",
    "rerank_settled",
    "reset_cache",
    "resolve_online_candidates",
    "select",
    "select_any_candidate",
    "select_edge",
    "set_active",
    "set_ai_credential",
    "set_candidate_page_size",
    "set_caps_lock",
    "set_character_width",
    "set_chinese_punctuation",
    "set_display_page",
    "set_english_mode",
    "set_field_traits",
    "set_key_geometry",
    "set_key_grid",
    "set_lifecycle",
    "set_multilingual_output",
    "set_nine_key_filter",
    "set_nine_key_mode",
    "set_paired_punctuation",
    "set_private_session",
    "set_punctuation_lock",
    "smart_punctuation_arm",
    "smart_punctuation_decide",
    "start_settled_rerank",
    "touch_character",
    "translation_query",
    "typing_effect",
    "typing_effect_settings",
    "update_preferences",
    "view",
    "voice_apply",
    "voice_cancel",
    "voice_start",
];

/// Exports taking function pointers that no job adapts. The four that a job does adapt (`account_chat_stream`, `ai_skin_generate`, `voice_local_model_install`, `resource_pack_install`) are rows above.
pub(crate) const CALLBACK_EXPORTS: &[&str] = &[
    "voice_provider_stream",
    "voice_provider_stream_events",
    "voice_provider_stream_feedback",
    "voice_provider_stream_feedback_cancelled",
    "skin_image_decode",
    "skin_animation_decode",
];

/// Process-wide or IME-only exports: the single diagnostic sink, script enabling, cache release, the dictionary sync daemon, host preparation, session creation, the snapshot and session store lifecycles, Windows voice sessions, Doubao frame encoding, voice capture, the reply-failed checks, the Google loopback, `string_free`, `abi_version` (`dispatch.describe` reports it) and `call` itself.
pub(crate) const PROCESS_EXPORTS: &[&str] = &[
    "set_diagnostic_sink",
    "scripts_enable",
    "release_process_cache",
    "release_gloss_caches",
    "local_translation_shutdown",
    "dictionary_sync_start",
    "dictionary_sync_stop",
    "flush_all",
    "prepare_host",
    "refresh_host",
    "refresh_host_from",
    "create",
    "prepare_session",
    "snapshot_prepare",
    "snapshot_discard",
    "snapshot_activate",
    "snapshot_activate_with_publisher",
    "snapshot_publish_staged",
    "session_store_register",
    "session_store_unregister",
    "windows_voice_session_create",
    "windows_voice_session_control",
    "windows_voice_session_recognize",
    "doubao_start_frame",
    "doubao_audio_frame",
    "voice_capture",
    "ai_translation_reply_failed",
    "custom_translation_reply_failed",
    "niutrans_translation_reply_failed",
    "google_loopback",
    "string_free",
    "abi_version",
    "call",
];

/// Exports whose input is binary rather than text or JSON. `doubao_decode_frame` decodes a raw WebSocket frame, which neither a JSON value nor a JSON string can carry byte for byte.
pub(crate) const BINARY_EXPORTS: &[&str] = &["doubao_decode_frame"];

/// Every excluded list, for the dispatcher and the parity test.
pub(crate) const EXCLUDED_LISTS: [&[&str]; 4] = [
    SESSION_EXPORTS,
    CALLBACK_EXPORTS,
    PROCESS_EXPORTS,
    BINARY_EXPORTS,
];

/// Whether `name` is an export the dispatcher deliberately does not adapt.
pub(crate) fn is_excluded(name: &str) -> bool {
    EXCLUDED_LISTS.iter().any(|list| list.contains(&name))
}

fn nonempty_str<'a>(params: &'a Value, key: &str) -> Option<&'a str> {
    params.get(key)?.as_str().filter(|value| !value.is_empty())
}

/// `params.action.operation` of an `account` request (`ffi/account.rs`: the operation sits in the nested `action` object).
fn account_operation(params: &Value) -> Option<&str> {
    params.get("action")?.get("operation")?.as_str()
}

/// `account` operations that only run as a job: the Google loopback login waits for a person in a browser, and chat waits for a model.
pub(crate) fn account_requires_job(params: &Value) -> bool {
    matches!(account_operation(params), Some("google_login" | "chat"))
}

/// The one `account` operation that writes the shared preferences.
pub(crate) fn account_writes_preferences(params: &Value) -> bool {
    account_operation(params) == Some("preferences_apply")
}

pub(crate) fn cancel_chat(params: &Value) -> Option<CancelAction> {
    nonempty_str(params, "request_id").map(|id| CancelAction {
        method: "account_chat_cancel",
        params: json!({"request_id": id}),
        ack: CancelAck::Remembered,
    })
}

pub(crate) fn cancel_ai_skin(params: &Value) -> Option<CancelAction> {
    nonempty_str(params, "request_id").map(|id| CancelAction {
        method: "ai_skin_cancel",
        params: json!({"request_id": id}),
        ack: CancelAck::Remembered,
    })
}

/// `voice_local_model_cancel` takes `{id}` (h:710); an empty request would cancel every install, so a job without an id has no cancel.
pub(crate) fn cancel_voice_model(params: &Value) -> Option<CancelAction> {
    nonempty_str(params, "id").map(|id| CancelAction {
        method: "voice_local_model_cancel",
        params: json!({"id": id}),
        ack: CancelAck::Repeated,
    })
}

/// `resource_pack_cancel` takes the raw pack id; an empty one cancels every install (h:755), so a job without a pack has no cancel.
pub(crate) fn cancel_resource_pack(params: &Value) -> Option<CancelAction> {
    nonempty_str(params, "pack").map(|pack| CancelAction {
        method: "resource_pack_cancel",
        params: Value::String(pack.to_owned()),
        ack: CancelAck::Repeated,
    })
}

/// `local_translation_cancel` takes the raw request id; an empty one cancels everything and unloads the model (h:747), so a job without an id has no cancel.
pub(crate) fn cancel_local_translation(params: &Value) -> Option<CancelAction> {
    nonempty_str(params, "request_id").map(|id| CancelAction {
        method: "local_translation_cancel",
        params: Value::String(id.to_owned()),
        ack: CancelAck::Unconfirmed,
    })
}

/// A Google loopback login is cancelled by `account` with `google_cancel` on the same session. Sessions are keyed by `(directory, client_agent)` (`ffi/account.rs`, `SessionKey`), so everything that picks the session is copied from the job's params and only the action changes.
pub(crate) fn cancel_account_google_login(params: &Value) -> Option<CancelAction> {
    if account_operation(params) != Some("google_login") {
        return None;
    }
    let mut request = Map::new();
    for key in [
        "directory",
        "session_store",
        "legacy_directory",
        "client_agent",
    ] {
        if let Some(value) = params.get(key) {
            request.insert(key.to_owned(), value.clone());
        }
    }
    request.insert("action".into(), json!({"operation": "google_cancel"}));
    Some(CancelAction {
        method: "account",
        params: Value::Object(request),
        ack: CancelAck::Unconfirmed,
    })
}

impl Cancel {
    /// The method a cancel calls and the function that builds its params.
    fn plan(self) -> Option<(&'static str, super::CancelFn)> {
        match self {
            Cancel::None => None,
            Cancel::Chat => Some(("account_chat_cancel", cancel_chat)),
            Cancel::AiSkin => Some(("ai_skin_cancel", cancel_ai_skin)),
            Cancel::VoiceModel => Some(("voice_local_model_cancel", cancel_voice_model)),
            Cancel::ResourcePack => Some(("resource_pack_cancel", cancel_resource_pack)),
            Cancel::LocalTranslation => {
                Some(("local_translation_cancel", cancel_local_translation))
            }
            Cancel::AccountGoogleLogin => Some(("account", cancel_account_google_login)),
        }
    }
}

/// Register every row of [`TABLE`] compiled into this target as an `Origin::Builtin` method.
pub(crate) fn register_builtins() {
    for row in TABLE {
        let mut flags = match row.job {
            Job::Never => Flags::NONE,
            Job::Allowed | Job::Account => Flags::JOB_ALLOWED,
            Job::Required => Flags::JOB_REQUIRED,
        };
        if row.store {
            flags = flags | Flags::ACCEPTS_STORE;
        }
        if row.writes_preferences {
            flags = flags | Flags::WRITES_PREFERENCES;
        }
        let mut method = Method::new(row.name, Origin::Builtin, flags, move |request| {
            builtin::invoke(row, request.params, request.job)
        });
        method.shape = row.shape;
        method.args = row
            .args
            .iter()
            .map(|&(name, kind)| super::Arg::new(name, kind.enc()))
            .collect();
        method.ret = row.ret.as_str();
        if let Some((target, cancel)) = row.cancel.plan() {
            method = method.with_cancel(target, cancel);
        }
        if row.job == Job::Account {
            method = method
                .with_job_rule(account_requires_job)
                .with_writes_rule(account_writes_preferences);
        }
        if row.request_id {
            method = method.with_request_id();
        }
        register(method);
    }
}
