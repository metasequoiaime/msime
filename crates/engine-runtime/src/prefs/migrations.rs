//! 读偏好时的迁移：client-core 的 `PreferencesStore::decode_document` 读入一份文档时按顺序执行的那几条规则里，会改到打字字段的部分。规则与顺序照抄那边（[`crate::prefs::reader`] 按同一顺序调用），每条的名字写在 typing-fields.json 里它改到的键的 `read_migrations` 里。
//!
//! 不改打字字段的规则不在这里：`retire_unavailable_asr_model` 只改 `voice_input`，`retire_unavailable_volcengine_models` 里文本润色的那一半也只改 `voice_input`。Android 键位迁移（client-core 的 `migrate_android_key_layout`）是一次加锁、带期望修订号的显式写入，不是读时迁移（设计 10.3 节 G7），也不在这里。
//!
//! 迁移只改内存里读到的这份，与 client-core 一样：文件等下一次真正的保存才带上新值和标记，在那之前每次读都得到同样的结果。`crates/client-core/tests/prefs_reader_parity.rs` 拿 client-core 的读法逐键核对这里的结果。

use crate::prefs::typing::TypingPreferences;
use serde_json::Value;

/// [`settle_newer_values_on_read`] 在 typing-fields.json 里的名字。
pub const SETTLE_NEWER_VALUES_ON_READ: &str = "settle_newer_values_on_read";
/// [`settle_traditional_variant`] 在 typing-fields.json 里的名字（client-core 的 `traditional_variant_read::settle`）。
pub const TRADITIONAL_VARIANT_READ_SETTLE: &str = "traditional_variant_read_settle";
/// [`retire_unavailable_volcengine_models`] 在 typing-fields.json 里的名字。
pub const RETIRE_UNAVAILABLE_VOLCENGINE_MODELS: &str = "retire_unavailable_volcengine_models";
/// [`settle_smart_punctuation_default`] 在 typing-fields.json 里的名字。
pub const SETTLE_SMART_PUNCTUATION_DEFAULT: &str = "settle_smart_punctuation_default";
/// [`settle_translation_ai_selection`] 在 typing-fields.json 里的名字。
pub const SETTLE_TRANSLATION_AI_SELECTION: &str = "settle_translation_ai_selection";
/// [`settle_keyboard_reranker_default`] 在 typing-fields.json 里的名字。
pub const SETTLE_KEYBOARD_RERANKER_DEFAULT: &str = "settle_keyboard_reranker_default";

/// 这里实现的全部迁移，按读文档时执行的顺序；typing-fields.json 的 `read_migrations` 只能用这些名字。
pub const READ_MIGRATIONS: [&str; 6] = [
    SETTLE_NEWER_VALUES_ON_READ,
    TRADITIONAL_VARIANT_READ_SETTLE,
    RETIRE_UNAVAILABLE_VOLCENGINE_MODELS,
    SETTLE_SMART_PUNCTUATION_DEFAULT,
    SETTLE_TRANSLATION_AI_SELECTION,
    SETTLE_KEYBOARD_RERANKER_DEFAULT,
];

/// 只在 Android 上读文档时丢掉不认识的繁体变体，与 client-core 的 `traditional_variant_read::FALLS_BACK_ON_READ` 相同。
pub const TRADITIONAL_VARIANT_FALLS_BACK_ON_READ: bool = cfg!(target_os = "android");

/// macOS 和 Windows 以前把智能标点这一族默认关，与 client-core 的 `SMART_PUNCTUATION_WAS_OFF_BY_DEFAULT` 相同。
pub const SMART_PUNCTUATION_WAS_OFF_BY_DEFAULT: bool = cfg!(any(windows, target_os = "macos"));

/// Android 和 iOS 以前在没选翻译服务时隐式用 AI 配置翻译候选，与 client-core 的 `TRANSLATION_AI_WAS_IMPLICIT` 相同。
pub const TRANSLATION_AI_WAS_IMPLICIT: bool = cfg!(any(target_os = "android", target_os = "ios"));

/// 火山方舟已下线的模型和接替它们的模型，与 client-core 的 `preferences::RETIRED_VOLCENGINE_MODELS` 相同（parity 测试核对）。
pub const RETIRED_VOLCENGINE_MODELS: [(&str, &str); 2] = [
    ("doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"),
    ("doubao-seed-1.6", "doubao-seed-2-0-lite-260428"),
];

/// 读盘时把更新的版本才有的标量取值换成本版本的取值，与 client-core 的 `settle_newer_values_on_read` 相同：五笔码表版本、韩文布局和粤拼解释方式不认识的值分别回退到 86 五笔、两套式和普通粤拼。`document` 是整份偏好文档（带 `preferences` 信封）。
pub fn settle_newer_values_on_read(document: &mut Value) {
    if let Some(profile) = document.pointer_mut("/preferences/wubi_profile") {
        if profile
            .as_str()
            .is_some_and(|value| crate::prefs::types::WubiProfile::parse(value).is_none())
        {
            *profile = "wubi86".into();
        }
    }
    if let Some(layout) = document.pointer_mut("/preferences/korean/layout") {
        if layout
            .as_str()
            .is_some_and(|value| !matches!(value, "dubeolsik" | "romaja"))
        {
            *layout = "dubeolsik".into();
        }
    }
    if let Some(method) = document.pointer_mut("/preferences/cantonese/input_method") {
        if method
            .as_str()
            .is_some_and(|value| !matches!(value, "jyutping" | "shuangpin"))
        {
            *method = "jyutping".into();
        }
    }
}

/// `applies` 为真（Android，见 [`TRADITIONAL_VARIANT_FALLS_BACK_ON_READ`]）时去掉不认识的 `traditional_chinese_variant`，读成缺省的 s2t，与 client-core 的 `traditional_variant_read::settle` 相同。`document` 是整份偏好文档。
pub fn settle_traditional_variant(document: &mut Value, applies: bool) {
    if !applies {
        return;
    }
    let Some(preferences) = document
        .get_mut("preferences")
        .and_then(Value::as_object_mut)
    else {
        return;
    };
    if preferences
        .get("traditional_chinese_variant")
        .is_some_and(|value| !matches!(value.as_str(), Some("s2t" | "s2tw" | "s2twp")))
    {
        preferences.remove("traditional_chinese_variant");
    }
}

/// 火山方舟预设下存着的旧模型名对应的接替模型，与 client-core 的 `preferences::volcengine_successor_model` 相同：接口地址留空或主机属于 `volces.com` 时才认，模型名不是那两个旧名字时返回 `None`。
pub fn volcengine_successor_model(endpoint: &str, model: &str) -> Option<&'static str> {
    let endpoint = endpoint.trim();
    if !endpoint.is_empty() {
        let url = url::Url::parse(endpoint).ok()?;
        let host = url.host_str()?.to_ascii_lowercase();
        if host != "volces.com" && !host.ends_with(".volces.com") {
            return None;
        }
    }
    let model = model.trim();
    RETIRED_VOLCENGINE_MODELS
        .iter()
        .find(|(retired, _)| *retired == model)
        .map(|(_, successor)| *successor)
}

/// client-core `retire_unavailable_volcengine_models` 里 AI 联想的那一半：火山方舟预设下 `ai_assistant.model` 和火山方舟槽位里记住的模型是已下线的模型时换成接替模型。文本润色的那一半只改 `voice_input`，不是打字字段。
pub fn retire_unavailable_volcengine_models(preferences: &mut TypingPreferences) {
    let ai = &mut preferences.ai_assistant;
    if ai.provider == "volcengine" {
        if let Some(successor) = volcengine_successor_model(&ai.endpoint, &ai.model) {
            ai.model = successor.into();
        }
    }
    let slot_endpoint = ai.endpoints.get("volcengine").cloned().unwrap_or_default();
    if let Some(slot) = ai.models.get_mut("volcengine") {
        if let Some(successor) = volcengine_successor_model(&slot_endpoint, slot) {
            *slot = successor.into();
        }
    }
}

/// 文档还没有 `smart_punctuation_migrated` 标记（`migrated` 为假）、`was_off_by_default` 为真时把智能标点、重复标点转中文、数字后直出和字母后直出打开，与 client-core 的 `Preferences::settle_smart_punctuation_default` 相同；空格转换不动。
pub fn settle_smart_punctuation_default(
    preferences: &mut TypingPreferences,
    migrated: bool,
    was_off_by_default: bool,
) {
    if migrated || !was_off_by_default {
        return;
    }
    preferences.smart_punctuation = true;
    preferences.smart_punctuation_repeat = true;
    preferences.smart_punctuation_direct_digit = true;
    preferences.smart_punctuation_direct_letter = true;
}

/// 文档还没有 `translation_ai_migrated` 标记、`was_implicit` 为真、AI 联想开着且服务商、接口地址、模型都已填写、没有选 AI 翻译和水杉账号、小牛和自定义都没启用、腾讯开着但两项凭据不全时，打开 `translation_ai` 并关掉腾讯，与 client-core 的 `Preferences::settle_translation_ai_selection` 相同。
///
/// 三个翻译服务在打字子集里是不透明的 JSON 值，这里只读规则要的几个成员：缺的成员取 client-core 的缺省值（腾讯 `enabled` 开，其余开关关，凭据为空）。这几个成员的类型由读取器先校验过（见 [`crate::prefs::reader`]）。
pub fn settle_translation_ai_selection(
    preferences: &mut TypingPreferences,
    migrated: bool,
    was_implicit: bool,
) {
    if migrated || !was_implicit {
        return;
    }
    let tencent_enabled = member_bool(&preferences.tencent_tmt, "enabled", true);
    let tencent_unconfigured = tencent_enabled
        && !(usable_credential(member_str(&preferences.tencent_tmt, "secret_id"))
            && usable_credential(member_str(&preferences.tencent_tmt, "secret_key")));
    let ai = &preferences.ai_assistant;
    let ai_configured = !ai.provider.trim().is_empty()
        && !ai.endpoint.trim().is_empty()
        && !ai.model.trim().is_empty();
    if ai.enabled
        && ai_configured
        && !preferences.translation_ai
        && !preferences.translation_account
        && !member_bool(&preferences.niutrans, "enabled", false)
        && !member_bool(&preferences.custom_translation, "enabled", false)
        && tencent_unconfigured
    {
        preferences.translation_ai = true;
        if let Value::Object(tencent) = &mut preferences.tencent_tmt {
            tencent.insert("enabled".into(), Value::Bool(false));
        }
    }
}

/// 文档还没有 `keyboard_reranker_migrated` 标记、词网格开着时打开整句联想的神经网络重排，与 client-core 的 `Preferences::settle_keyboard_reranker_default` 相同。
pub fn settle_keyboard_reranker_default(preferences: &mut TypingPreferences, migrated: bool) {
    if migrated {
        return;
    }
    if preferences.sentence_association.word_lattice {
        preferences.sentence_association.neural_keyboard = true;
    }
}

/// 凭据看起来是真填过的：去掉首尾空白后不为空，不是 `<占位符>`，也不是 `FAKESECRET_` 开头的测试值。与 client-core 的 `translation::usable_credential` 相同（parity 测试核对）。
pub fn usable_credential(value: &str) -> bool {
    let trimmed = value.trim_matches([' ', '\t', '\r', '\n']);
    !trimmed.is_empty()
        && !(trimmed.starts_with('<') && trimmed.ends_with('>'))
        && !trimmed.starts_with("FAKESECRET_")
}

fn member_bool(object: &Value, key: &str, missing: bool) -> bool {
    object.get(key).and_then(Value::as_bool).unwrap_or(missing)
}

fn member_str<'a>(object: &'a Value, key: &str) -> &'a str {
    object.get(key).and_then(Value::as_str).unwrap_or("")
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::platform::compiled_platform;
    use crate::prefs::edition::EditionTyping;
    use serde_json::json;

    fn defaults() -> TypingPreferences {
        TypingPreferences::defaults(EditionTyping::full(), compiled_platform())
    }

    /// Every name in typing-fields.json's `read_migrations` is a migration implemented here, and every migration here names at least one key.
    #[test]
    fn typing_fields_name_exactly_these_migrations() {
        let document: Value =
            serde_json::from_str(crate::prefs::typing::TYPING_FIELDS_JSON).unwrap();
        let mut named = std::collections::BTreeSet::new();
        for field in document["fields"].as_array().unwrap() {
            for name in field["read_migrations"].as_array().unwrap() {
                let name = name.as_str().unwrap();
                assert!(
                    READ_MIGRATIONS.contains(&name),
                    "{}: {name} is not implemented",
                    field["key"]
                );
                named.insert(name);
            }
        }
        assert_eq!(named.len(), READ_MIGRATIONS.len(), "{named:?}");
    }

    #[test]
    fn newer_scalar_values_fall_back() {
        let mut document = json!({"preferences": {
            "wubi_profile": "wubi2099",
            "korean": {"layout": "sebeolsik"},
            "cantonese": {"input_method": "yale"},
        }});
        settle_newer_values_on_read(&mut document);
        assert_eq!(
            document["preferences"],
            json!({
                "wubi_profile": "wubi86",
                "korean": {"layout": "dubeolsik"},
                "cantonese": {"input_method": "jyutping"},
            })
        );
        let mut known =
            json!({"preferences": {"wubi_profile": "wubi98", "korean": {"layout": "romaja"}}});
        let before = known.clone();
        settle_newer_values_on_read(&mut known);
        assert_eq!(known, before);
    }

    #[test]
    fn an_unknown_traditional_variant_is_dropped_only_where_it_applies() {
        let mut document = json!({"preferences": {"traditional_chinese_variant": "s2hk"}});
        settle_traditional_variant(&mut document, false);
        assert_eq!(
            document["preferences"]["traditional_chinese_variant"],
            "s2hk"
        );
        settle_traditional_variant(&mut document, true);
        assert_eq!(document["preferences"], json!({}));
        let mut known = json!({"preferences": {"traditional_chinese_variant": "s2tw"}});
        settle_traditional_variant(&mut known, true);
        assert_eq!(known["preferences"]["traditional_chinese_variant"], "s2tw");
    }

    #[test]
    fn retired_volcengine_models_are_replaced_on_its_own_hosts_only() {
        let mut preferences = defaults();
        preferences.ai_assistant.provider = "volcengine".into();
        preferences.ai_assistant.endpoint = String::new();
        preferences.ai_assistant.model = " doubao-seed-1.6 ".into();
        preferences
            .ai_assistant
            .models
            .insert("volcengine".into(), "doubao-seed-1.6-flash".into());
        preferences
            .ai_assistant
            .endpoints
            .insert("volcengine".into(), "https://example.com/v1".into());
        retire_unavailable_volcengine_models(&mut preferences);
        assert_eq!(
            preferences.ai_assistant.model,
            "doubao-seed-2-0-lite-260428"
        );
        assert_eq!(
            preferences.ai_assistant.models["volcengine"],
            "doubao-seed-1.6-flash"
        );
        assert_eq!(
            volcengine_successor_model(
                "https://ark.cn-beijing.volces.com/api/v3",
                "doubao-seed-1.6-flash"
            ),
            Some("doubao-seed-2-0-mini-260428")
        );
        assert_eq!(volcengine_successor_model("", "doubao-pro"), None);
    }

    #[test]
    fn smart_punctuation_turns_on_once_where_it_was_off() {
        let mut preferences = defaults();
        preferences.smart_punctuation = false;
        preferences.smart_punctuation_repeat = false;
        preferences.smart_punctuation_space_convert = false;
        let original = preferences.clone();
        settle_smart_punctuation_default(&mut preferences, true, true);
        assert_eq!(preferences, original);
        settle_smart_punctuation_default(&mut preferences, false, false);
        assert_eq!(preferences, original);
        settle_smart_punctuation_default(&mut preferences, false, true);
        assert!(preferences.smart_punctuation);
        assert!(preferences.smart_punctuation_repeat);
        assert!(preferences.smart_punctuation_direct_digit);
        assert!(preferences.smart_punctuation_direct_letter);
        assert!(!preferences.smart_punctuation_space_convert);
    }

    fn implicit_ai_translation() -> TypingPreferences {
        let mut preferences = defaults();
        preferences.ai_assistant.enabled = true;
        preferences.ai_assistant.provider = "deepseek".into();
        preferences.ai_assistant.endpoint = "https://api.deepseek.com/chat/completions".into();
        preferences.ai_assistant.model = "deepseek-v4-flash".into();
        preferences.translation_ai = false;
        preferences.translation_account = false;
        preferences.tencent_tmt = json!({"enabled": true, "secret_id": "", "secret_key": "<key>", "region": "ap-guangzhou"});
        preferences.niutrans = json!({});
        preferences.custom_translation = json!({"enabled": false});
        preferences
    }

    #[test]
    fn implicit_ai_translation_becomes_explicit_where_it_was_implicit() {
        let mut preferences = implicit_ai_translation();
        settle_translation_ai_selection(&mut preferences, false, true);
        assert!(preferences.translation_ai);
        assert_eq!(preferences.tencent_tmt["enabled"], false);

        let mut elsewhere = implicit_ai_translation();
        let before = elsewhere.clone();
        settle_translation_ai_selection(&mut elsewhere, false, false);
        assert_eq!(elsewhere, before);
        settle_translation_ai_selection(&mut elsewhere, true, true);
        assert_eq!(elsewhere, before);

        let mut configured = implicit_ai_translation();
        configured.tencent_tmt = json!({"secret_id": "AKID", "secret_key": "real"});
        let before = configured.clone();
        settle_translation_ai_selection(&mut configured, false, true);
        assert_eq!(configured, before);

        let mut niutrans = implicit_ai_translation();
        niutrans.niutrans = json!({"enabled": true});
        let before = niutrans.clone();
        settle_translation_ai_selection(&mut niutrans, false, true);
        assert_eq!(niutrans, before);
    }

    #[test]
    fn the_keyboard_reranker_follows_the_word_lattice_once() {
        let mut preferences = defaults();
        preferences.sentence_association.word_lattice = true;
        preferences.sentence_association.neural_keyboard = false;
        settle_keyboard_reranker_default(&mut preferences, true);
        assert!(!preferences.sentence_association.neural_keyboard);
        settle_keyboard_reranker_default(&mut preferences, false);
        assert!(preferences.sentence_association.neural_keyboard);

        let mut off = defaults();
        off.sentence_association.word_lattice = false;
        off.sentence_association.neural_keyboard = false;
        settle_keyboard_reranker_default(&mut off, false);
        assert!(!off.sentence_association.neural_keyboard);
    }

    #[test]
    fn placeholder_credentials_are_not_usable() {
        assert!(usable_credential(" AKID "));
        assert!(!usable_credential(" \t"));
        assert!(!usable_credential("<secret>"));
        assert!(!usable_credential("FAKESECRET_1"));
    }
}
