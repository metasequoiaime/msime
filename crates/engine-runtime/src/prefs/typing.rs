//! 打字子集：engine-runtime 读偏好只经过 [`TypingPreferences`]。
//!
//! 结构体、`TYPING_FIELDS_JSON`、`TYPING_FIELDS_VERSION`、`TYPING_FIELD_KEYS` 和导出的 `typing_preferences_from!` 宏由 `build.rs` 从 `shared/contracts/preferences/typing-fields.json` 生成（见那里的 README）。宿主把自己的完整偏好用 `typing_preferences_from!` 转成这里的类型：类型化的字段逐个克隆，字段缺了或类型不对就编译不过；不透明的字段转成 JSON 值，这里只比较、不解释。

use crate::platform::Platform;
use crate::prefs::edition::EditionTyping;
use crate::prefs::types::{active_helpcode, HelpcodePreferences};
use crate::punctuation::{resolve_punctuation_marks, PunctuationMarks};
use serde::Deserialize;
use std::sync::OnceLock;

include!(concat!(env!("OUT_DIR"), "/typing_gen.rs"));

/// typing-fields.json 里一项的默认值部分。
#[derive(Deserialize)]
struct FieldDefault {
    default: serde_json::Value,
    #[serde(default)]
    by_edition: serde_json::Map<String, serde_json::Value>,
    #[serde(default)]
    by_platform: serde_json::Map<String, serde_json::Value>,
}

#[derive(Deserialize)]
struct Field {
    key: String,
    default: FieldDefault,
}

#[derive(Deserialize)]
struct Document {
    fields: Vec<Field>,
}

fn fields() -> &'static [Field] {
    static FIELDS: OnceLock<Vec<Field>> = OnceLock::new();
    FIELDS.get_or_init(|| {
        serde_json::from_str::<Document>(TYPING_FIELDS_JSON)
            .expect("shared/contracts/preferences/typing-fields.json is valid")
            .fields
    })
}

/// `typing_preferences_from!` 对不透明字段的转换。字段都是偏好文档里的值，序列化不会失败。
#[doc(hidden)]
pub fn opaque_value<T: serde::Serialize + ?Sized>(value: &T) -> serde_json::Value {
    serde_json::to_value(value).expect("a preference field serializes to JSON")
}

impl TypingPreferences {
    /// `edition` 在 `platform` 上的出厂值：每一项先取 `default`，再按 `by_edition` 换成本版本的值，最后按 `by_platform` 换成本平台的值。与 client-core 的 `Preferences::for_edition` 投影到打字子集的结果相同（host-api 的 `typing_preferences` 测试逐版本核对）。
    pub fn defaults(edition: &EditionTyping, platform: Platform) -> Self {
        let mut document = serde_json::Map::new();
        for field in fields() {
            let default = &field.default;
            let value = default
                .by_platform
                .get(platform.as_str())
                .or_else(|| default.by_edition.get(&edition.id))
                .unwrap_or(&default.default);
            document.insert(field.key.clone(), value.clone());
        }
        serde_json::from_value(serde_json::Value::Object(document))
            .expect("typing-fields.json defaults deserialize as TypingPreferences")
    }

    /// 当前方案用的辅助码设置，与 client-core 的 `Preferences::active_helpcode` 同一个函数。
    pub fn active_helpcode(&self) -> HelpcodePreferences {
        active_helpcode(
            self.scheme,
            &self.quanpin_helpcode,
            &self.shuangpin_helpcode,
        )
    }

    /// 生效的标点样式与顿号键，与 client-core 的 `punctuation::punctuation_marks` 同一个函数。
    pub fn punctuation_marks(&self) -> PunctuationMarks {
        resolve_punctuation_marks(
            self.quote_style,
            self.bracket_style,
            self.traditional_chinese_output,
            self.enumeration_comma_backslash,
            self.enumeration_comma_slash,
        )
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_generated_keys_are_the_json_keys() {
        let keys: Vec<&str> = fields().iter().map(|field| field.key.as_str()).collect();
        assert_eq!(keys, TYPING_FIELD_KEYS);
        let version: serde_json::Value = serde_json::from_str(TYPING_FIELDS_JSON).unwrap();
        assert_eq!(version["version"], TYPING_FIELDS_VERSION);
    }

    #[test]
    fn defaults_serialize_every_key_and_round_trip() {
        for edition in EditionTyping::all() {
            for platform in Platform::ALL {
                let defaults = TypingPreferences::defaults(edition, platform);
                let value = serde_json::to_value(&defaults).unwrap();
                let object = value.as_object().unwrap();
                assert_eq!(object.len(), TYPING_FIELD_KEYS.len());
                assert_eq!(
                    serde_json::from_value::<TypingPreferences>(value.clone()).unwrap(),
                    defaults,
                    "{} on {platform:?}",
                    edition.id
                );
            }
        }
    }
}
