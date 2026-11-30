//! 「中英文之间加空格」：一次上屏的文本里，汉字与 ASCII 字母、数字相邻处插入一个半角空格，语义同 rime-ice 的 `cn_en_spacer.lua`（#7172）。两次上屏之间不加。
//!
//! 规则本身（`applies`、`boundary`、`space` 和 `is_han_character`）在 `msime_engine_runtime::spacing`；这里只留读 client-core 设置的跨上屏策略 `cross_commit_plan`；一次上屏内的加空格由 engine-runtime 的 `session::commit_text::space` 在上屏收尾时做。

use msime_engine::SchemeType;
use msime_engine_runtime::spacing::boundary;

#[cfg(test)]
mod cross_commit_tests {
    use super::*;

    #[test]
    fn cross_commit_boundary_covers_both_directions_without_trailing_space() {
        for (before, text, expected) in [
            ('用', "Rust", Some(" Rust")),
            ('t', "写", Some(" 写")),
            ('3', "人", Some(" 人")),
            ('𠀀', "2", Some(" 2")),
            (' ', "Rust", None),
            ('，', "Rust", None),
            ('用', "Ｒ", None),
            ('R', "ust", None),
            ('用', " Rust", None),
            ('用', "", None),
        ] {
            assert_eq!(cross_commit_space(text, Some(before)).as_deref(), expected);
        }
        assert_eq!(cross_commit_space("Rust", None), None);
    }
}

fn cross_commit_space(text: &str, preceding: Option<char>) -> Option<String> {
    let first = text.chars().next()?;
    let preceding = preceding?;
    boundary(preceding, first).then(|| format!(" {text}"))
}

#[cfg(test)]
mod plan_tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn cross_commit_plan_respects_application_mode_and_privacy() {
        let mut request = json!({"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":0,"local_mode":"none"},"text":"写","preceding":116});
        assert_eq!(cross_commit_plan(request.clone()).unwrap()["text"], " 写");
        for mode in [
            "none",
            "quick_phrase",
            "super_jianpin",
            "temporary_english",
            "direct_english",
        ] {
            request["context"]["local_mode"] = json!(mode);
            assert_eq!(
                cross_commit_plan(request.clone()).unwrap()["text"],
                " 写",
                "{mode}"
            );
        }
        for mode in [
            "url",
            "date_time",
            "unicode",
            "calculator",
            "command",
            "mention",
            "temporary_japanese",
            "unknown",
        ] {
            request["context"]["local_mode"] = json!(mode);
            assert_eq!(
                cross_commit_plan(request.clone()).unwrap()["text"],
                "写",
                "{mode}"
            );
        }
        request["context"]["local_mode"] = json!("none");
        request["context"]["plugin_row"] = json!(true);
        assert_eq!(
            cross_commit_plan(request.clone()).unwrap()["enabled"],
            false
        );
        request["context"]
            .as_object_mut()
            .unwrap()
            .remove("plugin_row");
        for field in ["secure", "full_width"] {
            request[field] = json!(true);
            assert_eq!(
                cross_commit_plan(request.clone()).unwrap()["enabled"],
                false
            );
            request.as_object_mut().unwrap().remove(field);
        }
        request["context"]["scheme"] = json!(3);
        assert_eq!(
            cross_commit_plan(request.clone()).unwrap()["enabled"],
            false
        );
        request["context"]["scheme"] = json!(0);
        request["config"]["excluded_apps"] = json!(["COM.EXAMPLE.WRITER"]);
        assert_eq!(
            cross_commit_plan(request.clone()).unwrap()["enabled"],
            false
        );
        request["config"]["excluded_apps"] = json!([]);
        request["config"]["enabled"] = json!(false);
        assert_eq!(
            cross_commit_plan(request.clone()).unwrap()["enabled"],
            false
        );
        request["config"]["enabled"] = json!(true);
        request["context"] = serde_json::Value::Null;
        assert_eq!(cross_commit_plan(request).unwrap()["enabled"], false);
    }
}

/// 纯策略请求：不创建引擎，不读取或保存文档。第一次可只询问 enabled，宿主获准后再读取一个前文标量。
pub(crate) fn cross_commit_plan(request: serde_json::Value) -> Result<serde_json::Value, String> {
    #[derive(serde::Deserialize)]
    struct Context {
        scheme: u8,
        local_mode: String,
        #[serde(default)]
        plugin_row: bool,
    }
    #[derive(serde::Deserialize)]
    #[serde(deny_unknown_fields)]
    struct Request {
        config: msime_client_core::preferences::CrossCommitSpacing,
        application: String,
        context: Option<Context>,
        #[serde(default)]
        text: String,
        #[serde(default)]
        preceding: u32,
        #[serde(default)]
        secure: bool,
        #[serde(default)]
        full_width: bool,
    }
    let request: Request =
        serde_json::from_value(request).map_err(|_| "invalid spacing request")?;
    if !request.config.validate() {
        return Err("invalid spacing configuration".into());
    }
    let enabled = !request.secure
        && !request.full_width
        && request.config.enabled_for_application(&request.application)
        && request.context.is_some_and(|context| {
            !context.plugin_row
                && SchemeType::from_u8(context.scheme).is_some_and(SchemeType::is_chinese)
                && matches!(
                    context.local_mode.as_str(),
                    "none"
                        | "quick_phrase"
                        | "super_jianpin"
                        | "temporary_english"
                        | "direct_english"
                )
        });
    let text = if enabled {
        cross_commit_space(&request.text, char::from_u32(request.preceding)).unwrap_or(request.text)
    } else {
        request.text
    };
    Ok(serde_json::json!({"enabled":enabled,"text":text}))
}
