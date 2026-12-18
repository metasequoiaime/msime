use super::{append_pass, convert_to_traditional, for_each_segment, Table, TraditionalVariant};
use std::borrow::Cow;
use std::sync::OnceLock;

const HK_VARIANTS: &str = include_str!(concat!(env!("MSIME_OPENCC_DIR"), "/HKVariants.txt"));

/// 中文界面的文字变体。调用方从界面语言选取，与输入方案的输出设置相互独立。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum UiChineseVariant {
    Simplified,
    Taiwan,
    HongKong,
}

// 简体原文、台湾用语、香港用语。只收界面里确实需要覆盖的写法。
const UI_PHRASES: &[(&str, &str, &str)] = &[
    ("账号", "帳號", "帳戶"),
    ("登录", "登入", "登入"),
    ("退出登录", "登出", "登出"),
    ("帮助与开源", "說明與開源", "說明與開源"),
    ("使用帮助", "使用說明", "使用說明"),
    // s2twp 按程序用语把「权限」写成「許可權」、「类型」写成「型別」；界面通用「權限」「類型」，繁体搜索归一后仍是原词。
    ("权限", "權限", "權限"),
    ("类型", "類型", "類型"),
];

/// 从简体界面原文生成所选区域的显示文字。应用覆盖词时取最长匹配，覆盖结果直接使用。
pub fn convert_ui_chinese(text: &str, variant: UiChineseVariant) -> Cow<'_, str> {
    if variant == UiChineseVariant::Simplified || text.is_ascii() {
        return Cow::Borrowed(text);
    }

    let phrase = |rest: &str| {
        UI_PHRASES
            .iter()
            .filter(|(source, _, _)| rest.starts_with(*source))
            .max_by_key(|(source, _, _)| source.len())
            .map(|(source, taiwan, hong_kong)| {
                (
                    source.len(),
                    if variant == UiChineseVariant::Taiwan {
                        *taiwan
                    } else {
                        *hong_kong
                    },
                )
            })
    };

    let mut output = String::with_capacity(text.len());
    for_each_segment(text, phrase, |segment| {
        if let Some((_, replacement)) =
            phrase(segment).filter(|(length, _)| *length == segment.len())
        {
            output.push_str(replacement);
        } else if variant == UiChineseVariant::Taiwan {
            output.push_str(&convert_to_traditional(
                segment,
                TraditionalVariant::TaiwanPhrases,
            ));
        } else {
            static HONG_KONG: OnceLock<Table> = OnceLock::new();
            let table = HONG_KONG.get_or_init(|| Table::parse(&[HK_VARIANTS]));
            let traditional = convert_to_traditional(segment, TraditionalVariant::Standard);
            append_pass(&traditional, |rest| table.longest_prefix(rest), &mut output);
        }
    });

    if output == text {
        Cow::Borrowed(text)
    } else {
        Cow::Owned(output)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn simplified_labels_keep_the_original_text() {
        let text = "账号与键盤 %1$s";
        assert!(matches!(
            convert_ui_chinese(text, UiChineseVariant::Simplified),
            Cow::Borrowed(value) if value == text
        ));
    }

    #[test]
    fn regional_ui_variants_use_their_own_forms() {
        let text = "软件 · 户口";
        assert_eq!(
            convert_ui_chinese(text, UiChineseVariant::Taiwan),
            "軟體 · 戶口"
        );
        assert_eq!(
            convert_ui_chinese(text, UiChineseVariant::HongKong),
            "軟件 · 户口"
        );
    }

    #[test]
    fn ui_overrides_choose_the_longest_phrase_and_leave_its_glyphs_intact() {
        let text = "退出登录 · 已登录水杉账号 %1$s 🙂";
        assert_eq!(
            convert_ui_chinese(text, UiChineseVariant::Taiwan),
            "登出 · 已登入水杉帳號 %1$s 🙂",
        );
        assert_eq!(
            convert_ui_chinese(text, UiChineseVariant::HongKong),
            "登出 · 已登入水杉帳戶 %1$s 🙂",
        );
        assert_eq!(
            convert_ui_chinese("使用帮助", UiChineseVariant::Taiwan),
            "使用說明",
        );
        assert_eq!(
            convert_to_traditional("使用帮助", TraditionalVariant::Standard),
            "使用幫助",
        );
    }

    #[test]
    fn taiwan_labels_avoid_programming_terms_from_s2twp() {
        assert_eq!(
            convert_to_traditional("麦克风权限", TraditionalVariant::TaiwanPhrases),
            "麥克風許可權",
        );
        assert_eq!(
            convert_to_traditional("反馈类型", TraditionalVariant::TaiwanPhrases),
            "反饋型別",
        );
        for variant in [UiChineseVariant::Taiwan, UiChineseVariant::HongKong] {
            assert_eq!(
                convert_ui_chinese("需要麦克风权限才能录音", variant),
                "需要麥克風權限才能錄音",
            );
            assert!(convert_ui_chinese("插件类型", variant).ends_with("類型"));
        }
        // 设置搜索先把繁体查询转回简体，界面上显示的写法要能搜到原词。
        for (shown, original) in [("麥克風權限", "麦克风权限"), ("反饋類型", "反馈类型")]
        {
            assert_eq!(
                crate::chinese_conversion::traditional_to_simplified(shown),
                original
            );
        }
    }

    #[test]
    fn regional_conversion_preserves_formatting_and_ideographic_descriptions() {
        let text = "OpenCC %1$s · ⿰女尔";
        assert!(matches!(
            convert_ui_chinese(text, UiChineseVariant::HongKong),
            Cow::Borrowed(value) if value == text
        ));
    }
}
