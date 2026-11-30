//! Host-context punctuation decisions shared by native clients.
//!
//! 实现在 `msime-engine-runtime` 的 `punctuation` 模块，这里原样接回，旧路径照旧可用；按 [`Preferences`] 算标点样式的 [`punctuation_marks`] 留在这里，委托给 engine-runtime 的 `resolve_punctuation_marks`。

use crate::preferences::Preferences;
pub use msime_engine_runtime::punctuation::{
    arm_repeat, arm_space_convert, ascii_for_chinese_mark, decide_space_convert,
    enumeration_comma_ascii, route, should_replace_repeat, PunctuationContext, PunctuationMarks,
    PunctuationRoute, QuoteMarks, RepeatContext, RepeatSnapshot, SpaceConvertSnapshot,
    REPEAT_WINDOW_MS,
};

/// 从偏好算出生效的标点样式与顿号键：只读 `quote_style`、`bracket_style`、`traditional_chinese_output`、`enumeration_comma_backslash` 和 `enumeration_comma_slash`，规则在 engine-runtime 的 `resolve_punctuation_marks`。
pub fn punctuation_marks(preferences: &Preferences) -> PunctuationMarks {
    msime_engine_runtime::punctuation::resolve_punctuation_marks(
        preferences.quote_style,
        preferences.bracket_style,
        preferences.traditional_chinese_output,
        preferences.enumeration_comma_backslash,
        preferences.enumeration_comma_slash,
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::preferences::{BracketStyle, PunctuationLock, QuoteStyle};

    fn context(character: u8, preceding: Option<char>) -> PunctuationContext {
        PunctuationContext {
            character,
            preceding,
            host_context_available: true,
            has_composition: false,
            chinese_punctuation: true,
            smart_punctuation: true,
            direct_digit: true,
            direct_letter: true,
            lock: PunctuationLock::Follow,
            caps_lock_ascii: false,
        }
    }

    #[test]
    fn the_shipped_defaults_do_what_the_switch_says_they_do() {
        // 智能标点在所有平台上默认开：只看默认偏好（不用上面把三个开关都设好的夹具），数字后的 `,` `.` `:` 都走 ASCII，`0.10.1` 不会变成 `0。10。1`；字母后同样；中文、空格或没有前文时仍归 Engine 出中文标点。
        let defaults = Preferences::default();
        let shipped = |character: u8, preceding: Option<char>| {
            let mut value = context(character, preceding);
            value.chinese_punctuation = defaults.chinese_punctuation;
            value.smart_punctuation = defaults.smart_punctuation;
            value.direct_digit = defaults.smart_punctuation_direct_digit;
            value.direct_letter = defaults.smart_punctuation_direct_letter;
            value.lock = defaults.punctuation_lock;
            value.caps_lock_ascii = false;
            value
        };
        for character in *b",.:" {
            assert_eq!(
                route(shipped(character, Some('1'))),
                PunctuationRoute::Ascii
            );
            assert_eq!(
                route(shipped(character, Some('a'))),
                PunctuationRoute::Ascii
            );
            for preceding in [Some('计'), Some(' '), Some('。'), None] {
                assert_eq!(
                    route(shipped(character, preceding)),
                    PunctuationRoute::Engine,
                    "{} after {preceding:?}",
                    character as char
                );
            }
        }
        // 重复标点转中文同样默认开：数字后上屏了 ASCII 句点，两秒内再按一次就换回「。」。
        let armed = arm_repeat(b'.', ".", 1_000, 7);
        let again = RepeatContext {
            ascii: b'.',
            preceding: Some('.'),
            timestamp_ms: 1_500,
            editor_generation: 7,
            smart_punctuation: defaults.smart_punctuation,
            repeat_enabled: defaults.smart_punctuation_repeat,
            has_composition: false,
            candidate_count: 0,
        };
        assert_eq!(should_replace_repeat(armed, again), Some('。'));
        // Turning the parent off still silences both halves, whatever they say.
        let mut parent_off = shipped(b',', Some('1'));
        parent_off.smart_punctuation = false;
        parent_off.direct_digit = true;
        parent_off.direct_letter = true;
        assert_eq!(route(parent_off), PunctuationRoute::Engine);
    }

    #[test]
    fn punctuation_marks_resolve_corner_when_traditional() {
        let marks = |quote_style, bracket_style, traditional| {
            punctuation_marks(&Preferences {
                quote_style,
                bracket_style,
                traditional_chinese_output: traditional,
                ..Preferences::default()
            })
        };
        let defaults = punctuation_marks(&Preferences::default());
        assert_eq!(defaults, PunctuationMarks::default());
        for traditional in [false, true] {
            assert_eq!(
                marks(QuoteStyle::Curly, BracketStyle::Solid, traditional).quotes,
                QuoteMarks::Curly
            );
            assert_eq!(
                marks(QuoteStyle::Corner, BracketStyle::Solid, traditional).quotes,
                QuoteMarks::Corner
            );
            assert_eq!(
                marks(QuoteStyle::Curly, BracketStyle::Hollow, traditional).brackets,
                BracketStyle::Hollow
            );
        }
        assert_eq!(
            marks(
                QuoteStyle::CornerWhenTraditional,
                BracketStyle::Solid,
                false
            )
            .quotes,
            QuoteMarks::Curly
        );
        assert_eq!(
            marks(
                QuoteStyle::CornerWhenTraditional,
                BracketStyle::Hollow,
                true
            ),
            PunctuationMarks {
                quotes: QuoteMarks::Corner,
                brackets: BracketStyle::Hollow,
                ..PunctuationMarks::default()
            }
        );
    }

    /// 顿号自定义（契约 `enumerationComma` 段）：`\` 默认开、`/` 默认关；手改文档把两个都关掉时归一成「`\` 开」，采用 Windows IPC 无效值的反斜杠回退。
    #[test]
    fn enumeration_comma_keys_keep_at_least_one() {
        let marks = |backslash, slash| {
            punctuation_marks(&Preferences {
                enumeration_comma_backslash: backslash,
                enumeration_comma_slash: slash,
                ..Preferences::default()
            })
        };
        let defaults = marks(true, false);
        assert!(defaults.enumeration_comma_backslash);
        assert!(!defaults.enumeration_comma_slash);
        // 各自独立开关。
        assert!(marks(false, true).enumeration_comma_slash);
        assert!(!marks(false, true).enumeration_comma_backslash);
        assert!(marks(true, true).enumeration_comma_backslash);
        assert!(marks(true, true).enumeration_comma_slash);
        // 两个都关按「`\` 开」读。
        let normalized = marks(false, false);
        assert!(normalized.enumeration_comma_backslash);
        assert!(!normalized.enumeration_comma_slash);
        assert_eq!(normalized, marks(true, false));
    }
}
