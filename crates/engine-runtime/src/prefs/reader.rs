//! 偏好文档的读取：没有 Go 也没有 client-core 的进程（iOS 键盘扩展、Windows TIP、G1 会话）从状态目录读出打字子集，与 client-core 的 `PreferencesStore::load` 读出的打字字段相同。
//!
//! 读的是 `<dir>/preferences.json`：
//!
//! - 文件有上限地读（[`MAX_DOCUMENT_BYTES`]，与 client-core 的相同），路径上任何一级是符号链接（受信任的系统别名除外）、文件不是普通文件都拒绝。
//! - 目录可写时在 `<dir>/preferences.lock` 上取共享锁，锁文件与 client-base `file_lock` 锁的是同一个文件、同一种锁（[`crate::support::lock`]），所以与 client-core 的写入互相排斥。打开锁文件因为没有权限或文件系统只读而失败时不取锁照读，并记在进程里以后不再试，与 client-core 的 `read_lock` 相同：写入方一律整份写进临时文件再改名，不持锁读到的也一定是某一次完整的写入。
//! - 信封是 `{format_version, revision, preferences}`，不认识的信封键拒绝，`format_version` 不是 1 拒绝。
//! - 版本：调用方给的 id，否则是 `<dir>/edition` 里记录的版本，都没有时是 full，与 client-core `PreferencesStore::edition` 相同。
//! - 文件不在时是本版本在本平台上的出厂值（[`TypingPreferences::defaults`]）；状态目录已经被准备过（`<dir>/user/dictionaries` 是目录）时触屏方案按以前的默认列表，与 client-core 的 `missing_document` 相同。
//! - 文件在时，缺的键取 client-core `Preferences` 给这个字段的 serde 缺省值（不随版本变），再按 client-core `decode_document` 的顺序执行改到打字字段的读时迁移（[`crate::prefs::migrations`]）。
//!
//! 与 client-core 有意不同的地方：
//!
//! - **只校验打字字段。** 打字字段的类型和 client-core `Preferences::validate` 里只涉及打字字段的取值范围照样校验，读不了就报错；其余字段的类型和取值都不看。一份 client-core 因为非打字字段（例如 `voice_input`、`keybindings`、`candidate_font_size`）拒绝的文档，在这里照样读得出打字子集。`wubi_candidate_selection` 的冲突检查只做与 `navigation` 冲突的一半，与 `word_character` 冲突的一半要读非打字字段，不做。
//! - **不透明字段只看形状。** `custom_translation`、`local_translation`、`tencent_tmt`、`niutrans`、`floating_toolbar` 和 `plugins` 必须是 JSON 对象，读时迁移要读的那几个成员（三个翻译服务的开关和腾讯的凭据）类型必须对；内容的其余校验只在 client-core 里。交出的值是文档里原样存着的 JSON（迁移改过的成员除外），不是 client-core 反序列化后再序列化的写法，交给 client-core 反序列化后两者相同。`usage_reporting_consent` 原样交出，client-core 读不出的同意记录按没有同意处理，这里不解释。
//! - **不建目录。** 目录不在时不取锁，读到的是文件不在时的出厂值；client-core 会先建出目录和锁文件。
//! - **取共享锁。** client-core 的读取取独占锁；共享锁同样与写入方的独占锁互斥，多个读取方之间不必排队。

use crate::platform::compiled_platform;
use crate::prefs::edition::EditionTyping;
use crate::prefs::migrations;
use crate::prefs::typing::TypingPreferences;
use crate::support::lock::{self, FileLock};
use serde::{Deserialize, Deserializer, Serialize};
use serde_json::{Map, Value};
use std::io::{self, Read};
use std::path::{Path, PathBuf};
use std::sync::Mutex;

/// 偏好文档的文件名。
pub const DOCUMENT_FILE: &str = "preferences.json";
/// 偏好锁的文件名。
pub const LOCK_FILE: &str = "preferences.lock";
/// 状态目录里记录版本的文件名，与 client-core 的 `Edition::STATE_RECORD_FILE` 相同。
pub const EDITION_RECORD_FILE: &str = "edition";
/// 偏好文档的字节上限，与 client-core 的 `MAX_DOCUMENT_BYTES` 相同。
pub const MAX_DOCUMENT_BYTES: u64 = 1024 * 1024;
/// 版本记录最多读这么多字节，与 client-core 的 `STATE_RECORD_LIMIT` 相同。
const EDITION_RECORD_LIMIT: u64 = 256;
/// 本读取器认识的信封格式版本。
pub const FORMAT_VERSION: u32 = 1;

/// AI 联想接受的服务商，与 client-core 的 `preferences::AI_PROVIDERS` 相同（parity 测试核对）。
pub const AI_PROVIDERS: [&str; 15] = [
    "everyapi",
    "openai",
    "anthropic",
    "gemini",
    "deepseek",
    "qwen",
    "kimi",
    "zhipu",
    "minimax",
    "volcengine",
    "siliconflow",
    "groq",
    "openrouter",
    "ollama",
    "custom",
];

/// 辅助码触发键允许的取值，与 client-core `Preferences::validate` 的相同。
const HELPCODE_TRIGGER_KEYS: [&str; 6] = ["", ";", "/", "\\", "`", "="];

/// 读到的偏好：打字子集，以及交给 `msime_engine_preferences_read` 的信封。
#[derive(Debug, Clone, PartialEq)]
pub struct PreferencesRead {
    /// 迁移之后的打字子集。
    pub typing: TypingPreferences,
    /// 文档的信封。
    pub document: PreferencesDocument,
}

/// 偏好文档的信封：格式版本、修订号和磁盘上原样的偏好对象（读时迁移只作用于 [`PreferencesRead::typing`]，不改这里）。文件不在时是 `{format_version: 1, revision: 0, preferences: {}}`。
#[derive(Debug, Clone, PartialEq, Serialize)]
pub struct PreferencesDocument {
    pub format_version: u32,
    pub revision: u64,
    pub preferences: Map<String, Value>,
}

/// 读不出偏好的原因。
#[derive(Debug, thiserror::Error)]
pub enum ReadError {
    #[error(transparent)]
    Io(#[from] io::Error),
    #[error("preferences document exceeds {MAX_DOCUMENT_BYTES} bytes")]
    DocumentTooLarge,
    #[error(transparent)]
    Json(#[from] serde_json::Error),
    #[error("unsupported preferences format_version")]
    UnsupportedFormat,
    #[error("the preferences document's `preferences` is not an object")]
    NotAnObject,
    #[error("invalid typing preference `{0}`")]
    InvalidField(&'static str),
    #[error("unknown edition id {0:?}")]
    UnknownEdition(String),
}

/// 读 `directory` 里的偏好。`edition` 是调用方指定的版本 id，`None` 时取目录里记录的版本，没有记录时是 full；指定了版本表里没有的 id 是 [`ReadError::UnknownEdition`]。
pub fn read(directory: &Path, edition: Option<&str>) -> Result<PreferencesRead, ReadError> {
    let edition = match edition {
        Some(id) => {
            EditionTyping::by_id(id).ok_or_else(|| ReadError::UnknownEdition(id.to_owned()))?
        }
        None => recorded_edition(directory).unwrap_or_else(EditionTyping::full),
    };
    let _lock = read_lock(directory)?;
    match read_document_bytes(directory)? {
        None => Ok(missing_document(directory, edition)),
        Some(bytes) => decode_document(&bytes),
    }
}

/// 从调用方交来的文档字节（信封 `{format_version, revision, preferences}`）读出打字子集，读法与 [`read`] 读到文件之后相同：缺键取 serde 缺省值，再做读时迁移。给不经目录交偏好的调用方用（G1 会话的 `preferences.doc` 和 `reload`）。超过 [`MAX_DOCUMENT_BYTES`] 是 [`ReadError::DocumentTooLarge`]。
pub fn decode(bytes: &[u8]) -> Result<PreferencesRead, ReadError> {
    if bytes.len() as u64 > MAX_DOCUMENT_BYTES {
        return Err(ReadError::DocumentTooLarge);
    }
    decode_document(bytes)
}

/// `directory` 里记录的版本；没有记录、读不到或 id 不在版本表里时为 `None`，与 client-core 的 `Edition::recorded_in` 相同。
fn recorded_edition(directory: &Path) -> Option<&'static EditionTyping> {
    let path = directory.join(EDITION_RECORD_FILE);
    msime_path_trust::reject_symlinked_components(&path).ok()?;
    let mut text = String::new();
    crate::support::bounded_file::open_private(&path)
        .ok()?
        .take(EDITION_RECORD_LIMIT)
        .read_to_string(&mut text)
        .ok()?;
    EditionTyping::by_id(text.trim())
}

/// 读取时持的锁；`None` 表示不取锁照读（见模块说明）。
fn read_lock(directory: &Path) -> Result<Option<FileLock>, ReadError> {
    static WITHOUT_LOCK: Mutex<Vec<PathBuf>> = Mutex::new(Vec::new());
    let known = || {
        WITHOUT_LOCK
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
            .iter()
            .any(|known| known == directory)
    };
    if known() {
        return Ok(None);
    }
    msime_path_trust::reject_symlinked_components(directory)?;
    match std::fs::symlink_metadata(directory) {
        Ok(metadata) if metadata.is_dir() => {}
        Ok(_) => {
            return Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                "preferences directory is not a real directory",
            )
            .into())
        }
        // Nothing to coordinate with yet, and a reader does not create the directory; the document is missing too.
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    }
    let opened = lock::open_lock_file(&directory.join(LOCK_FILE)).and_then(FileLock::shared);
    match opened {
        Ok(lock) => Ok(Some(lock)),
        Err(error)
            if matches!(
                error.kind(),
                io::ErrorKind::PermissionDenied | io::ErrorKind::ReadOnlyFilesystem
            ) =>
        {
            let mut directories = WITHOUT_LOCK
                .lock()
                .unwrap_or_else(std::sync::PoisonError::into_inner);
            if !directories.iter().any(|known| known == directory) {
                directories.push(directory.to_path_buf());
            }
            Ok(None)
        }
        Err(error) => Err(error.into()),
    }
}

/// 偏好文件的原始字节，文件不存在时为 `None`。
fn read_document_bytes(directory: &Path) -> Result<Option<Vec<u8>>, ReadError> {
    let path = directory.join(DOCUMENT_FILE);
    let metadata = match std::fs::symlink_metadata(&path) {
        Ok(metadata) => metadata,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    if !metadata.file_type().is_file() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "preferences document is not a regular file",
        )
        .into());
    }
    msime_path_trust::reject_symlinked_components(&path)?;
    let file = crate::support::bounded_file::open_private(&path)?;
    // `bounded_file::read` reports only the byte limit as InvalidData.
    let bytes = crate::support::bounded_file::read(file, MAX_DOCUMENT_BYTES).map_err(|error| {
        if error.kind() == io::ErrorKind::InvalidData {
            ReadError::DocumentTooLarge
        } else {
            ReadError::Io(error)
        }
    })?;
    Ok(Some(bytes))
}

/// 还没有偏好文件时读到的偏好，与 client-core 的 `PreferencesStore::missing_document` 投影到打字子集的结果相同。
fn missing_document(directory: &Path, edition: &EditionTyping) -> PreferencesRead {
    let mut typing = TypingPreferences::defaults(edition, compiled_platform());
    let prepared_before = std::fs::symlink_metadata(directory.join("user").join("dictionaries"))
        .is_ok_and(|metadata| metadata.is_dir());
    if prepared_before {
        typing.touch_keyboard_schemes =
            crate::prefs::types::TouchKeyboardSchemePreferences::legacy_for_edition(edition);
    }
    PreferencesRead {
        typing,
        document: PreferencesDocument {
            format_version: FORMAT_VERSION,
            revision: 0,
            preferences: Map::new(),
        },
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Envelope {
    format_version: u32,
    revision: u64,
    preferences: Value,
}

/// 从文档字节读出打字子集，步骤与 client-core 的 `decode_document` 相同（见模块说明里有意不同的地方）。
fn decode_document(bytes: &[u8]) -> Result<PreferencesRead, ReadError> {
    let mut document: Value = serde_json::from_slice(bytes)?;
    let stored = document.get("preferences").cloned();
    migrations::settle_newer_values_on_read(&mut document);
    migrations::settle_traditional_variant(
        &mut document,
        migrations::TRADITIONAL_VARIANT_FALLS_BACK_ON_READ,
    );
    let envelope: Envelope = serde_json::from_value(document)?;
    let Value::Object(settled) = envelope.preferences else {
        return Err(ReadError::NotAnObject);
    };
    // The envelope as stored; only an envelope that is not a JSON object (serde also reads a struct from an array) has no `preferences` member to take it from.
    let preferences = match stored {
        Some(Value::Object(preferences)) => preferences,
        _ => settled.clone(),
    };
    let typed: StoredTyping = serde_json::from_value(Value::Object(settled))?;
    if envelope.format_version != FORMAT_VERSION {
        return Err(ReadError::UnsupportedFormat);
    }
    let factory = TypingPreferences::defaults(EditionTyping::full(), compiled_platform());
    typed.validate(&factory)?;
    let smart_punctuation_migrated = typed.smart_punctuation_migrated;
    let translation_ai_migrated = typed.translation_ai_migrated;
    let keyboard_reranker_migrated = typed.keyboard_reranker_migrated;
    let mut typing = typed.into_typing(&factory);
    migrations::retire_unavailable_volcengine_models(&mut typing);
    migrations::settle_smart_punctuation_default(
        &mut typing,
        smart_punctuation_migrated,
        migrations::SMART_PUNCTUATION_WAS_OFF_BY_DEFAULT,
    );
    migrations::settle_translation_ai_selection(
        &mut typing,
        translation_ai_migrated,
        migrations::TRANSLATION_AI_WAS_IMPLICIT,
    );
    migrations::settle_keyboard_reranker_default(&mut typing, keyboard_reranker_migrated);
    Ok(PreferencesRead {
        typing,
        document: PreferencesDocument {
            format_version: envelope.format_version,
            revision: envelope.revision,
            preferences,
        },
    })
}

fn smart_punctuation_default() -> bool {
    true
}

/// 不透明字段：键在文档里就是它的值（包括 `null`），不在时是 `None`。
fn present<'de, D: Deserializer<'de>>(deserializer: D) -> Result<Option<Value>, D::Error> {
    Value::deserialize(deserializer).map(Some)
}

/// 文档里的打字字段。每个类型化字段的类型和缺键时的取值照抄 client-core `Preferences` 的同名字段（`#[serde(default)]` 是类型的 `Default`，`default = "..."` 是同一个函数，没有缺省值的字段必须有）；不透明字段记下原样的 JSON。新增打字字段时这里漏了，`into_typing` 就编译不过。
#[derive(Deserialize)]
struct StoredTyping {
    /// 读时迁移看的三个非打字标记，类型和缺省值与 client-core `Preferences` 的相同。
    #[serde(default)]
    smart_punctuation_migrated: bool,
    #[serde(default)]
    translation_ai_migrated: bool,
    #[serde(default)]
    keyboard_reranker_migrated: bool,
    #[serde(default)]
    ai_assistant: crate::prefs::types::AiAssistantPreferences,
    #[serde(default)]
    sentence_association: crate::prefs::types::SentenceAssociationPreferences,
    #[serde(default)]
    next_word_prediction: bool,
    #[serde(default, deserialize_with = "present")]
    custom_translation: Option<Value>,
    #[serde(default, deserialize_with = "present")]
    local_translation: Option<Value>,
    #[serde(default, deserialize_with = "present")]
    tencent_tmt: Option<Value>,
    #[serde(default, deserialize_with = "present")]
    niutrans: Option<Value>,
    #[serde(default, deserialize_with = "present")]
    floating_toolbar: Option<Value>,
    #[serde(default)]
    candidate_layout: crate::prefs::types::CandidateLayout,
    // Required: client-core's `Preferences` gives it no serde default.
    scheme: crate::prefs::types::InputScheme,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    wubi_code_hint: bool,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    wubi_auto_commit_unique: bool,
    #[serde(default)]
    wubi_z_wildcard: bool,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    wubi_fifth_code_top_commit: bool,
    #[serde(default)]
    wubi_mixed_pinyin: bool,
    #[serde(default)]
    wubi_profile: crate::prefs::types::WubiProfile,
    #[serde(default)]
    touch_keyboard_layout: crate::prefs::types::TouchKeyboardLayout,
    #[serde(default)]
    touch_shuangpin_layout: crate::prefs::types::TouchShuangpinLayout,
    #[serde(default)]
    touch_wubi_layout: crate::prefs::types::TouchWubiLayout,
    #[serde(default = "crate::prefs::types::TouchKeyboardSchemePreferences::without_stored_list")]
    touch_keyboard_schemes: crate::prefs::types::TouchKeyboardSchemePreferences,
    #[serde(default)]
    last_chinese_scheme: Option<crate::prefs::types::ChineseScheme>,
    #[serde(default)]
    shuangpin_profile: crate::prefs::types::ShuangpinProfile,
    #[serde(default)]
    shuangpin_custom_profile: crate::prefs::types::ShuangpinCustomProfile,
    #[serde(default)]
    nine_key_shuangpin_profile: crate::prefs::types::NineKeyShuangpinProfile,
    #[serde(default)]
    nine_key_shuangpin_custom_profile: crate::prefs::types::ShuangpinCustomProfile,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    shuangpin_preedit_uses_raw: bool,
    #[serde(default)]
    shuangpin_preedit_separated: bool,
    #[serde(default)]
    vietnamese: crate::prefs::types::VietnamesePreferences,
    #[serde(default)]
    korean: crate::prefs::types::KoreanPreferences,
    #[serde(default)]
    cantonese: crate::prefs::types::CantonesePreferences,
    #[serde(default)]
    single_character_only: bool,
    #[serde(default)]
    caret_edit_suffix: bool,
    // Required: client-core's `Preferences` gives it no serde default.
    candidate_page_size: u8,
    // Required: client-core's `Preferences` gives it no serde default.
    learning: bool,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    enter_learns_english_word: bool,
    #[serde(default)]
    quanpin: crate::prefs::types::QuanpinPreferences,
    #[serde(default)]
    fuzzy_pinyin: crate::prefs::types::FuzzyPinyinPreferences,
    #[serde(default = "crate::prefs::types::default_quanpin_helpcode")]
    quanpin_helpcode: crate::prefs::types::HelpcodePreferences,
    #[serde(default = "crate::prefs::types::default_shuangpin_helpcode")]
    shuangpin_helpcode: crate::prefs::types::HelpcodePreferences,
    #[serde(default)]
    traditional_chinese_output: bool,
    #[serde(default)]
    traditional_chinese_variant: crate::chinese_conversion::TraditionalVariant,
    #[serde(default)]
    cantonese_simplified_output: bool,
    #[serde(default)]
    chinese_english_spacing: bool,
    // Required: client-core's `Preferences` gives it no serde default.
    chinese_punctuation: bool,
    #[serde(default = "smart_punctuation_default")]
    smart_punctuation: bool,
    #[serde(default = "smart_punctuation_default")]
    smart_punctuation_repeat: bool,
    #[serde(default)]
    smart_punctuation_space_convert: bool,
    #[serde(default = "smart_punctuation_default")]
    smart_punctuation_direct_digit: bool,
    #[serde(default = "smart_punctuation_default")]
    smart_punctuation_direct_letter: bool,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    paired_punctuation: bool,
    #[serde(default)]
    punctuation_lock: crate::prefs::types::PunctuationLock,
    #[serde(default)]
    caps_lock_ascii_punctuation: bool,
    #[serde(default)]
    quote_style: crate::prefs::types::QuoteStyle,
    #[serde(default)]
    bracket_style: crate::prefs::types::BracketStyle,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    enumeration_comma_backslash: bool,
    #[serde(default)]
    enumeration_comma_slash: bool,
    #[serde(default)]
    navigation: crate::prefs::types::NavigationPreferences,
    #[serde(default)]
    second_third_candidate: crate::prefs::types::SecondThirdCandidatePreferences,
    #[serde(default)]
    wubi_candidate_selection: crate::prefs::types::WubiCandidateSelectionPreferences,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    backspace_reverts_selection: bool,
    #[serde(default)]
    escape_keeps_selected_word: bool,
    #[serde(default)]
    frequency: crate::prefs::types::FrequencyPreferences,
    #[serde(default)]
    mixed_input: crate::prefs::types::MixedInputPreferences,
    #[serde(default)]
    multilingual_input: crate::prefs::types::MultilingualInputPreferences,
    #[serde(default)]
    local_modes: crate::prefs::types::LocalModePreferences,
    #[serde(default, deserialize_with = "present")]
    plugins: Option<Value>,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    cloud_candidates: bool,
    #[serde(default)]
    cloud_candidate_provider: crate::codec::cloud_candidates::CloudCandidatePreferences,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    candidate_translations: bool,
    #[serde(default)]
    candidate_translation_scope: crate::prefs::types::CandidateTranslationScope,
    #[serde(default)]
    candidate_english_gloss: bool,
    #[serde(default)]
    candidate_pronunciation: bool,
    #[serde(default)]
    english_online_candidates: bool,
    #[serde(default)]
    translation_target_language: crate::prefs::types::TranslationTargetLanguage,
    #[serde(default)]
    translation_secondary_language: Option<crate::prefs::types::TranslationTargetLanguage>,
    #[serde(default)]
    translation_account: bool,
    #[serde(default)]
    translation_ai: bool,
    #[serde(default = "crate::prefs::types::enabled_by_default")]
    usage_reporting: bool,
    #[serde(default, deserialize_with = "present")]
    usage_reporting_consent: Option<Value>,
}

impl StoredTyping {
    /// client-core `Preferences::validate` 里只涉及打字字段的检查，以及不透明字段的形状（见模块说明）。
    fn validate(&self, factory: &TypingPreferences) -> Result<(), ReadError> {
        for (key, helpcode) in [
            ("quanpin_helpcode", &self.quanpin_helpcode),
            ("shuangpin_helpcode", &self.shuangpin_helpcode),
        ] {
            if !HELPCODE_TRIGGER_KEYS.contains(&helpcode.trigger_key.as_str()) {
                return Err(ReadError::InvalidField(key));
            }
        }
        if !self.cloud_candidate_provider.validate() {
            return Err(ReadError::InvalidField("cloud_candidate_provider"));
        }
        let selection = &self.wubi_candidate_selection;
        if !selection.validate() {
            return Err(ReadError::InvalidField("wubi_candidate_selection"));
        }
        if selection.enabled
            && [&selection.second_key, &selection.third_key]
                .iter()
                .any(|key| {
                    (self.navigation.comma_period && ",.".contains(key.as_str()))
                        || (self.navigation.minus_equal && "-=".contains(key.as_str()))
                        || (self.navigation.brackets && "[]".contains(key.as_str()))
                })
        {
            return Err(ReadError::InvalidField("wubi_candidate_selection"));
        }
        if !(1..=10).contains(&self.ai_assistant.candidate_limit)
            || !AI_PROVIDERS.contains(&self.ai_assistant.provider.as_str())
        {
            return Err(ReadError::InvalidField("ai_assistant"));
        }
        if !(1..=8).contains(&self.mixed_input.minimum_prefix)
            || !(1..=3).contains(&self.mixed_input.first_page_count)
        {
            return Err(ReadError::InvalidField("mixed_input"));
        }
        if !self.shuangpin_custom_profile.validate() {
            return Err(ReadError::InvalidField("shuangpin_custom_profile"));
        }
        if !self.nine_key_shuangpin_custom_profile.validate() {
            return Err(ReadError::InvalidField("nine_key_shuangpin_custom_profile"));
        }
        if !(1..=10).contains(&self.frequency.trigger_count)
            || !(1..=10).contains(&self.frequency.linear_step)
        {
            return Err(ReadError::InvalidField("frequency"));
        }
        if !(1..=crate::prefs::types::MAX_CANDIDATE_PAGE_SIZE).contains(&self.candidate_page_size) {
            return Err(ReadError::InvalidField("candidate_page_size"));
        }
        let schemes = &self.touch_keyboard_schemes;
        if schemes.enabled.is_empty()
            || schemes
                .selected
                .is_some_and(|selected| !schemes.enabled.contains(&selected))
        {
            return Err(ReadError::InvalidField("touch_keyboard_schemes"));
        }
        for (key, value, factory) in self.opaque(factory) {
            if let Some(value) = value {
                if factory.is_object() && !value.is_object() {
                    return Err(ReadError::InvalidField(key));
                }
            }
        }
        // The members the translation-AI read migration reads must have client-core's types, or it would decide on a value client-core never reads.
        for (key, value, members) in [
            (
                "tencent_tmt",
                &self.tencent_tmt,
                &[
                    ("enabled", true),
                    ("secret_id", false),
                    ("secret_key", false),
                ][..],
            ),
            ("niutrans", &self.niutrans, &[("enabled", true)][..]),
            (
                "custom_translation",
                &self.custom_translation,
                &[("enabled", true)][..],
            ),
        ] {
            let Some(object) = value.as_ref().and_then(Value::as_object) else {
                continue;
            };
            for (member, boolean) in members {
                if let Some(member) = object.get(*member) {
                    if (*boolean && !member.is_boolean()) || (!*boolean && !member.is_string()) {
                        return Err(ReadError::InvalidField(key));
                    }
                }
            }
        }
        Ok(())
    }

    /// 不透明字段：键、文档里的值和出厂值。
    fn opaque<'a>(
        &'a self,
        factory: &'a TypingPreferences,
    ) -> [(&'static str, &'a Option<Value>, &'a Value); 7] {
        [
            (
                "custom_translation",
                &self.custom_translation,
                &factory.custom_translation,
            ),
            (
                "local_translation",
                &self.local_translation,
                &factory.local_translation,
            ),
            ("tencent_tmt", &self.tencent_tmt, &factory.tencent_tmt),
            ("niutrans", &self.niutrans, &factory.niutrans),
            (
                "floating_toolbar",
                &self.floating_toolbar,
                &factory.floating_toolbar,
            ),
            ("plugins", &self.plugins, &factory.plugins),
            (
                "usage_reporting_consent",
                &self.usage_reporting_consent,
                &factory.usage_reporting_consent,
            ),
        ]
    }

    /// 转成打字子集；文档里没有的不透明字段取 full 的出厂值，也就是 client-core 那个字段类型的 `Default`（不透明字段的缺省值不随版本变）。
    fn into_typing(self, factory: &TypingPreferences) -> TypingPreferences {
        TypingPreferences {
            ai_assistant: self.ai_assistant,
            sentence_association: self.sentence_association,
            next_word_prediction: self.next_word_prediction,
            custom_translation: self
                .custom_translation
                .unwrap_or_else(|| factory.custom_translation.clone()),
            local_translation: self
                .local_translation
                .unwrap_or_else(|| factory.local_translation.clone()),
            tencent_tmt: self
                .tencent_tmt
                .unwrap_or_else(|| factory.tencent_tmt.clone()),
            niutrans: self.niutrans.unwrap_or_else(|| factory.niutrans.clone()),
            floating_toolbar: self
                .floating_toolbar
                .unwrap_or_else(|| factory.floating_toolbar.clone()),
            candidate_layout: self.candidate_layout,
            scheme: self.scheme,
            wubi_code_hint: self.wubi_code_hint,
            wubi_auto_commit_unique: self.wubi_auto_commit_unique,
            wubi_z_wildcard: self.wubi_z_wildcard,
            wubi_fifth_code_top_commit: self.wubi_fifth_code_top_commit,
            wubi_mixed_pinyin: self.wubi_mixed_pinyin,
            wubi_profile: self.wubi_profile,
            touch_keyboard_layout: self.touch_keyboard_layout,
            touch_shuangpin_layout: self.touch_shuangpin_layout,
            touch_wubi_layout: self.touch_wubi_layout,
            touch_keyboard_schemes: self.touch_keyboard_schemes,
            last_chinese_scheme: self.last_chinese_scheme,
            shuangpin_profile: self.shuangpin_profile,
            shuangpin_custom_profile: self.shuangpin_custom_profile,
            nine_key_shuangpin_profile: self.nine_key_shuangpin_profile,
            nine_key_shuangpin_custom_profile: self.nine_key_shuangpin_custom_profile,
            shuangpin_preedit_uses_raw: self.shuangpin_preedit_uses_raw,
            shuangpin_preedit_separated: self.shuangpin_preedit_separated,
            vietnamese: self.vietnamese,
            korean: self.korean,
            cantonese: self.cantonese,
            single_character_only: self.single_character_only,
            caret_edit_suffix: self.caret_edit_suffix,
            candidate_page_size: self.candidate_page_size,
            learning: self.learning,
            enter_learns_english_word: self.enter_learns_english_word,
            quanpin: self.quanpin,
            fuzzy_pinyin: self.fuzzy_pinyin,
            quanpin_helpcode: self.quanpin_helpcode,
            shuangpin_helpcode: self.shuangpin_helpcode,
            traditional_chinese_output: self.traditional_chinese_output,
            traditional_chinese_variant: self.traditional_chinese_variant,
            cantonese_simplified_output: self.cantonese_simplified_output,
            chinese_english_spacing: self.chinese_english_spacing,
            chinese_punctuation: self.chinese_punctuation,
            smart_punctuation: self.smart_punctuation,
            smart_punctuation_repeat: self.smart_punctuation_repeat,
            smart_punctuation_space_convert: self.smart_punctuation_space_convert,
            smart_punctuation_direct_digit: self.smart_punctuation_direct_digit,
            smart_punctuation_direct_letter: self.smart_punctuation_direct_letter,
            paired_punctuation: self.paired_punctuation,
            punctuation_lock: self.punctuation_lock,
            caps_lock_ascii_punctuation: self.caps_lock_ascii_punctuation,
            quote_style: self.quote_style,
            bracket_style: self.bracket_style,
            enumeration_comma_backslash: self.enumeration_comma_backslash,
            enumeration_comma_slash: self.enumeration_comma_slash,
            navigation: self.navigation,
            second_third_candidate: self.second_third_candidate,
            wubi_candidate_selection: self.wubi_candidate_selection,
            backspace_reverts_selection: self.backspace_reverts_selection,
            escape_keeps_selected_word: self.escape_keeps_selected_word,
            frequency: self.frequency,
            mixed_input: self.mixed_input,
            multilingual_input: self.multilingual_input,
            local_modes: self.local_modes,
            plugins: self.plugins.unwrap_or_else(|| factory.plugins.clone()),
            cloud_candidates: self.cloud_candidates,
            cloud_candidate_provider: self.cloud_candidate_provider,
            candidate_translations: self.candidate_translations,
            candidate_translation_scope: self.candidate_translation_scope,
            candidate_english_gloss: self.candidate_english_gloss,
            candidate_pronunciation: self.candidate_pronunciation,
            english_online_candidates: self.english_online_candidates,
            translation_target_language: self.translation_target_language,
            translation_secondary_language: self.translation_secondary_language,
            translation_account: self.translation_account,
            translation_ai: self.translation_ai,
            usage_reporting: self.usage_reporting,
            usage_reporting_consent: self
                .usage_reporting_consent
                .unwrap_or_else(|| factory.usage_reporting_consent.clone()),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::prefs::typing::TYPING_FIELD_KEYS;
    use serde_json::json;

    fn minimal() -> Value {
        json!({
            "format_version": 1,
            "revision": 7,
            "preferences": {
                "scheme": "quanpin",
                "candidate_page_size": 6,
                "learning": true,
                "chinese_punctuation": true,
                "smart_punctuation_migrated": true,
                "translation_ai_migrated": true,
                "keyboard_reranker_migrated": true,
            }
        })
    }

    fn decode(document: &Value) -> Result<PreferencesRead, ReadError> {
        decode_document(&serde_json::to_vec(document).unwrap())
    }

    #[test]
    fn opaque_list_covers_every_opaque_key() {
        let document: Value =
            serde_json::from_str(crate::prefs::typing::TYPING_FIELDS_JSON).unwrap();
        let opaque: Vec<&str> = document["fields"]
            .as_array()
            .unwrap()
            .iter()
            .filter(|field| field["opaque"] == true)
            .map(|field| field["key"].as_str().unwrap())
            .collect();
        let factory = TypingPreferences::defaults(EditionTyping::full(), compiled_platform());
        let typed: StoredTyping = serde_json::from_value(minimal()["preferences"].clone()).unwrap();
        let listed: Vec<&str> = typed
            .opaque(&factory)
            .iter()
            .map(|(key, _, _)| *key)
            .collect();
        assert_eq!(listed, opaque);
        assert!(opaque.iter().all(|key| TYPING_FIELD_KEYS.contains(key)));
    }

    #[test]
    fn the_envelope_is_strict() {
        let read = decode(&minimal()).unwrap();
        assert_eq!(read.document.format_version, 1);
        assert_eq!(read.document.revision, 7);
        assert_eq!(
            read.document.preferences,
            minimal()["preferences"].as_object().unwrap().clone()
        );

        let mut unknown = minimal();
        unknown["extra"] = json!(1);
        assert!(matches!(decode(&unknown), Err(ReadError::Json(_))));
        let mut newer = minimal();
        newer["format_version"] = json!(2);
        assert!(matches!(decode(&newer), Err(ReadError::UnsupportedFormat)));
        let mut no_revision = minimal();
        no_revision.as_object_mut().unwrap().remove("revision");
        assert!(matches!(decode(&no_revision), Err(ReadError::Json(_))));
        assert!(matches!(
            decode(&json!({"format_version": 1, "revision": 0, "preferences": []})),
            Err(ReadError::NotAnObject)
        ));
    }

    #[test]
    fn keys_without_a_serde_default_are_required() {
        for key in [
            "scheme",
            "candidate_page_size",
            "learning",
            "chinese_punctuation",
        ] {
            let mut document = minimal();
            document["preferences"].as_object_mut().unwrap().remove(key);
            assert!(
                matches!(decode(&document), Err(ReadError::Json(_))),
                "{key}"
            );
        }
    }

    #[test]
    fn typing_ranges_are_checked_and_other_keys_are_not() {
        for (pointer, value, key) in [
            (
                "/preferences/candidate_page_size",
                json!(0),
                "candidate_page_size",
            ),
            (
                "/preferences/candidate_page_size",
                json!(11),
                "candidate_page_size",
            ),
            (
                "/preferences/ai_assistant",
                json!({"provider": "nobody"}),
                "ai_assistant",
            ),
            (
                "/preferences/ai_assistant",
                json!({"candidate_limit": 0}),
                "ai_assistant",
            ),
            (
                "/preferences/quanpin_helpcode",
                {
                    let mut helpcode =
                        serde_json::to_value(crate::prefs::types::default_quanpin_helpcode())
                            .unwrap();
                    helpcode["trigger_key"] = json!("a");
                    helpcode
                },
                "quanpin_helpcode",
            ),
            (
                "/preferences/touch_keyboard_schemes",
                json!({"enabled": []}),
                "touch_keyboard_schemes",
            ),
            ("/preferences/plugins", json!(42), "plugins"),
            (
                "/preferences/tencent_tmt",
                json!({"enabled": "yes"}),
                "tencent_tmt",
            ),
        ] {
            let mut document = minimal();
            let (parent, leaf) = pointer.rsplit_once('/').unwrap();
            document.pointer_mut(parent).unwrap()[leaf] = value;
            match decode(&document) {
                Err(ReadError::InvalidField(found)) => assert_eq!(found, key, "{pointer}"),
                other => panic!("{pointer}: {other:?}"),
            }
        }
        let mut document = minimal();
        document["preferences"]["candidate_font_size"] = json!(999);
        document["preferences"]["voice_input"] = json!("not an object");
        assert!(decode(&document).is_ok());
    }

    #[test]
    fn missing_keys_take_the_serde_default_not_the_factory_value() {
        let read = decode(&minimal()).unwrap();
        // `touch_keyboard_schemes` missing from a document reads as the list before the default became Chinese only.
        assert_eq!(
            read.typing.touch_keyboard_schemes,
            crate::prefs::types::TouchKeyboardSchemePreferences::without_stored_list()
        );
        let factory = TypingPreferences::defaults(EditionTyping::full(), compiled_platform());
        assert_eq!(read.typing.plugins, factory.plugins);
        assert_eq!(read.typing.usage_reporting_consent, Value::Null);
        assert!(read.typing.wubi_code_hint);
    }
}
