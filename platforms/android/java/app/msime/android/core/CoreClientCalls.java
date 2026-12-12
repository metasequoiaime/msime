package app.msime.android.core;

import android.content.Context;
import java.io.IOException;

/** 主进程把已迁移的无状态方法交给 Go Core，连接失败时由调用方决定旧路径回退。 */
public final class CoreClientCalls {
    private CoreClientCalls() {}

    public static String call(Context context, String method, String params) throws IOException {
        try (CoreClient client = CoreClient.connect(CoreSocketName.forPackage(context.getPackageName()))) {
            return client.call(method, params);
        }
    }

    /** 判断响应是否是 Core 已校验过的成功或失败 envelope，失败 envelope 也不能回退到旧宿主。 */
    public static boolean isEnvelope(String response) {
        try {
            CoreJson.ObjectValue value = CoreJson.object(response, true);
            String ok = value.fields.get("ok");
            return CoreJson.isTrue(ok) || CoreJson.isFalse(ok);
        } catch (RuntimeException | CoreClient.ProtocolException error) {
            return false;
        }
    }

    public static String hostCapabilities(Context context) throws IOException {
        return call(context, "host_capabilities", "\"android\"");
    }

    public static String translationEndpointIssue(Context context, String endpoint) throws IOException {
        return call(context, "translation_endpoint_issue", CoreJson.quote(endpoint == null ? "" : endpoint));
    }

    public static String aiEndpointCheck(Context context, String endpoint) throws IOException {
        return call(context, "ai_endpoint_check", CoreJson.quote(endpoint == null ? "" : endpoint));
    }

    public static String loadPreferences(Context context, String directory) throws IOException {
        return call(context, "load_preferences", CoreJson.quote(directory == null ? "" : directory));
    }

    public static String migrateAndroidKeyLayout(Context context, String request) throws IOException {
        return call(context, "migrate_android_key_layout", request == null ? "null" : request);
    }

    public static String defaultPreferences(Context context) throws IOException {
        return call(context, "default_preferences", null);
    }

    public static String restoreDefaultPreferences(Context context, String directory, long revision)
            throws IOException {
        return call(context, "restore_default_preferences", "{\"directory\":"
            + CoreJson.quote(directory == null ? "" : directory) + ",\"expected_revision\":" + revision + "}");
    }

    public static String resolveAppTheme(Context context, String theme, int month, boolean dark)
            throws IOException {
        return call(context, "resolve_app_theme", "{\"app_theme\":" + CoreJson.quote(theme == null ? "" : theme)
            + ",\"month\":" + month + ",\"dark\":" + dark + "}");
    }

    public static String savePreferences(Context context, String directory, long revision, String snapshot)
            throws IOException {
        String document = snapshot == null ? "null" : snapshot;
        return call(context, "save_preferences", "{\"directory\":"
            + CoreJson.quote(directory == null ? "" : directory)
            + ",\"expected_revision\":" + revision + ",\"snapshot\":" + document + "}");
    }

    public static String worldClock(Context context, String request) throws IOException {
        return call(context, "world_clock", request == null ? "null" : request);
    }

    public static String dictionaryHansEntries(Context context, String text, String resources)
            throws IOException {
        return call(context, "dictionary_hans_entries", "{\"text\":"
            + CoreJson.quote(text == null ? "" : text) + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public static String commonPhrases(Context context, String request) throws IOException {
        return call(context, "common_phrases", request == null ? "null" : request);
    }

    public static String nineKeyShuangpinLayout(Context context, String request) throws IOException {
        return call(context, "nine_key_shuangpin_layout", request == null ? "null" : request);
    }

    public static String readAloudText(Context context, String request) throws IOException {
        return call(context, "read_aloud_text", request == null ? "null" : request);
    }

    public static String personalWordbookAdd(Context context, String request) throws IOException {
        return call(context, "personal_wordbook_add", request == null ? "null" : request);
    }

    public static String typingStatistics(Context context, String request) throws IOException {
        return call(context, "typing_statistics", request == null ? "null" : request);
    }

    public static String typingStatisticsEnabled(Context context, String directory) throws IOException {
        return call(context, "typing_statistics_enabled", CoreJson.quote(directory == null ? "" : directory));
    }

    public static String personalDictionarySync(Context context, String request) throws IOException {
        return call(context, "personal_dictionary_sync", request == null ? "null" : request);
    }

    public static String shuangpinKeyHints(Context context, String profile) throws IOException {
        return call(context, "shuangpin_key_hints", CoreJson.quote(profile == null ? "" : profile));
    }

    public static String customTranslationHttpRequest(Context context, String request) throws IOException {
        return call(context, "custom_translation_http_request", request == null ? "null" : request);
    }

    public static String aiTranslationHttpRequest(Context context, String request) throws IOException {
        return call(context, "ai_translation_http_request", request == null ? "null" : request);
    }

    public static String niutransTranslationHttpRequest(Context context, String request) throws IOException {
        return call(context, "niutrans_translation_http_request", request == null ? "null" : request);
    }

    public static String aliyunTranslation(Context context, String request) throws IOException {
        return call(context, "aliyun_translation", request == null ? "null" : request);
    }

    public static String tencentTranslationHttpRequest(Context context, String request) throws IOException {
        return call(context, "tencent_translation_http_request", request == null ? "null" : request);
    }

    public static String parseCustomTranslationResponse(Context context, String body) throws IOException {
        return call(context, "parse_custom_translation_response", CoreJson.quote(body == null ? "" : body));
    }

    public static String parseNiuTransTranslationResponse(Context context, String body) throws IOException {
        return call(context, "parse_niutrans_translation_response", CoreJson.quote(body == null ? "" : body));
    }

    public static String parseAiTranslationResponse(Context context, String body) throws IOException {
        return call(context, "parse_ai_translation_response", CoreJson.quote(body == null ? "" : body));
    }

    public static String parseTencentTranslationResponse(Context context, String body, int expected)
            throws IOException {
        return call(context, "parse_tencent_translation_response", "{\"body\":"
            + CoreJson.quote(body == null ? "" : body) + ",\"expected\":" + expected + "}");
    }

    public static String telemetryBegin(Context context, String request) throws IOException {
        return call(context, "telemetry_begin", request == null ? "null" : request);
    }

    public static String telemetryClear(Context context, String request) throws IOException {
        return call(context, "telemetry_clear", request == null ? "null" : request);
    }

    public static String telemetryConsent(Context context, String request) throws IOException {
        return call(context, "telemetry_consent", request == null ? "null" : request);
    }

    public static String telemetryEnd(Context context, String request) throws IOException {
        return call(context, "telemetry_end", request == null ? "null" : request);
    }

    public static String telemetryFlush(Context context, String request) throws IOException {
        return call(context, "telemetry_flush", request == null ? "null" : request);
    }

    public static String telemetryRecordCrash(Context context, String request) throws IOException {
        return call(context, "telemetry_record_crash", request == null ? "null" : request);
    }

    public static String diagnosticBundle(Context context, String request) throws IOException {
        return call(context, "diagnostic_bundle", request == null ? "null" : request);
    }

    public static String voiceHotwords(Context context, String request) throws IOException {
        return call(context, "voice_hotwords", request == null ? "null" : request);
    }

    public static String resolveTheme(Context context, String request) throws IOException {
        return call(context, "resolve_theme", request == null ? "null" : request);
    }

    public static String themeCatalog(Context context) throws IOException {
        return call(context, "theme_catalog", null);
    }

    public static String convertToTraditional(Context context, String text, int variant) throws IOException {
        return call(context, "convert_to_traditional", "{\"text\":"
            + CoreJson.quote(text == null ? "" : text) + ",\"variant\":" + variant + "}");
    }

    public static String plugins(Context context, String request) throws IOException {
        return call(context, "plugins", request == null ? "null" : request);
    }

    public static String dictionaryCollections(Context context, String request) throws IOException {
        return call(context, "dictionary_collections", request == null ? "null" : request);
    }

    public static String dictionary(Context context, String request) throws IOException {
        return call(context, "dictionary", request == null ? "null" : request);
    }

    public static String personalDictionaryRequest(Context context, String request) throws IOException {
        return call(context, "personal_dictionary_request", request == null ? "null" : request);
    }

    public static String resourcePacks(Context context, String request) throws IOException {
        return call(context, "resource_packs", request == null ? "null" : request);
    }

    public static String resourcePackCancel(Context context, String pack) throws IOException {
        return call(context, "resource_pack_cancel", CoreJson.quote(pack == null ? "" : pack));
    }

    public static String snapshotQueue(Context context, String request) throws IOException {
        return call(context, "snapshot_queue", request == null ? "null" : request);
    }

    public static String resourcePackVerify(Context context, String request) throws IOException {
        return call(context, "resource_pack_verify", request == null ? "null" : request);
    }

    public static String resourcePackRemove(Context context, String request) throws IOException {
        return call(context, "resource_pack_remove", request == null ? "null" : request);
    }

    public static String resourcePackAdopt(Context context, String request) throws IOException {
        return call(context, "resource_pack_adopt", request == null ? "null" : request);
    }

    public static String voiceLocalModels(Context context, String request) throws IOException {
        return call(context, "voice_local_models", request == null ? "null" : request);
    }

    public static String voiceLocalModelCancel(Context context, String id) throws IOException {
        return call(context, "voice_local_model_cancel", CoreJson.quote(id == null ? "" : id));
    }

    public static String voiceLocalModelRemove(Context context, String request) throws IOException {
        return call(context, "voice_local_model_remove", request == null ? "null" : request);
    }

    public static String aiProviderCatalog(Context context) throws IOException {
        return call(context, "ai_provider_catalog", null);
    }

    public static String aiProviderUpdate(Context context, String request) throws IOException {
        return call(context, "ai_provider_update", request == null ? "null" : request);
    }

    public static String aiModels(Context context, String request) throws IOException {
        return call(context, "ai_models", request == null ? "null" : request);
    }

    public static String testVoiceCredential(Context context, String request) throws IOException {
        return call(context, "test_voice_credential", request == null ? "null" : request);
    }

    public static String testApiCredential(Context context, String request) throws IOException {
        return call(context, "test_api_credential", request == null ? "null" : request);
    }

    public static String cloudClipboardWebDavProbe(Context context, String request) throws IOException {
        return call(context, "cloud_clipboard_webdav_probe", request == null ? "null" : request);
    }

    public static String community(Context context, String request) throws IOException {
        return call(context, "community", request == null ? "null" : request);
    }

    public static String clientAgent(Context context, String request) throws IOException {
        return call(context, "client_agent", request == null ? "null" : request);
    }

    public static String accountName(Context context, String request) throws IOException {
        return call(context, "account_name", request == null ? "null" : request);
    }

    public static String accountSettingsExport(Context context, String request) throws IOException {
        return call(context, "account_settings_export", request == null ? "null" : request);
    }

    public static String accountSettingsApply(Context context, String request) throws IOException {
        return call(context, "account_settings_apply", request == null ? "null" : request);
    }

    public static String accountAccessToken(Context context, String request) throws IOException {
        return call(context, "account_access_token", request == null ? "null" : request);
    }

    public static String accountCloudClipboard(Context context, String request) throws IOException {
        return call(context, "account_cloud_clipboard", request == null ? "null" : request);
    }

    public static String accountGloss(Context context, String request) throws IOException {
        return call(context, "account_gloss", request == null ? "null" : request);
    }

    public static String relayCloudClipboard(Context context, String request) throws IOException {
        return call(context, "relay_cloud_clipboard", request == null ? "null" : request);
    }

    public static String relayCloudClipboardExchange(Context context, String request) throws IOException {
        return call(context, "relay_cloud_clipboard_exchange", request == null ? "null" : request);
    }

    public static String cloudSync(Context context, String request) throws IOException {
        return call(context, "cloud_sync", request == null ? "null" : request);
    }

    public static String cloudClipboardSource(Context context, String directory) throws IOException {
        return call(context, "cloud_clipboard_source", CoreJson.quote(directory == null ? "" : directory));
    }

    public static String candidateColorUpdate(Context context, String request) throws IOException {
        return call(context, "candidate_color_update", request == null ? "null" : request);
    }

    public static String skinPackage(Context context, String request) throws IOException {
        return call(context, "skin_package", request == null ? "null" : request);
    }

    public static String skinResource(Context context, String request) throws IOException {
        return call(context, "skin_resource", request == null ? "null" : request);
    }

    public static String keySoundPack(Context context, String request) throws IOException {
        return call(context, "key_sound_pack", request == null ? "null" : request);
    }

    public static String voiceProviderCatalog(Context context) throws IOException {
        return call(context, "voice_provider_catalog", null);
    }

    public static String voiceProviderUpdate(Context context, String request) throws IOException {
        return call(context, "voice_provider_update", request == null ? "null" : request);
    }

    public static String mobileVoiceConfiguration(Context context, String directory) throws IOException {
        return call(context, "mobile_voice_configuration", CoreJson.quote(directory == null ? "" : directory));
    }

    public static String mobileVoiceStatus(Context context, String provider, boolean resolved,
            boolean platformAvailable, boolean modelReady, boolean runtimeReady) throws IOException {
        return call(context, "mobile_voice_status", "{\"provider\":" + CoreJson.quote(provider == null ? "" : provider)
            + ",\"resolved\":" + resolved + ",\"platform_available\":" + platformAvailable
            + ",\"model_ready\":" + modelReady + ",\"runtime_ready\":" + runtimeReady + "}");
    }

    public static String mobileVoicePolishStatus(Context context, boolean enabled, boolean configured,
            boolean hasToken) throws IOException {
        return call(context, "mobile_voice_polish_status", "{\"enabled\":" + enabled
            + ",\"configured\":" + configured + ",\"has_token\":" + hasToken + "}");
    }

    public static String mobileVoicePolicy(Context context, String provider, String authMode) throws IOException {
        return call(context, "mobile_voice_policy", "{\"provider\":"
            + CoreJson.quote(provider == null ? "" : provider) + ",\"auth_mode\":"
            + CoreJson.quote(authMode == null ? "" : authMode) + "}");
    }

    public static String voiceCredentialIssue(Context context, String provider, String value) throws IOException {
        return call(context, "voice_credential_issue", "{\"provider\":"
            + CoreJson.quote(provider == null ? "" : provider) + ",\"value\":"
            + CoreJson.quote(value == null ? "" : value) + "}");
    }

    public static String voiceEndpointIssue(Context context, String endpoint, boolean websocket) throws IOException {
        return call(context, "voice_endpoint_issue", "{\"endpoint\":"
            + CoreJson.quote(endpoint == null ? "" : endpoint) + ",\"websocket\":" + websocket + "}");
    }

    public static String voicePunctuation(Context context, String request) throws IOException {
        return call(context, "voice_punctuation", request == null ? "null" : request);
    }

    public static String voiceWebSocketEndpoint(Context context, String endpoint) throws IOException {
        return call(context, "voice_websocket_endpoint", CoreJson.quote(endpoint == null ? "" : endpoint));
    }

    public static String voiceHotwordCorrect(Context context, String request) throws IOException {
        return call(context, "voice_hotword_correct", request == null ? "null" : request);
    }

    public static String voiceNormalizeNumbers(Context context, String request) throws IOException {
        return call(context, "voice_normalize_numbers", request == null ? "null" : request);
    }
}
